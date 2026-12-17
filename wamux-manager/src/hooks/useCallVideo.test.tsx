import { act, useEffect } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import useCallVideo, { nextBitrateIndex, VIDEO_BITRATES } from './useCallVideo';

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

  it('rotates portrait peer frames upright from bridge orientation', async () => {
    const ctx = {
      save: vi.fn(),
      restore: vi.fn(),
      translate: vi.fn(),
      rotate: vi.fn(),
      drawImage: vi.fn(),
    };
    const original = HTMLCanvasElement.prototype.getContext;
    HTMLCanvasElement.prototype.getContext =
      (() => ctx) as unknown as typeof HTMLCanvasElement.prototype.getContext;
    try {
      await render();
      await act(async () => {
        api.current!.feed(keyAU());
      });
      await act(async () => {
        api.current!.feedOrientation(1);
      });
      StubDecoder.instances[0].emitFrame(640, 480);
      const canvas = ui.host.querySelector('canvas')!;
      expect(canvas.width).toBe(480);
      expect(canvas.height).toBe(640);
      expect(ctx.rotate).toHaveBeenCalledWith(Math.PI / 2);
      expect(ctx.drawImage).toHaveBeenCalled();
      expect(ctx.restore).toHaveBeenCalled();
    } finally {
      HTMLCanvasElement.prototype.getContext = original;
    }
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

class StubEncoder {
  static instances: StubEncoder[] = [];
  state = 'unconfigured';
  configuredWith: VideoEncoderConfig | null = null;
  encodes: { keyFrame: boolean }[] = [];
  closed = false;
  private handlers: {
    output: (chunk: { byteLength: number; copyTo: (dest: Uint8Array) => void }) => void;
    error: (err: Error) => void;
  };

  constructor(handlers: StubEncoder['handlers']) {
    this.handlers = handlers;
    StubEncoder.instances.push(this);
  }

  configure(config: VideoEncoderConfig) {
    this.configuredWith = config;
    this.state = 'configured';
  }

  encode(_frame: unknown, options?: { keyFrame?: boolean }) {
    this.encodes.push({ keyFrame: options?.keyFrame ?? false });
  }

  close() {
    this.closed = true;
    this.state = 'closed';
  }

  emitChunk(bytes: number[]) {
    this.handlers.output({
      byteLength: bytes.length,
      copyTo: (dest: Uint8Array) => dest.set(bytes),
    });
  }
}

class StubVideoFrame {
  static instances: StubVideoFrame[] = [];
  closed = false;
  constructor(
    public source: unknown,
    public init: { timestamp: number; duration?: number }
  ) {
    StubVideoFrame.instances.push(this);
  }
  close() {
    this.closed = true;
  }
}

describe('useCallVideo camera sender', () => {
  let ui: MountedUI;
  const api: { current: HookApi | null } = { current: null };
  const track = { stop: vi.fn() };
  const stream = { getTracks: () => [track] };

  beforeEach(() => {
    StubEncoder.instances = [];
    StubVideoFrame.instances = [];
    (globalThis as Record<string, unknown>).VideoDecoder = StubDecoder;
    (globalThis as Record<string, unknown>).EncodedVideoChunk = StubChunk;
    (globalThis as Record<string, unknown>).VideoEncoder = StubEncoder;
    (globalThis as Record<string, unknown>).VideoFrame = StubVideoFrame;
    vi.stubGlobal(
      'navigator',
      Object.assign(globalThis.navigator, {
        mediaDevices: { getUserMedia: vi.fn(async () => stream) },
      })
    );
    HTMLMediaElement.prototype.play = async () => undefined;
    ui = mountUI();
  });

  afterEach(() => {
    ui.unmount();
    vi.useRealTimers();
    vi.unstubAllGlobals();
    delete (globalThis as Record<string, unknown>).VideoDecoder;
    delete (globalThis as Record<string, unknown>).EncodedVideoChunk;
    delete (globalThis as Record<string, unknown>).VideoEncoder;
    delete (globalThis as Record<string, unknown>).VideoFrame;
    vi.clearAllMocks();
  });

  const render = async () => {
    await act(async () => {
      ui.render(<Probe apiRef={api} />);
    });
  };

  it('encodes camera frames as annexb and ships access units to the bridge', async () => {
    vi.useFakeTimers();
    await render();
    expect(api.current!.encoderSupported).toBe(true);

    const sent: ArrayBuffer[] = [];
    await act(async () => {
      await api.current!.startCamera((au) => sent.push(au));
    });
    expect(api.current!.cameraOn).toBe(true);
    expect(StubEncoder.instances).toHaveLength(1);
    const enc = StubEncoder.instances[0];
    expect(enc.configuredWith?.codec).toBe('avc1.640028');
    expect(enc.configuredWith?.avc).toEqual({ format: 'annexb' });

    // Interval fallback drives grabs in jsdom (no rVFC).
    await act(async () => {
      await vi.advanceTimersByTimeAsync(100);
    });
    expect(enc.encodes.length).toBeGreaterThanOrEqual(2);
    expect(enc.encodes[0].keyFrame).toBe(true);
    expect(enc.encodes[1].keyFrame).toBe(false);
    expect(StubVideoFrame.instances.every((f) => f.closed)).toBe(true);

    enc.emitChunk([0, 0, 0, 1, 0x67, 9]);
    expect(sent).toHaveLength(1);
    expect(Array.from(new Uint8Array(sent[0]))).toEqual([0, 0, 0, 1, 0x67, 9]);

    // A peer keyframe request forces the next encoded frame to be an IDR.
    await act(async () => {
      api.current!.requestKeyframe();
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(40);
    });
    expect(enc.encodes[enc.encodes.length - 1].keyFrame).toBe(true);

    await act(async () => {
      api.current!.stopCamera();
    });
    expect(api.current!.cameraOn).toBe(false);
    expect(enc.closed).toBe(true);
    expect(track.stop).toHaveBeenCalled();
  });

  it('configures a portrait capture for portrait cameras', async () => {
    Object.defineProperty(HTMLVideoElement.prototype, 'videoWidth', {
      configurable: true,
      get: () => 720,
    });
    Object.defineProperty(HTMLVideoElement.prototype, 'videoHeight', {
      configurable: true,
      get: () => 1280,
    });
    try {
      await render();
      await act(async () => {
        await api.current!.startCamera(() => undefined);
      });
      const enc = StubEncoder.instances[0];
      expect(enc.configuredWith?.width).toBe(360);
      expect(enc.configuredWith?.height).toBe(640);
    } finally {
      Reflect.deleteProperty(HTMLVideoElement.prototype, 'videoWidth');
      Reflect.deleteProperty(HTMLVideoElement.prototype, 'videoHeight');
    }
  });
});

describe('nextBitrateIndex (adaptive outbound bitrate)', () => {
  it('steps down when the encoder queue is backed up', () => {
    expect(nextBitrateIndex(1, 5)).toBe(0);
    expect(nextBitrateIndex(0, 5)).toBe(0);
  });

  it('steps up only when the queue is empty and clamps to the ladder', () => {
    expect(nextBitrateIndex(1, 0)).toBe(2);
    expect(nextBitrateIndex(2, 0)).toBe(VIDEO_BITRATES.length - 1);
  });

  it('keeps the current tier when the queue is moderately busy', () => {
    expect(nextBitrateIndex(1, 2)).toBe(1);
  });
});
