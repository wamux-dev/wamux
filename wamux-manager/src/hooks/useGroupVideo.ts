import { useCallback, useRef, useState } from 'react';

import { AnnexBConverter, avcCodecString } from '@/utils/h264';

/**
 * Per-participant group-call video receiver. Inbound 0x05 frames (participant
 * id + orientation + Annex-B H.264 access unit) are routed here by
 * useCallAudio; each participant gets its own Annex-B converter, WebCodecs
 * decoder and canvas. Decoding policies mirror useCallVideo: nothing decodes
 * before the first IDR, deltas are dropped while the decoder queue is backed
 * up, and a description (SPS/PPS) change recreates that participant's decoder.
 */
interface ParticipantStream {
  converter: AnnexBConverter;
  decoder: VideoDecoder | null;
  started: boolean;
  orientation: number;
  timestamp: number;
  canvas: HTMLCanvasElement | null;
}

export const MAX_GROUP_VIDEO_PARTICIPANTS = 9;

export default function useGroupVideo() {
  const streamsRef = useRef<Map<string, ParticipantStream>>(new Map());
  const [participants, setParticipants] = useState<string[]>([]);
  const supported = typeof VideoDecoder !== 'undefined';

  const registerCanvas = useCallback((participantId: string, canvas: HTMLCanvasElement | null) => {
    const stream = streamsRef.current.get(participantId);
    if (stream) stream.canvas = canvas;
  }, []);

  const feedParticipant = useCallback(
    (participantId: string, orientation: number, accessUnit: ArrayBuffer) => {
      if (typeof VideoDecoder === 'undefined') return;
      const pid = participantId || 'unknown';
      let stream = streamsRef.current.get(pid);
      if (!stream) {
        if (streamsRef.current.size >= MAX_GROUP_VIDEO_PARTICIPANTS) return;
        stream = {
          converter: new AnnexBConverter(),
          decoder: null,
          started: false,
          orientation: 0,
          timestamp: 0,
          canvas: null,
        };
        streamsRef.current.set(pid, stream);
        setParticipants((prev) => (prev.includes(pid) ? prev : [...prev, pid]));
      }
      stream.orientation = ((orientation % 4) + 4) % 4;
      const converted = stream.converter.convert(new Uint8Array(accessUnit));
      if (!converted) return;

      const closeDecoder = () => {
        const dec = stream!.decoder;
        stream!.decoder = null;
        stream!.started = false;
        try {
          dec?.close();
        } catch {
          // already closed
        }
      };

      if (converted.description) {
        closeDecoder();
        const dec = new VideoDecoder({
          output: (frame) => {
            try {
              const canvas = stream!.canvas;
              if (!canvas) return;
              const turns = stream!.orientation;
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
          error: () => {
            if (stream!.decoder === dec) closeDecoder();
          },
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
        stream.decoder = dec;
      }

      const dec = stream.decoder;
      if (!dec || dec.state === 'closed') return;
      if (!converted.isKey && !stream.started) return;
      if (dec.decodeQueueSize > 3 && !converted.isKey) return;
      if (converted.isKey) stream.started = true;
      stream.timestamp += 33333;
      try {
        dec.decode(
          new EncodedVideoChunk({
            type: converted.isKey ? 'key' : 'delta',
            timestamp: stream.timestamp,
            data: converted.data as BufferSource,
          })
        );
      } catch {
        closeDecoder();
      }
    },
    []
  );

  const reset = useCallback(() => {
    for (const stream of streamsRef.current.values()) {
      try {
        stream.decoder?.close();
      } catch {
        // already closed
      }
    }
    streamsRef.current.clear();
    setParticipants([]);
  }, []);

  return { participants, feedParticipant, registerCanvas, reset, supported };
}
