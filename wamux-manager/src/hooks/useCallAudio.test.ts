import { describe, expect, it } from 'vitest';
import {
  decodeAudioFrame,
  MAX_JITTER_TARGET,
  MIN_JITTER_TARGET,
  prependFrameKind,
  scheduleAudioFrame,
  type JitterState,
} from './useCallAudio';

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

describe('scheduleAudioFrame (adaptive jitter buffer)', () => {
  it('starts the first frame at now + target and advances the horizon', () => {
    const state: JitterState = { playTime: 0, target: 0.05 };
    expect(scheduleAudioFrame(state, 10, 0.06)).toBeCloseTo(10.05);
    expect(state.playTime).toBeCloseTo(10.11);
    expect(scheduleAudioFrame(state, 10.01, 0.06)).toBeCloseTo(10.11);
    expect(state.playTime).toBeCloseTo(10.17);
  });

  it('grows the target after an underrun, capped at MAX_JITTER_TARGET', () => {
    const state: JitterState = { playTime: 1, target: 0.14 };
    const start = scheduleAudioFrame(state, 5, 0.06);
    expect(state.target).toBeCloseTo(MAX_JITTER_TARGET);
    expect(start).toBeCloseTo(5 + MAX_JITTER_TARGET);
  });

  it('drops frames when the scheduling horizon is too far ahead and shrinks target', () => {
    const state: JitterState = { playTime: 10, target: 0.06 };
    expect(scheduleAudioFrame(state, 1, 0.06)).toBe(-1);
    expect(state.target).toBeCloseTo(Math.max(MIN_JITTER_TARGET, 0.05));
    // Dropping does not advance playTime, so backlog drains over the next frames.
    expect(state.playTime).toBe(10);
  });
});
