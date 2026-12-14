import { act, useEffect } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import useCallVideo from './useCallVideo';

const SPS = [0x67, 0x64, 0x00, 0x1f, 0xac];
const PPS = [0x68, 0xeb, 0xcb];

const nal = (header: number, payload: number[]): Uint8Array =>
  new Uint8Array([0, 0, 0, 1, header, ...payload]);

const au = (...nals: Uint8Array[]): ArrayBuffer => {
  const total = nals.reduce((n, p) => n + p.length, 0);
  const out = new Uint8Array(total);
  let o = 0;
  for (const p of nals) {
    out.set(p, o);
    o += p.length;
  }
  return out.buffer;
};

const keyAU = () => au(nal(0x67, SPS.slice(1)), nal(0x68, PPS.slice(1)), nal(0x65, [0x88, 0x84]));
const deltaAU = () => au(nal(0x41, [0x9a, 0x22]));
const deltaWithParamsAU = () =>
  au(nal(0x67, SPS.slice(1)), nal(0x68, PPS.slice(1)), nal(0x41, [0x9a, 0x22]));

interface StubFrame {
  displayWidth: number;
  displayHeight: number;
  closed: boolean;
  close(): void;
}

class StubDecoder {
  static instances: StubDecoder[] = [];
  state = 'unconfigured';
  decodeQueueSize = 0;
  configuredWith: VideoDecoderConfig | null = null;
  chunks: { type: string; timestamp: number }[] = [];
  closed = false;
  private handlers: {
    output: (frame: StubFrame) => void;
    error: (err: Error) => void;
  };

  constructor(handlers: { output: (frame: StubFrame) => void; error: (err: Error) => void }) {
    this.handlers = handlers;
    StubDecoder.instances.push(this);
  }

  configure(config: VideoDecoderConfig) {
    this.configuredWith = config;
    this.state = 'configured';
  }

  decode(chunk: EncodedVideoChunk) {
    this.chunks.push({ type: chunk.type, timestamp: chunk.timestamp });
  }

  close() {
    this.closed = true;
    this.state = 'closed';
  }

  emitFrame(width = 640, height = 480): StubFrame {
    const frame: StubFrame = {
      displayWidth: width,
      displayHeight: height,
      closed: false,
      close() {
        this.closed = true;
      },
    };
    this.handlers.output(frame);
    return frame;
  }
}

class StubChunk {
  type: string;
  timestamp: number;
  data: unknown;
  constructor(init: { type: string; timestamp: number; data: unknown }) {
    this.type = init.type;
    this.timestamp = init.timestamp;
    this.data = init.data;
  }
}

type HookApi = ReturnType<typeof useCallVideo>;

function Probe({ apiRef }: { apiRef: { current: HookApi | null } }) {
  const video = useCallVideo();
  const { canvasRef } = video;
  useEffect(() => {
    apiRef.current = video;
  });
  return <canvas ref={canvasRef} />;
}

describe('useCallVideo', () => {
  let ui: MountedUI;
  const api: { current: HookApi | null } = { current: null };

  beforeEach(() => {
    StubDecoder.instances = [];
    (globalThis as Record<string, unknown>).VideoDecoder = StubDecoder;
    (globalThis as Record<string, unknown>).EncodedVideoChunk = StubChunk;
    ui = mountUI();
  });

  afterEach(() => {
    ui.unmount();
    delete (globalThis as Record<string, unknown>).VideoDecoder;
    delete (globalThis as Record<string, unknown>).EncodedVideoChunk;
    vi.clearAllMocks();
  });

  const render = async () => {
    await act(async () => {
      ui.render(<Probe apiRef={api} />);
    });
  };

  it('configures on the first keyframe and decodes key then delta in order', async () => {
    await render();
    expect(api.current!.supported).toBe(true);

    await act(async () => {
      api.current!.feed(keyAU());
    });
    expect(StubDecoder.instances).toHaveLength(1);
    const dec = StubDecoder.instances[0];
    expect(dec.configuredWith?.codec).toBe('avc1.64001f');
    expect(dec.chunks).toEqual([{ type: 'key', timestamp: 33333 }]);

    await act(async () => {
      api.current!.feed(deltaAU());
    });
    expect(dec.chunks.map((c) => c.type)).toEqual(['key', 'delta']);
    expect(dec.chunks[1].timestamp).toBeGreaterThan(dec.chunks[0].timestamp);
  });

  it('draws decoded frames to the canvas and always closes them', async () => {
    await render();
    await act(async () => {
      api.current!.feed(keyAU());
    });
    const frame = StubDecoder.instances[0].emitFrame(320, 240);
    expect(frame.closed).toBe(true);
    // jsdom canvas has no 2d backend, but sizing happens regardless.
    expect(ui.host.querySelector('canvas')?.getAttribute('width')).toBe('320');
  });

  it('drops deltas until the first keyframe', async () => {
    await render();
    await act(async () => {
      api.current!.feed(deltaWithParamsAU());
    });
    const dec = StubDecoder.instances[0];
    expect(dec.chunks).toHaveLength(0);
    await act(async () => {
      api.current!.feed(keyAU());
    });
    expect(dec.chunks.map((c) => c.type)).toEqual(['key']);
  });

  it('drops deltas (never keyframes) when the decoder queue is backed up', async () => {
    await render();
    await act(async () => {
      api.current!.feed(keyAU());
    });
    const dec = StubDecoder.instances[0];
    dec.decodeQueueSize = 10;
    await act(async () => {
      api.current!.feed(deltaAU());
    });
    expect(dec.chunks.map((c) => c.type)).toEqual(['key']);
    await act(async () => {
      api.current!.feed(keyAU());
    });
    expect(dec.chunks.map((c) => c.type)).toEqual(['key', 'key']);
  });

  it('reset closes the decoder and waits for a fresh keyframe', async () => {
    await render();
    await act(async () => {
      api.current!.feed(keyAU());
    });
    const dec = StubDecoder.instances[0];
    await act(async () => {
      api.current!.reset();
    });
    expect(dec.closed).toBe(true);
    await act(async () => {
      api.current!.feed(deltaAU());
    });
    expect(dec.chunks.map((c) => c.type)).toEqual(['key']);
  });

  it('reports unsupported when VideoDecoder is absent', async () => {
    delete (globalThis as Record<string, unknown>).VideoDecoder;
    await render();
    expect(api.current!.supported).toBe(false);
    await act(async () => {
      api.current!.feed(keyAU());
    });
    expect(StubDecoder.instances).toHaveLength(0);
  });
});
