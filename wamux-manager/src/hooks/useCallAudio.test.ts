import { describe, expect, it } from 'vitest';
import { decodeAudioFrame, prependFrameKind } from './useCallAudio';

const frame = (samples: number[]) => {
  const bytes = new Uint8Array(1 + samples.length * 2);
  bytes[0] = 0x01;
  const view = new DataView(bytes.buffer);
  samples.forEach((s, i) => view.setInt16(1 + i * 2, s, true));
  return bytes.buffer;
};

describe('decodeAudioFrame', () => {
  it('decodes s16le samples after the type byte', () => {
    const out = decodeAudioFrame(frame([0, 16384, -16384, 32767, -32768]));
    expect(out).not.toBeNull();
    expect(Array.from(out!)).toEqual([0, 0.5, -0.5, 32767 / 32768, -1]);
  });

  it('ignores a trailing odd byte', () => {
    const bytes = new Uint8Array(frame([16384]));
    const withExtra = new Uint8Array(bytes.length + 1);
    withExtra.set(bytes);
    const out = decodeAudioFrame(withExtra.buffer);
    expect(Array.from(out!)).toEqual([0.5]);
  });

  it('returns null for non-audio and short frames', () => {
    const video = new Uint8Array([0x02, 1, 2, 3]).buffer;
    expect(decodeAudioFrame(video)).toBeNull();
    expect(decodeAudioFrame(new Uint8Array([0x01, 0]).buffer)).toBeNull();
    expect(decodeAudioFrame(new ArrayBuffer(0))).toBeNull();
  });
});

describe('prependFrameKind', () => {
  it('prefixes the bridge kind byte without touching the payload', () => {
    const framed = prependFrameKind(0x02, new Uint8Array([0, 0, 0, 1, 0x67]));
    expect(Array.from(framed)).toEqual([0x02, 0, 0, 0, 1, 0x67]);
  });
});
