// Annex-B H.264 (as carried by the call media bridge, frame type 0x02)
// to the AVCC form WebCodecs' VideoDecoder consumes. Pure and dependency
// free so the conversion is unit-testable without a browser decoder.

export interface NALUnit {
  type: number;
  data: Uint8Array;
}

/** Split one Annex-B access unit on start codes (3- and 4-byte forms). */
export function splitAnnexB(au: Uint8Array): NALUnit[] {
  const units: NALUnit[] = [];
  const pushUnit = (from: number, to: number) => {
    // Strip trailing zero bytes: the zero_byte before a 4-byte start code
    // and trailing_zero_8bits both show up here and decoders prefer the
    // NAL payload without them.
    while (to > from && au[to - 1] === 0) to--;
    if (to <= from) return;
    const data = au.subarray(from, to);
    units.push({ type: data[0] & 0x1f, data });
  };

  let start = -1;
  let i = 0;
  while (i + 2 < au.length) {
    if (au[i] === 0 && au[i + 1] === 0 && au[i + 2] === 1) {
      if (start >= 0) pushUnit(start, i);
      start = i + 3;
      i += 3;
      continue;
    }
    if (au[i] === 0 && au[i + 1] === 0 && au[i + 2] === 0 && au[i + 3] === 1) {
      if (start >= 0) pushUnit(start, i);
      start = i + 4;
      i += 4;
      continue;
    }
    i++;
  }
  if (start >= 0) pushUnit(start, au.length);
  return units;
}

function toHex(bytes: Uint8Array): string {
  let out = '';
  for (const b of bytes) out += b.toString(16).padStart(2, '0');
  return out;
}

/** `avc1.PPCCLL` codec string from SPS bytes 1..3. */
export function avcCodecString(sps: Uint8Array): string {
  return `avc1.${toHex(sps.subarray(1, 4))}`;
}

function buildDescription(sps: Uint8Array, pps: Uint8Array): Uint8Array {
  const out = new Uint8Array(7 + 2 + sps.length + 2 + pps.length);
  let o = 0;
  out[o++] = 1;
  out[o++] = sps[1];
  out[o++] = sps[2];
  out[o++] = sps[3];
  out[o++] = 0xff;
  out[o++] = 0xe1;
  out[o++] = (sps.length >> 8) & 0xff;
  out[o++] = sps.length & 0xff;
  out.set(sps, o);
  o += sps.length;
  out[o++] = 1;
  out[o++] = (pps.length >> 8) & 0xff;
  out[o++] = pps.length & 0xff;
  out.set(pps, o);
  return out;
}

export interface ConvertedAccessUnit {
  /** Length-prefixed (4-byte BE) NAL payload, SPS/PPS/AUD/SEI stripped. */
  data: Uint8Array;
  isKey: boolean;
  /** avcC description; present only when SPS/PPS changed since last time. */
  description?: Uint8Array;
  sps: Uint8Array;
}

/**
 * Stateful Annex-B → AVCC converter. SPS/PPS are cached as they appear
 * (senders put them in-band on IDR access units, but not guaranteed on
 * every one); a description is emitted when they change so the caller can
 * (re)configure the decoder. Access units without any slice NAL, or
 * before SPS+PPS have been seen, convert to null (nothing decodable yet).
 */
export class AnnexBConverter {
  private sps: Uint8Array | null = null;
  private pps: Uint8Array | null = null;
  private descKey = '';

  reset() {
    this.sps = null;
    this.pps = null;
    this.descKey = '';
  }

  convert(au: Uint8Array): ConvertedAccessUnit | null {
    const kept: Uint8Array[] = [];
    let isKey = false;
    for (const nal of splitAnnexB(au)) {
      switch (nal.type) {
        case 7: // SPS — needed for the avcC description (first 4 bytes at least)
          if (nal.data.length >= 4) this.sps = nal.data;
          break;
        case 8: // PPS
          if (nal.data.length >= 1) this.pps = nal.data;
          break;
        case 9: // AUD
        case 6: // SEI
          break;
        default:
          kept.push(nal.data);
          if (nal.type === 5) isKey = true;
      }
    }
    if (kept.length === 0 || !this.sps || !this.pps) return null;

    let total = 0;
    for (const nal of kept) total += 4 + nal.length;
    const data = new Uint8Array(total);
    let o = 0;
    for (const nal of kept) {
      data[o++] = (nal.length >> 24) & 0xff;
      data[o++] = (nal.length >> 16) & 0xff;
      data[o++] = (nal.length >> 8) & 0xff;
      data[o++] = nal.length & 0xff;
      data.set(nal, o);
      o += nal.length;
    }

    const key = `${toHex(this.sps)}|${toHex(this.pps)}`;
    let description: Uint8Array | undefined;
    if (key !== this.descKey) {
      this.descKey = key;
      description = buildDescription(this.sps, this.pps);
    }
    return { data, isKey, description, sps: this.sps };
  }
}
