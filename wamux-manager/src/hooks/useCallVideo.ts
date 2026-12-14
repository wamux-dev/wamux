import { useCallback, useEffect, useRef } from 'react';

import { AnnexBConverter, avcCodecString } from '@/utils/h264';

/**
 * Peer-video receiver for a joined call: Annex-B H.264 access units from
 * the media bridge (frame type 0x02) are converted to AVCC and decoded
 * with WebCodecs into the returned canvas. Browsers without VideoDecoder
 * report `supported: false` and the caller keeps the audio-only notice.
 *
 * Policies mirror the bridge's own assembler: nothing decodes before the
 * first IDR, and when the decoder falls behind, delta frames are dropped
 * (never keyframes) rather than buffering latency. Bridge frames carry
 * no timestamps, so a synthetic 30fps clock is used — approximate
 * lip-sync by design.
 */
export default function useCallVideo() {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const decoderRef = useRef<VideoDecoder | null>(null);
  const converterRef = useRef(new AnnexBConverter());
  const startedRef = useRef(false);
  const timestampRef = useRef(0);
  const supported = typeof VideoDecoder !== 'undefined';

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
    closeDecoder();
    converterRef.current = new AnnexBConverter();
    timestampRef.current = 0;
  }, [closeDecoder]);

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

  useEffect(() => {
    return () => reset();
  }, [reset]);

  return { canvasRef, feed, reset, supported };
}
