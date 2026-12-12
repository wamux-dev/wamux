import { useCallback, useEffect, useRef, useState } from 'react';

export interface VoiceRecording {
  blob: Blob;
  mimeType: string;
  seconds: number;
}

export interface VoiceRecorder {
  /** False where getUserMedia/MediaRecorder are unavailable (insecure context, old browser). */
  supported: boolean;
  recording: boolean;
  seconds: number;
  start: () => Promise<void>;
  stop: () => Promise<VoiceRecording | null>;
  cancel: () => void;
}

const MIME_CANDIDATES = ['audio/webm;codecs=opus', 'audio/ogg;codecs=opus', 'audio/mp4'];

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

/**
 * Microphone voice-note capture. start() asks for the mic (rejects when
 * denied/unavailable — the caller surfaces it); stop() resolves the clip;
 * cancel() discards it. Tracks are always released on stop/cancel/unmount.
 */
export function useVoiceRecorder(): VoiceRecorder {
  const [supported] = useState(isSupported);
  const [recording, setRecording] = useState(false);
  const [seconds, setSeconds] = useState(0);

  const recorderRef = useRef<MediaRecorder | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const chunksRef = useRef<Blob[]>([]);
  const timerRef = useRef<number | null>(null);
  const resolveRef = useRef<((recording: VoiceRecording | null) => void) | null>(null);
  const startedAtRef = useRef(0);

  const cleanup = useCallback(() => {
    if (timerRef.current !== null) {
      window.clearInterval(timerRef.current);
      timerRef.current = null;
    }
    streamRef.current?.getTracks().forEach((track) => track.stop());
    streamRef.current = null;
    recorderRef.current = null;
    setRecording(false);
  }, []);

  const start = useCallback(async () => {
    const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    const mimeType = pickMimeType();
    const recorder = new MediaRecorder(stream, mimeType ? { mimeType } : undefined);
    chunksRef.current = [];
    recorder.ondataavailable = (event) => {
      if (event.data.size > 0) chunksRef.current.push(event.data);
    };
    recorder.onstop = () => {
      const blob = new Blob(chunksRef.current, { type: mimeType || recorder.mimeType || 'audio/webm' });
      const elapsed = Math.round((Date.now() - startedAtRef.current) / 1000);
      const resolve = resolveRef.current;
      resolveRef.current = null;
      cleanup();
      resolve?.(blob.size > 0 ? { blob, mimeType: blob.type, seconds: elapsed } : null);
    };
    recorderRef.current = recorder;
    streamRef.current = stream;
    startedAtRef.current = Date.now();
    recorder.start();
    setSeconds(0);
    setRecording(true);
    timerRef.current = window.setInterval(() => {
      setSeconds(Math.round((Date.now() - startedAtRef.current) / 1000));
    }, 500);
  }, [cleanup]);

  const stop = useCallback((): Promise<VoiceRecording | null> => {
    const recorder = recorderRef.current;
    if (!recorder || recorder.state === 'inactive') return Promise.resolve(null);
    return new Promise((resolve) => {
      resolveRef.current = resolve;
      recorder.stop();
    });
  }, []);

  const cancel = useCallback(() => {
    const recorder = recorderRef.current;
    resolveRef.current = null;
    chunksRef.current = [];
    if (recorder && recorder.state !== 'inactive') {
      recorder.stop();
    } else {
      cleanup();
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

  return { supported, recording, seconds, start, stop, cancel };
}
