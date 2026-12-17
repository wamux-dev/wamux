import { useCallback, useEffect, useRef, useState } from 'react';

import { AnnexBConverter, avcCodecString } from '@/utils/h264';

/**
 * Peer-video receiver and camera sender for a joined call. Inbound:
 * Annex-B H.264 access units from the media bridge (frame type 0x02) are
 * converted to AVCC and decoded with WebCodecs into the returned canvas.
 * Outbound: startCamera captures the webcam, encodes Annex-B H.264, and
 * ships access units through the caller's sendVideo (the bridge 0x02
 * path); peer PLI arrives as requestKeyframe. Browsers without
 * VideoDecoder report `supported: false` (receive notice shown) and
 * without VideoEncoder hide the camera toggle (`encoderSupported`).
 *
 * Policies mirror the bridge's own assembler: nothing decodes before the
 * first IDR, and when the decoder falls behind, delta frames are dropped
 * (never keyframes) rather than buffering latency. Bridge frames carry
 * no timestamps, so a synthetic 30fps clock is used — approximate
 * lip-sync by design.
 */
type RvfcVideo = HTMLVideoElement & {
  requestVideoFrameCallback?: (cb: () => void) => number;
  cancelVideoFrameCallback?: (id: number) => void;
};

/** Outbound bitrate ladder (bps), low to high. Starts in the middle (700 kbps). */
export const VIDEO_BITRATES = [350_000, 700_000, 1_200_000] as const;
const DEFAULT_BITRATE_INDEX = 1;

/**
 * Chooses the next bitrate tier from the encoder's queue depth. A backed-up
 * encoder means the network cannot absorb the current bitrate (step down); an
 * empty queue at the adaptation tick allows stepping up.
 */
export function nextBitrateIndex(index: number, encodeQueueSize: number): number {
  const clamped = Math.max(0, Math.min(VIDEO_BITRATES.length - 1, index));
  if (encodeQueueSize > 2) return Math.max(0, clamped - 1);
  if (encodeQueueSize === 0) return Math.min(VIDEO_BITRATES.length - 1, clamped + 1);
  return clamped;
}

export default function useCallVideo() {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const decoderRef = useRef<VideoDecoder | null>(null);
  const converterRef = useRef(new AnnexBConverter());
  const startedRef = useRef(false);
  const timestampRef = useRef(0);
  // Peer display orientation in clockwise quarter turns (bridge 0x04).
  const orientationRef = useRef(0);
  const supported = typeof VideoDecoder !== 'undefined';
  const encoderSupported = typeof VideoEncoder !== 'undefined';

  // Outbound camera state (Phase 2 sender).
  const videoElRef = useRef<HTMLVideoElement | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const encoderRef = useRef<VideoEncoder | null>(null);
  const captureCanvasRef = useRef<HTMLCanvasElement | null>(null);
  const sendVideoRef = useRef<((au: ArrayBuffer) => void) | null>(null);
  const forceKeyRef = useRef(false);
  const frameCountRef = useRef(0);
  const bitrateTierRef = useRef(DEFAULT_BITRATE_INDEX);
  const lastPliAtRef = useRef(-Infinity);
  const captureIdRef = useRef<number | null>(null);
  const timerRef = useRef<number | null>(null);
  const [cameraOn, setCameraOn] = useState(false);

  const stopCamera = useCallback(() => {
    const el = videoElRef.current as RvfcVideo | null;
    if (captureIdRef.current !== null) {
      try {
        el?.cancelVideoFrameCallback?.(captureIdRef.current);
      } catch {
        // element gone
      }
      captureIdRef.current = null;
    }
    if (timerRef.current !== null) {
      window.clearInterval(timerRef.current);
      timerRef.current = null;
    }
    const enc = encoderRef.current;
    encoderRef.current = null;
    try {
      enc?.close();
    } catch {
      // already closed
    }
    streamRef.current?.getTracks().forEach((track) => track.stop());
    streamRef.current = null;
    sendVideoRef.current = null;
    setCameraOn(false);
  }, []);

  const closeDecoder = useCallback(() => {
    const dec = decoderRef.current;
    decoderRef.current = null;
    startedRef.current = false;
    try {
      dec?.close();
    } catch {
      // already closed
    }
  }, []);

  const reset = useCallback(() => {
    stopCamera();
    closeDecoder();
    converterRef.current = new AnnexBConverter();
    timestampRef.current = 0;
    orientationRef.current = 0;
  }, [closeDecoder, stopCamera]);

  const feed = useCallback(
    (au: ArrayBuffer) => {
      if (typeof VideoDecoder === 'undefined') return;
      const converted = converterRef.current.convert(new Uint8Array(au));
      if (!converted) return;

      if (converted.description) {
        closeDecoder();
        const dec = new VideoDecoder({
          output: (frame) => {
            try {
              const canvas = canvasRef.current;
              if (!canvas) return;
              const turns = orientationRef.current;
              const rotated = turns % 2 === 1;
              const w = rotated ? frame.displayHeight : frame.displayWidth;
              const h = rotated ? frame.displayWidth : frame.displayHeight;
              if (canvas.width !== w || canvas.height !== h) {
                canvas.width = w;
                canvas.height = h;
              }
              const ctx = canvas.getContext('2d');
              if (!ctx) return;
              if (turns === 0) {
                ctx.drawImage(frame as unknown as CanvasImageSource, 0, 0);
              } else {
                ctx.save();
                ctx.translate(w / 2, h / 2);
                ctx.rotate((turns * Math.PI) / 2);
                ctx.drawImage(
                  frame as unknown as CanvasImageSource,
                  -frame.displayWidth / 2,
                  -frame.displayHeight / 2
                );
                ctx.restore();
              }
            } finally {
              frame.close();
            }
          },
          error: () => closeDecoder(),
        });
        try {
          dec.configure({
            codec: avcCodecString(converted.sps),
            description: converted.description,
            optimizeForLatency: true,
          });
        } catch {
          try {
            dec.close();
          } catch {
            // already closed
          }
          return;
        }
        decoderRef.current = dec;
      }

      const dec = decoderRef.current;
      if (!dec || dec.state === 'closed') return;
      if (!converted.isKey && !startedRef.current) return;
      if (dec.decodeQueueSize > 3 && !converted.isKey) return;
      if (converted.isKey) startedRef.current = true;
      timestampRef.current += 33333;
      try {
        dec.decode(
          new EncodedVideoChunk({
            type: converted.isKey ? 'key' : 'delta',
            timestamp: timestampRef.current,
            data: converted.data as BufferSource,
          })
        );
      } catch {
        closeDecoder();
      }
    },
    [closeDecoder]
  );

  /** Bridge 0x04: peer display orientation in clockwise quarter turns. */
  const feedOrientation = useCallback((quarterTurns: number) => {
    orientationRef.current = ((quarterTurns % 4) + 4) % 4;
  }, []);

  /** Peer PLI/FIR arrived (bridge 0x03): force an IDR on the next frame. */
  const requestKeyframe = useCallback(() => {
    // Debounce bursts of PLI/FIR so the peer cannot trigger an IDR storm.
    const now = typeof performance !== 'undefined' ? performance.now() : Date.now();
    if (now - lastPliAtRef.current < 200) return;
    lastPliAtRef.current = now;
    forceKeyRef.current = true;
  }, []);

  /**
   * Starts the outbound camera: frames are drawn to a 640x360 canvas and
   * encoded as Annex-B H.264 (avc format 'annexb', so chunks go out
   * as-is with in-band SPS/PPS on keyframes), ~700kbps, IDR every ~2s
   * or on demand via requestKeyframe. sendVideo frames and ships each
   * access unit (audio.sendVideo adds the 0x02 bridge prefix).
   */
  const startCamera = useCallback(
    async (sendVideo: (au: ArrayBuffer) => void) => {
      if (typeof VideoEncoder === 'undefined' || streamRef.current) return;
      sendVideoRef.current = sendVideo;
      const stream = await navigator.mediaDevices.getUserMedia({
        video: { width: { ideal: 640 }, height: { ideal: 360 }, frameRate: { ideal: 30 } },
        audio: false,
      });
      streamRef.current = stream;
      const el = (videoElRef.current ?? document.createElement('video')) as RvfcVideo;
      Object.assign(el, { muted: true, playsInline: true, srcObject: stream });
      videoElRef.current = el;
      try {
        await el.play();
      } catch {
        // rVFC/interval capture can still proceed once frames flow
      }
      // Portrait cameras (phones held upright) get a portrait capture:
      // the encoded stream itself is upright instead of a stretched
      // landscape frame, and the peer needs no rotation metadata.
      const portrait = el.videoHeight > el.videoWidth && el.videoWidth > 0;
      const captureW = portrait ? 360 : 640;
      const captureH = portrait ? 640 : 360;
      const canvas = captureCanvasRef.current ?? document.createElement('canvas');
      captureCanvasRef.current = canvas;
      canvas.width = captureW;
      canvas.height = captureH;
      const ctx2d = canvas.getContext('2d');

      const encoder = new VideoEncoder({
        output: (chunk) => {
          const buf = new Uint8Array(chunk.byteLength);
          chunk.copyTo(buf);
          sendVideoRef.current?.(buf.buffer as ArrayBuffer);
        },
        error: () => stopCamera(),
      });
      const configureEncoder = (enc: VideoEncoder, bitrate: number) => {
        enc.configure({
          codec: 'avc1.640028',
          width: captureW,
          height: captureH,
          bitrate,
          framerate: 30,
          avc: { format: 'annexb' },
        });
      };
      bitrateTierRef.current = DEFAULT_BITRATE_INDEX;
      configureEncoder(encoder, VIDEO_BITRATES[bitrateTierRef.current]);
      encoderRef.current = encoder;
      forceKeyRef.current = true;
      lastPliAtRef.current = -Infinity;
      frameCountRef.current = 0;

      const grab = () => {
        const enc = encoderRef.current;
        if (!enc || enc.state !== 'configured') return;
        // Cover-fit the camera frame into the capture canvas.
        const vw = el.videoWidth || captureW;
        const vh = el.videoHeight || captureH;
        const scale = Math.max(captureW / vw, captureH / vh);
        const dw = vw * scale;
        const dh = vh * scale;
        ctx2d?.drawImage(el, (captureW - dw) / 2, (captureH - dh) / 2, dw, dh);
        const frame = new VideoFrame(canvas, {
          timestamp: performance.now() * 1000,
          duration: 33333,
        });
        const keyFrame = forceKeyRef.current || frameCountRef.current % 60 === 0;
        forceKeyRef.current = false;
        frameCountRef.current++;
        try {
          enc.encode(frame, { keyFrame });
        } catch {
          // encoder closing concurrently
        } finally {
          frame.close();
        }
        // Once per second, adapt the encode bitrate to the encoder backlog.
        if (frameCountRef.current % 30 === 0) {
          const queue = typeof enc.encodeQueueSize === 'number' ? enc.encodeQueueSize : 0;
          const next = nextBitrateIndex(bitrateTierRef.current, queue);
          if (next !== bitrateTierRef.current) {
            bitrateTierRef.current = next;
            try {
              configureEncoder(enc, VIDEO_BITRATES[next]);
              // A reconfigured encoder needs a fresh IDR to carry SPS/PPS.
              forceKeyRef.current = true;
            } catch {
              // reconfigure racing a close; stopCamera handles teardown
            }
          }
        }
      };

      if (typeof el.requestVideoFrameCallback === 'function') {
        const loop = () => {
          grab();
          if (encoderRef.current) {
            captureIdRef.current = el.requestVideoFrameCallback!(loop);
          }
        };
        captureIdRef.current = el.requestVideoFrameCallback(loop);
      } else {
        timerRef.current = window.setInterval(grab, 33);
      }
      setCameraOn(true);
    },
    [stopCamera]
  );

  useEffect(() => {
    return () => reset();
  }, [reset]);

  return {
    canvasRef,
    feed,
    reset,
    supported,
    videoRef: videoElRef,
    encoderSupported,
    cameraOn,
    startCamera,
    stopCamera,
    requestKeyframe,
    feedOrientation,
  };
}
