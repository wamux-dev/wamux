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

export default function useCallVideo() {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const decoderRef = useRef<VideoDecoder | null>(null);
  const converterRef = useRef(new AnnexBConverter());
  const startedRef = useRef(false);
  const timestampRef = useRef(0);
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
              if (canvas.width !== frame.displayWidth || canvas.height !== frame.displayHeight) {
                canvas.width = frame.displayWidth;
                canvas.height = frame.displayHeight;
              }
              canvas
                .getContext('2d')
                ?.drawImage(frame as unknown as CanvasImageSource, 0, 0);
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

  /** Peer PLI/FIR arrived (bridge 0x03): force an IDR on the next frame. */
  const requestKeyframe = useCallback(() => {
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
      const canvas = captureCanvasRef.current ?? document.createElement('canvas');
      captureCanvasRef.current = canvas;
      canvas.width = 640;
      canvas.height = 360;
      const ctx2d = canvas.getContext('2d');

      const encoder = new VideoEncoder({
        output: (chunk) => {
          const buf = new Uint8Array(chunk.byteLength);
          chunk.copyTo(buf);
          sendVideoRef.current?.(buf.buffer as ArrayBuffer);
        },
        error: () => stopCamera(),
      });
      encoder.configure({
        codec: 'avc1.640028',
        width: 640,
        height: 360,
        bitrate: 700_000,
        framerate: 30,
        avc: { format: 'annexb' },
      });
      encoderRef.current = encoder;
      forceKeyRef.current = true;
      frameCountRef.current = 0;

      const grab = () => {
        const enc = encoderRef.current;
        if (!enc || enc.state !== 'configured') return;
        ctx2d?.drawImage(el, 0, 0, 640, 360);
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
  };
}
