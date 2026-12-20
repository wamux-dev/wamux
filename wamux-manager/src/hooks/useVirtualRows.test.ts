import { describe, expect, it } from 'vitest';

import { buildVirtualOffsets, computeVirtualRange } from './useVirtualRows';

describe('virtual thread math', () => {
  it('builds cumulative offsets from measured and estimated rows', () => {
    const keys = Array.from({ length: 5 }, (_, i) => `m${i}`);
    const heights = new Map<string, number>([
      ['m0', 50],
      ['m2', 120],
    ]);
    const { offsets, total } = buildVirtualOffsets(keys, heights, 80);
    expect(Array.from(offsets)).toEqual([0, 50, 130, 250, 330, 410]);
    expect(total).toBe(410);
  });

  it('returns only the rows intersecting the viewport plus overscan', () => {
    const keys = Array.from({ length: 100 }, (_, i) => `m${i}`);
    const { offsets } = buildVirtualOffsets(keys, new Map(), 50);

    const startRange = computeVirtualRange(offsets, 0, 100, 0, 50);
    expect(startRange.start).toBe(0);
    expect(startRange.end).toBe(2);
    expect(startRange.topPad).toBe(0);
    expect(startRange.bottomPad).toBe(5000 - 100);

    const middle = computeVirtualRange(offsets, 1000, 100, 1, 50);
    // scrollTop 1000 is row 20; overscan one row before and after.
    expect(middle.start).toBe(19);
    expect(middle.end).toBe(23);
    expect(middle.topPad).toBe(19 * 50);
    expect(middle.bottomPad).toBe(5000 - 23 * 50);

    const bottom = computeVirtualRange(offsets, 4950, 100, 0, 50);
    expect(bottom.end).toBe(100);
    expect(bottom.bottomPad).toBe(0);
  });

  it('handles empty lists', () => {
    const { offsets, total } = buildVirtualOffsets([], new Map(), 50);
    expect(total).toBe(0);
    expect(computeVirtualRange(offsets, 0, 500, 4, 50)).toEqual({
      start: 0,
      end: 0,
      topPad: 0,
      bottomPad: 0,
      total: 0,
    });
  });
});
