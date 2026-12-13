import { useCallback, useEffect, useRef, useState } from 'react';

export interface VoiceRecording {
  blob: Blob;
  mimeType: string;
  seconds: number;
}

export type VoiceRecorderStatus = 'idle' | 'recording' | 'paused';

export interface VoiceRecorder {
  /** False where getUserMedia/MediaRecorder are unavailable (insecure context, old browser). */
  supported: boolean;
  status: VoiceRecorderStatus;
  /** Convenience for the common "is capturing" check. */
  recording: boolean;
  /** Whole seconds captured, excluding paused time. */
  seconds: number;
  /** Recent mic levels (0..1, oldest first, capped) for the live waveform. */
  levels: number[];
  /** Snapshot of what was recorded before pausing, for preview playback. */
  previewBlob: Blob | null;
  start: () => Promise<void>;
  pause: () => void;
  resume: () => void;
  stop: () => Promise<VoiceRecording | null>;
  cancel: () => void;
}

const MIME_CANDIDATES = ['audio/webm;codecs=opus', 'audio/ogg;codecs=opus', 'audio/mp4'];
const MAX_LEVELS = 56;
const LEVEL_INTERVAL_MS = 90;
const TIMER_INTERVAL_MS = 250;
// MediaRecorder.start(timeslice): chunks land at least this often, so the
// paused preview is never more than a slice behind the live take.
const CHUNK_TIMESLICE_MS = 200;

function pickMimeType(): string {
  for (const candidate of MIME_CANDIDATES) {
    if (typeof MediaRecorder !== 'undefined' && MediaRecorder.isTypeSupported(candidate)) {
      return candidate;
    }
  }
  return '';
}

function isSupported(): boolean {
  return (
    typeof navigator !== 'undefined' &&
    !!navigator.mediaDevices?.getUserMedia &&
    typeof MediaRecorder !== 'undefined'
  );
}

type AudioContextCtor = typeof AudioContext;

function audioContextCtor(): AudioContextCtor | undefined {
  if (typeof window === 'undefined') return undefined;
  const w = window as unknown as { AudioContext?: AudioContextCtor; webkitAudioContext?: AudioContextCtor };
  return w.AudioContext ?? w.webkitAudioContext;
}

/**
 * Microphone voice-note capture with WhatsApp-style pause/preview:
 * start() asks for the mic (rejects when denied); pause() freezes the take
 * and snapshots previewBlob for playback; resume() continues into the same
 * recording; stop() resolves the full clip; cancel() discards it. The
 * timer excludes paused time. Tracks and the analyser always release on
 * stop/cancel/unmount.
 */
export function useVoiceRecorder(): VoiceRecorder {
  const [supported] = useState(isSupported);
  const [status, setStatus] = useState<VoiceRecorderStatus>('idle');
  const [seconds, setSeconds] = useState(0);
  const [levels, setLevels] = useState<number[]>([]);
  const [previewBlob, setPreviewBlob] = useState<Blob | null>(null);

  const recorderRef = useRef<MediaRecorder | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const chunksRef = useRef<Blob[]>([]);
  const timerRef = useRef<number | null>(null);
  const rafRef = useRef<number | null>(null);
  const audioCtxRef = useRef<AudioContext | null>(null);
  const resolveRef = useRef<((recording: VoiceRecording | null) => void) | null>(null);
  const statusRef = useRef<VoiceRecorderStatus>('idle');
  // Elapsed capture time: accumulated segment + the running segment.
  const accumulatedMsRef = useRef(0);
  const segmentStartRef = useRef(0);
  const mimeRef = useRef('');

  const elapsedMs = useCallback(() => {
    const running = statusRef.current === 'recording' ? Date.now() - segmentStartRef.current : 0;
    return accumulatedMsRef.current + Math.max(0, running);
  }, []);

  const stopMeter = useCallback(() => {
    if (rafRef.current !== null) {
      cancelAnimationFrame(rafRef.current);
      rafRef.current = null;
    }
    if (audioCtxRef.current) {
      void audioCtxRef.current.close().catch(() => undefined);
      audioCtxRef.current = null;
    }
  }, []);

  const cleanup = useCallback(() => {
    if (timerRef.current !== null) {
      window.clearInterval(timerRef.current);
      timerRef.current = null;
    }
    stopMeter();
    streamRef.current?.getTracks().forEach((track) => track.stop());
    streamRef.current = null;
    recorderRef.current = null;
    statusRef.current = 'idle';
    setStatus('idle');
    setPreviewBlob(null);
  }, [stopMeter]);

  const startMeter = useCallback(
    (stream: MediaStream) => {
      const Ctor = audioContextCtor();
      if (!Ctor) return;
      const ctx = new Ctor();
      audioCtxRef.current = ctx;
      const source = ctx.createMediaStreamSource(stream);
      const analyser = ctx.createAnalyser();
      analyser.fftSize = 256;
      source.connect(analyser);
      const data = new Uint8Array(analyser.fftSize);
      let lastPush = 0;
      const tick = () => {
        if (statusRef.current !== 'recording') return;
        analyser.getByteTimeDomainData(data);
        const now = performance.now();
        if (now - lastPush >= LEVEL_INTERVAL_MS) {
          lastPush = now;
          let sum = 0;
          for (const value of data) {
            const centered = (value - 128) / 128;
            sum += centered * centered;
          }
          const level = Math.min(1, Math.sqrt(sum / data.length) * 3);
          setLevels((prev) => [...prev.slice(-(MAX_LEVELS - 1)), level]);
        }
        rafRef.current = requestAnimationFrame(tick);
      };
      rafRef.current = requestAnimationFrame(tick);
    },
    []
  );

  const startTimer = useCallback(() => {
    if (timerRef.current !== null) window.clearInterval(timerRef.current);
    timerRef.current = window.setInterval(() => {
      setSeconds(Math.round(elapsedMs() / 1000));
    }, TIMER_INTERVAL_MS);
  }, [elapsedMs]);

  const start = useCallback(async () => {
    const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    const mimeType = pickMimeType();
    mimeRef.current = mimeType;
    const recorder = new MediaRecorder(stream, mimeType ? { mimeType } : undefined);
    chunksRef.current = [];
    accumulatedMsRef.current = 0;
    recorder.ondataavailable = (event) => {
      if (event.data.size > 0) chunksRef.current.push(event.data);
    };
    recorder.onstop = () => {
      const type = mimeType || recorder.mimeType || 'audio/webm';
      const blob = new Blob(chunksRef.current, { type });
      const totalSeconds = Math.round(elapsedMs() / 1000);
      const resolve = resolveRef.current;
      resolveRef.current = null;
      cleanup();
      setLevels([]);
      setSeconds(0);
      resolve?.(blob.size > 0 ? { blob, mimeType: blob.type, seconds: totalSeconds } : null);
    };
    recorderRef.current = recorder;
    streamRef.current = stream;
    segmentStartRef.current = Date.now();
    statusRef.current = 'recording';
    recorder.start(CHUNK_TIMESLICE_MS);
    setLevels([]);
    setSeconds(0);
    setPreviewBlob(null);
    setStatus('recording');
    startMeter(stream);
    startTimer();
  }, [cleanup, elapsedMs, startMeter, startTimer]);

  const pause = useCallback(() => {
    const recorder = recorderRef.current;
    if (!recorder || recorder.state !== 'recording') return;
    recorder.requestData?.();
    recorder.pause();
    accumulatedMsRef.current += Date.now() - segmentStartRef.current;
    statusRef.current = 'paused';
    setStatus('paused');
    setSeconds(Math.round(accumulatedMsRef.current / 1000));
    if (timerRef.current !== null) {
      window.clearInterval(timerRef.current);
      timerRef.current = null;
    }
    // Snapshot for preview: Blob copies the part list, later chunks append
    // to chunksRef without mutating this snapshot.
    const type = mimeRef.current || recorder.mimeType || 'audio/webm';
    const snapshot = new Blob(chunksRef.current, { type });
    setPreviewBlob(snapshot.size > 0 ? snapshot : null);
    stopMeter();
  }, [stopMeter]);

  const resume = useCallback(() => {
    const recorder = recorderRef.current;
    if (!recorder || recorder.state !== 'paused') return;
    recorder.resume();
    segmentStartRef.current = Date.now();
    statusRef.current = 'recording';
    setStatus('recording');
    setPreviewBlob(null);
    startTimer();
    if (streamRef.current) startMeter(streamRef.current);
  }, [startMeter, startTimer]);

  const stop = useCallback((): Promise<VoiceRecording | null> => {
    const recorder = recorderRef.current;
    if (!recorder || recorder.state === 'inactive') return Promise.resolve(null);
    return new Promise((resolve) => {
      resolveRef.current = resolve;
      // Some implementations refuse stop() while paused; resume first.
      if (recorder.state === 'paused') {
        segmentStartRef.current = Date.now();
        statusRef.current = 'recording';
        recorder.resume();
      }
      recorder.stop();
    });
  }, []);

  const cancel = useCallback(() => {
    const recorder = recorderRef.current;
    resolveRef.current = null;
    chunksRef.current = [];
    accumulatedMsRef.current = 0;
    if (recorder && recorder.state !== 'inactive') {
      recorder.stop();
    } else {
      cleanup();
      setLevels([]);
      setSeconds(0);
    }
  }, [cleanup]);

  // Dropping the composer mid-recording must not leave the mic live.
  useEffect(() => {
    return () => {
      resolveRef.current = null;
      if (recorderRef.current && recorderRef.current.state !== 'inactive') {
        recorderRef.current.stop();
      } else {
        cleanup();
      }
    };
  }, [cleanup]);

  return {
    supported,
    status,
    recording: status === 'recording',
    seconds,
    levels,
    previewBlob,
    start,
    pause,
    resume,
    stop,
    cancel,
  };
}
