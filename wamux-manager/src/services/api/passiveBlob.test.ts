import { describe, expect, it } from 'vitest';
import { passiveBlob } from './messages';

describe('passiveBlob', () => {
  it('keeps passive media as is', () => {
    for (const type of ['image/jpeg', 'video/mp4', 'audio/ogg; codecs=opus', 'application/pdf']) {
      const blob = new Blob(['x'], { type });
      expect(passiveBlob(blob)).toBe(blob);
    }
  });

  it('re-types anything that could run as a page', () => {
    for (const type of ['text/html', 'image/svg+xml', 'application/xhtml+xml', 'text/xml', '']) {
      expect(passiveBlob(new Blob(['<script>'], { type })).type).toBe('application/octet-stream');
    }
  });
});
