import { useCallback, useEffect, useRef, useState } from 'react';
import * as callsApi from '@/services/api/calls';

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
 * The microphone is captured with a ScriptProcessorNode (widely supported;
 * the AudioWorklet successor needs a separate module file) and resampled
 * to 16 kHz with linear interpolation. Playback schedules each 60 ms frame
 * on the AudioContext clock so jitter does not accumulate.
 */
export type CallAudioState = 'idle' | 'connecting' | 'live' | 'error';

const SAMPLE_RATE = 16000;
const FRAME_SAMPLES = 960; // 60 ms at 16 kHz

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
  playTime: number;
  muted: boolean;
}

export interface CallAudioOptions {
  onVideoFrame?: (au: ArrayBuffer) => void;
  onKeyframeRequest?: () => void;
  onOrientation?: (quarterTurnsClockwise: number) => void;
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
  useEffect(() => {
    onVideoFrameRef.current = options?.onVideoFrame;
    onKeyframeRequestRef.current = options?.onKeyframeRequest;
    onOrientationRef.current = options?.onOrientation;
  }, [options?.onVideoFrame, options?.onKeyframeRequest, options?.onOrientation]);
  const [state, setState] = useState<CallAudioState>('idle');
  const [callId, setCallId] = useState<string | null>(null);
  const [muted, setMuted] = useState(false);
  const sessionRef = useRef<Session | null>(null);

  const teardown = useCallback((session: Session) => {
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

        const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
        const Ctor =
          window.AudioContext ??
          (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
        const ctx = new Ctor({ sampleRate: SAMPLE_RATE });
        const source = ctx.createMediaStreamSource(stream);
        const processor = ctx.createScriptProcessor(4096, 1, 1);
        const sink = ctx.createGain();
        sink.gain.value = 0; // keep the processor graph running without echoing the mic
        source.connect(processor);
        processor.connect(sink);
        sink.connect(ctx.destination);

        session = {
          callId: id,
          ws,
          ctx,
          stream,
          carry: [],
          playTime: 0,
          muted: false,
        };
        sessionRef.current = session;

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
            const frame = new Uint8Array(1 + out.byteLength);
            frame[0] = 0x01;
            frame.set(new Uint8Array(out.buffer), 1);
            s.ws.send(frame);
          }
        };

        ws.onmessage = (ev) => {
          const s = sessionRef.current;
          if (!s || ev.data instanceof Blob) return;
          const videoBytes = new Uint8Array(ev.data as ArrayBuffer);
          if (videoBytes.length > 0 && videoBytes[0] === 0x02) {
            onVideoFrameRef.current?.(ev.data as ArrayBuffer);
            return;
          }
          if (videoBytes.length > 0 && videoBytes[0] === 0x03) {
            onKeyframeRequestRef.current?.();
            return;
          }
          if (videoBytes.length > 1 && videoBytes[0] === 0x04) {
            onOrientationRef.current?.(videoBytes[1]);
            return;
          }
          const float = decodeAudioFrame(ev.data as ArrayBuffer);
          if (!float) return;
          const buffer = s.ctx.createBuffer(1, float.length, SAMPLE_RATE);
          buffer.getChannelData(0).set(float);
          const srcNode = s.ctx.createBufferSource();
          srcNode.buffer = buffer;
          srcNode.connect(s.ctx.destination);
          const now = s.ctx.currentTime;
          if (s.playTime < now + 0.05) s.playTime = now + 0.05;
          srcNode.start(s.playTime);
          s.playTime += float.length / SAMPLE_RATE;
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
