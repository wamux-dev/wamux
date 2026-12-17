import { useCallback, useEffect, useRef, useState } from 'react';
import * as callsApi from '@/services/api/calls';
import pcmWorkletUrl from '@/audio/pcm-worklet.js?url';

/**
 * Browser audio for a tracked call, over the server media bridge
 * (GET /call/media/{callId}): binary frames, first byte 0x01 = PCM s16le
 * mono 16 kHz audio in both directions. Video frames (0x02, Annex-B
 * H.264) are routed to options.onVideoFrame when provided (the call
 * page's WebCodecs receiver); without it they are ignored. Control
 * frame 0x03 (peer PLI/FIR) routes to options.onKeyframeRequest;
 * frame 0x04 carries peer display orientation (1 payload byte:
 * clockwise quarter turns to rotate upright) to options.onOrientation.
 * Outbound video access units go out through sendVideo (0x02-framed).
 *
 * Capture uses an AudioWorklet (src/audio/pcm-worklet.js) that resamples to
 * 16 kHz and emits 60 ms PCM frames; browsers without AudioWorklet fall back
 * to the legacy ScriptProcessor path. Playback runs an adaptive jitter buffer
 * that grows its lead after underruns and drops a frame when the scheduling
 * horizon gets too far ahead, keeping latency bounded.
 */
export type CallAudioState = 'idle' | 'connecting' | 'live' | 'error';

const SAMPLE_RATE = 16000;
const FRAME_SAMPLES = 960; // 60 ms at 16 kHz

export interface JitterState {
  /** AudioContext time at which the next frame should start; <=0 means none scheduled yet. */
  playTime: number;
  /** Target lead (seconds) before the first scheduled frame. */
  target: number;
}

export const MIN_JITTER_TARGET = 0.04;
export const MAX_JITTER_TARGET = 0.15;
const MAX_SCHEDULING_HORIZON = 0.25;

/**
 * Schedules one playback frame in the adaptive jitter buffer. Returns the
 * AudioContext start time, or -1 when the frame should be dropped because the
 * scheduling horizon is already too far ahead (latency catch-up).
 */
export function scheduleAudioFrame(
  state: JitterState,
  now: number,
  duration: number
): number {
  if (state.playTime <= 0) {
    state.playTime = now + state.target;
  } else if (state.playTime < now) {
    // Underrun: grow the cushion so small network jitter stops causing gaps.
    state.target = Math.min(MAX_JITTER_TARGET, state.target + 0.02);
    state.playTime = now + state.target;
  } else if (state.playTime - now > MAX_SCHEDULING_HORIZON) {
    // Too much queued audio: drop this frame and let the target shrink.
    state.target = Math.max(MIN_JITTER_TARGET, state.target - 0.01);
    return -1;
  }
  const start = state.playTime;
  state.playTime += duration;
  return start;
}

/**
 * Decodes one media-bridge frame to playback samples. Only audio frames
 * (0x01 + s16le PCM) decode; anything else returns null. The PCM copy is
 * deliberate: an Int16Array view at the odd offset after the type byte
 * throws RangeError, which would silently kill every inbound frame.
 */
export function decodeAudioFrame(data: ArrayBuffer): Float32Array | null {
  const bytes = new Uint8Array(data);
  if (bytes.length < 3 || bytes[0] !== 0x01) return null;
  const evenEnd = bytes.length - ((bytes.length - 1) & 1);
  const pcm = new Int16Array(bytes.slice(1, evenEnd).buffer);
  const float = new Float32Array(pcm.length);
  for (let i = 0; i < pcm.length; i++) float[i] = pcm[i] / 32768;
  return float;
}

interface Session {
  callId: string;
  ws: WebSocket;
  ctx: AudioContext;
  stream: MediaStream;
  carry: number[];
  jitter: JitterState;
  muted: boolean;
  worklet: AudioWorkletNode | null;
}

export interface ParticipantVideoFrame {
  participantId: string;
  orientation: number;
  accessUnit: ArrayBuffer;
}

/**
 * Decodes a group-call video frame (kind 0x05): uint16 BE participant-id
 * length, participant id UTF-8 bytes, 1 orientation byte (0-3; 0xFF unknown),
 * then the H.264 Annex-B access unit. Returns null for malformed frames.
 */
export function decodeParticipantVideoFrame(data: ArrayBuffer): ParticipantVideoFrame | null {
  const bytes = new Uint8Array(data);
  if (bytes.length < 5 || bytes[0] !== 0x05) return null;
  const idLen = (bytes[1] << 8) | bytes[2];
  if (idLen === 0 || bytes.length < 3 + idLen + 1) return null;
  const participantId = new TextDecoder().decode(bytes.slice(3, 3 + idLen));
  const oriByte = bytes[3 + idLen];
  const orientation = oriByte === 0xff ? 0 : oriByte % 4;
  const auStart = 3 + idLen + 1;
  const accessUnit = bytes.slice(auStart).buffer;
  return { participantId, orientation, accessUnit };
}

export interface CallAudioOptions {
  onVideoFrame?: (au: ArrayBuffer) => void;
  onKeyframeRequest?: () => void;
  onOrientation?: (quarterTurnsClockwise: number) => void;
  onParticipantVideoFrame?: (
    participantId: string,
    orientation: number,
    accessUnit: ArrayBuffer
  ) => void;
}

/** Frames a payload with its 1-byte bridge kind prefix (0x02 = video). */
export function prependFrameKind(kind: number, payload: Uint8Array): Uint8Array {
  const frame = new Uint8Array(1 + payload.length);
  frame[0] = kind;
  frame.set(payload, 1);
  return frame;
}

export default function useCallAudio(apiUrl: string | null, options?: CallAudioOptions) {
  const onVideoFrameRef = useRef(options?.onVideoFrame);
  const onKeyframeRequestRef = useRef(options?.onKeyframeRequest);
  const onOrientationRef = useRef(options?.onOrientation);
  const onParticipantVideoFrameRef = useRef(options?.onParticipantVideoFrame);
  useEffect(() => {
    onVideoFrameRef.current = options?.onVideoFrame;
    onKeyframeRequestRef.current = options?.onKeyframeRequest;
    onOrientationRef.current = options?.onOrientation;
    onParticipantVideoFrameRef.current = options?.onParticipantVideoFrame;
  }, [
    options?.onVideoFrame,
    options?.onKeyframeRequest,
    options?.onOrientation,
    options?.onParticipantVideoFrame,
  ]);
  const [state, setState] = useState<CallAudioState>('idle');
  const [callId, setCallId] = useState<string | null>(null);
  const [muted, setMuted] = useState(false);
  const sessionRef = useRef<Session | null>(null);

  const teardown = useCallback((session: Session) => {
    try {
      if (session.worklet) {
        session.worklet.port.onmessage = null;
        session.worklet.disconnect();
      }
    } catch {
      // already torn down
    }
    try {
      session.ws.close();
    } catch {
      // already closed
    }
    session.stream.getTracks().forEach((t) => t.stop());
    void session.ctx.close().catch(() => undefined);
  }, []);

  const leave = useCallback(() => {
    const session = sessionRef.current;
    sessionRef.current = null;
    if (session) teardown(session);
    setCallId(null);
    setMuted(false);
    setState('idle');
  }, [teardown]);

  const join = useCallback(
    async (instanceToken: string, id: string) => {
      leave();
      setState('connecting');
      let session: Session | null = null;
      try {
        const ticket = await callsApi.fetchCallMediaTicket(instanceToken);
        const wsBase = (apiUrl ?? window.location.origin).replace(/^http/, 'ws');
        const ws = new WebSocket(
          `${wsBase}/call/media/${encodeURIComponent(id)}?ticket=${encodeURIComponent(ticket)}`
        );
        ws.binaryType = 'arraybuffer';

        const stream = await navigator.mediaDevices.getUserMedia({
          audio: {
            echoCancellation: true,
            noiseSuppression: true,
            autoGainControl: true,
          },
        });
        const Ctor =
          window.AudioContext ??
          (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
        const ctx = new Ctor({ sampleRate: SAMPLE_RATE });
        const source = ctx.createMediaStreamSource(stream);

        session = {
          callId: id,
          ws,
          ctx,
          stream,
          carry: [],
          jitter: { playTime: 0, target: 0.05 },
          muted: false,
          worklet: null,
        };
        sessionRef.current = session;

        const sendAudioFrame = (payload: Uint8Array) => {
          const s = sessionRef.current;
          if (!s || s.muted || s.ws.readyState !== WebSocket.OPEN) return;
          try {
            s.ws.send(prependFrameKind(0x01, payload) as unknown as ArrayBuffer);
          } catch {
            // socket closing mid-send; the session teardown handles state
          }
        };

        let workletReady = false;
        if (
          ctx.audioWorklet &&
          typeof ctx.audioWorklet.addModule === 'function' &&
          typeof AudioWorkletNode !== 'undefined'
        ) {
          try {
            await ctx.audioWorklet.addModule(pcmWorkletUrl);
            const node = new AudioWorkletNode(ctx, 'wamux-pcm', {
              processorOptions: {
                frameSamples: FRAME_SAMPLES,
                ratio: ctx.sampleRate / SAMPLE_RATE,
              },
            });
            node.port.onmessage = (ev) => {
              if (ev.data instanceof ArrayBuffer) {
                sendAudioFrame(new Uint8Array(ev.data));
              }
            };
            source.connect(node);
            const sink = ctx.createGain();
            sink.gain.value = 0;
            node.connect(sink);
            sink.connect(ctx.destination);
            session.worklet = node;
            workletReady = true;
          } catch {
            // addModule/AudioWorkletNode unavailable or blocked: use the fallback.
          }
        }

        if (!workletReady) {
          const processor = ctx.createScriptProcessor(4096, 1, 1);
          const sink = ctx.createGain();
          sink.gain.value = 0; // keep the processor graph running without echoing the mic
          source.connect(processor);
          processor.connect(sink);
          sink.connect(ctx.destination);

          const ratio = ctx.sampleRate / SAMPLE_RATE;
          processor.onaudioprocess = (ev) => {
            const s = sessionRef.current;
            if (!s || s.muted || s.ws.readyState !== WebSocket.OPEN) return;
            const input = ev.inputBuffer.getChannelData(0);
            for (let i = 0; i < input.length; i++) s.carry.push(input[i]);
            const need = Math.ceil(FRAME_SAMPLES * ratio);
            while (s.carry.length >= need) {
              const out = new Int16Array(FRAME_SAMPLES);
              for (let i = 0; i < FRAME_SAMPLES; i++) {
                const pos = i * ratio;
                const lo = Math.floor(pos);
                const hi = Math.min(lo + 1, s.carry.length - 1);
                const frac = pos - lo;
                const v = s.carry[lo] * (1 - frac) + s.carry[hi] * frac;
                out[i] = Math.max(-32768, Math.min(32767, Math.round(v * 32767)));
              }
              s.carry.splice(0, need);
              sendAudioFrame(new Uint8Array(out.buffer));
            }
          };
        }

        ws.onmessage = (ev) => {
          const s = sessionRef.current;
          if (!s || ev.data instanceof Blob) return;
          const packet = new Uint8Array(ev.data as ArrayBuffer);
          if (packet.length > 0 && packet[0] === 0x02) {
            onVideoFrameRef.current?.(ev.data as ArrayBuffer);
            return;
          }
          if (packet.length > 0 && packet[0] === 0x03) {
            onKeyframeRequestRef.current?.();
            return;
          }
          if (packet.length > 1 && packet[0] === 0x04) {
            onOrientationRef.current?.(packet[1]);
            return;
          }
          if (packet.length > 0 && packet[0] === 0x05) {
            const frame = decodeParticipantVideoFrame(ev.data as ArrayBuffer);
            if (frame) {
              onParticipantVideoFrameRef.current?.(
                frame.participantId,
                frame.orientation,
                frame.accessUnit
              );
            }
            return;
          }
          const float = decodeAudioFrame(ev.data as ArrayBuffer);
          if (!float) return;
          const duration = float.length / SAMPLE_RATE;
          const start = scheduleAudioFrame(s.jitter, s.ctx.currentTime, duration);
          if (start < 0) return;
          const buffer = s.ctx.createBuffer(1, float.length, SAMPLE_RATE);
          buffer.getChannelData(0).set(float);
          const srcNode = s.ctx.createBufferSource();
          srcNode.buffer = buffer;
          srcNode.connect(s.ctx.destination);
          srcNode.start(start);
        };
        ws.onopen = () => {
          if (sessionRef.current === session) {
            setCallId(id);
            setState('live');
          }
        };
        ws.onclose = () => {
          if (sessionRef.current === session) {
            sessionRef.current = null;
            setCallId(null);
            setState('idle');
          }
        };
        ws.onerror = () => {
          if (sessionRef.current === session) setState('error');
        };
      } catch {
        if (session) {
          if (sessionRef.current === session) sessionRef.current = null;
          teardown(session);
        }
        setCallId(null);
        setState('error');
      }
    },
    [apiUrl, leave, teardown]
  );

  // Sends one outbound Annex-B access unit (from the camera encoder) to
  // the peer through the bridge. No-op without a live session.
  const sendVideo = useCallback((au: ArrayBuffer) => {
    const s = sessionRef.current;
    if (!s || s.ws.readyState !== WebSocket.OPEN) return;
    try {
      s.ws.send(prependFrameKind(0x02, new Uint8Array(au)) as unknown as ArrayBuffer);
    } catch {
      // socket closing mid-send; the session teardown handles state
    }
  }, []);

  const toggleMute = useCallback(() => {
    const s = sessionRef.current;
    if (!s) return;
    s.muted = !s.muted;
    if (s.muted) s.carry = [];
    else s.jitter.playTime = 0;
    if (s.worklet) {
      try {
        s.worklet.port.postMessage({ type: 'mute', muted: s.muted });
      } catch {
        // worklet already gone
      }
    }
    setMuted(s.muted);
  }, []);

  useEffect(() => {
    return () => {
      const session = sessionRef.current;
      sessionRef.current = null;
      if (session) teardown(session);
    };
  }, [teardown]);

  return { state, callId, muted, join, leave, toggleMute, sendVideo };
}
