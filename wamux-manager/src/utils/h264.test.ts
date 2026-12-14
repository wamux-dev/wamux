import { describe, expect, it } from 'vitest';

import { AnnexBConverter, avcCodecString, splitAnnexB } from './h264';

const nal = (type: number, payload: number[], fourByte = true): Uint8Array => {
  const start = fourByte ? [0, 0, 0, 1] : [0, 0, 1];
  return new Uint8Array([...start, type, ...payload]);
};

const SPS = [0x67, 0x64, 0x00, 0x1f, 0xac, 0xd9, 0x41];
const PPS = [0x68, 0xeb, 0xcb, 0xcb, 0x22];
const IDR = [0x65, 0x88, 0x84, 0x21, 0xa0];
const DELTA = [0x41, 0x9a, 0x22, 0x11, 0x77];

const concat = (...parts: Uint8Array[]): Uint8Array => {
  const total = parts.reduce((n, p) => n + p.length, 0);
  const out = new Uint8Array(total);
  let o = 0;
  for (const p of parts) {
    out.set(p, o);
    o += p.length;
  }
  return out;
};

describe('splitAnnexB', () => {
  it('splits 3- and 4-byte start codes and reports NAL types', () => {
    const au = concat(nal(9, [0xf0]), nal(SPS[0], SPS.slice(1), false), nal(IDR[0], IDR.slice(1)));
    const units = splitAnnexB(au);
    expect(units.map((u) => u.type)).toEqual([9, 7, 5]);
    expect(Array.from(units[2].data)).toEqual(IDR);
  });

  it('strips trailing zero bytes from NAL payloads', () => {
    const au = concat(nal(IDR[0], [...IDR.slice(1), 0, 0]), nal(DELTA[0], DELTA.slice(1)));
    const units = splitAnnexB(au);
    expect(Array.from(units[0].data)).toEqual(IDR);
  });
});

describe('AnnexBConverter', () => {
  it('converts SPS+PPS+IDR: description emitted, payload is length-prefixed slices only', () => {
    const c = new AnnexBConverter();
    const out = c.convert(concat(nal(9, [0xf0]), nal(SPS[0], SPS.slice(1)), nal(PPS[0], PPS.slice(1)), nal(IDR[0], IDR.slice(1))));
    expect(out).not.toBeNull();
    expect(out!.isKey).toBe(true);
    expect(out!.description).toBeDefined();
    // avcC: 1(version) + 3(profile bytes) + FF + E1 + len16+SPS + 01 + len16+PPS
    expect(out!.description!.length).toBe(7 + 2 + SPS.length + 2 + PPS.length);
    expect(out!.description![0]).toBe(1);
    expect(Array.from(out!.data)).toEqual([
      0, 0, 0, IDR.length, ...IDR,
    ]);
    expect(avcCodecString(out!.sps)).toBe('avc1.64001f');
  });

  it('emits the description only when SPS/PPS change', () => {
    const c = new AnnexBConverter();
    const first = c.convert(concat(nal(SPS[0], SPS.slice(1)), nal(PPS[0], PPS.slice(1)), nal(IDR[0], IDR.slice(1))));
    const second = c.convert(concat(nal(DELTA[0], DELTA.slice(1))));
    expect(first!.description).toBeDefined();
    expect(second).not.toBeNull();
    expect(second!.isKey).toBe(false);
    expect(second!.description).toBeUndefined();
    expect(Array.from(second!.data)).toEqual([0, 0, 0, DELTA.length, ...DELTA]);
  });

  it('caches SPS/PPS from a slice-less AU and converts the next IDR without them', () => {
    const c = new AnnexBConverter();
    expect(c.convert(concat(nal(SPS[0], SPS.slice(1)), nal(PPS[0], PPS.slice(1))))).toBeNull();
    const out = c.convert(concat(nal(IDR[0], IDR.slice(1))));
    expect(out).not.toBeNull();
    expect(out!.description).toBeDefined();
  });

  it('re-emits the description when the SPS changes', () => {
    const c = new AnnexBConverter();
    c.convert(concat(nal(SPS[0], SPS.slice(1)), nal(PPS[0], PPS.slice(1)), nal(IDR[0], IDR.slice(1))));
    const sps2 = [0x67, 0x64, 0x00, 0x28, 0xac];
    const out = c.convert(concat(nal(sps2[0], sps2.slice(1)), nal(IDR[0], IDR.slice(1))));
    expect(out!.description).toBeDefined();
    expect(out!.description![2]).toBe(0);
    expect(out!.description![3]).toBe(0x28);
  });

  it('returns null before SPS+PPS are known', () => {
    const c = new AnnexBConverter();
    expect(c.convert(concat(nal(IDR[0], IDR.slice(1))))).toBeNull();
    expect(c.convert(concat(nal(SPS[0], SPS.slice(1)), nal(IDR[0], IDR.slice(1))))).toBeNull();
  });
});
