import { act, useEffect } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import useGroupVideo from './useGroupVideo';

const SPS = [0x67, 0x64, 0x00, 0x1f, 0xac];
const PPS = [0x68, 0xeb, 0xcb];
const nal = (header: number, payload: number[]) =>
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
const keyAU = () => au(nal(0x67, SPS.slice(1)), nal(0x68, PPS.slice(1)), nal(0x65, [0x88]));
const deltaAU = () => au(nal(0x41, [0x9a]));

class StubDecoder {
  static instances: StubDecoder[] = [];
  state = 'unconfigured';
  decodeQueueSize = 0;
  configuredWith: VideoDecoderConfig | null = null;
  chunks: { type: string; timestamp: number }[] = [];
  closed = false;
  constructor(private handlers: { output: (f: unknown) => void; error: (e: Error) => void }) {
    StubDecoder.instances.push(this);
  }
  configure(c: VideoDecoderConfig) {
    this.configuredWith = c;
    this.state = 'configured';
  }
  decode(chunk: EncodedVideoChunk) {
    this.chunks.push({ type: chunk.type, timestamp: chunk.timestamp });
  }
  close() {
    this.closed = true;
    this.state = 'closed';
  }
  emitFrame() {
    this.handlers.output({ displayWidth: 640, displayHeight: 360, close: () => undefined });
  }
}

class StubChunk {
  constructor(init: { type: string; timestamp: number; data: unknown }) {
    Object.assign(this, init);
  }
}

type HookApi = ReturnType<typeof useGroupVideo>;

function Probe({ apiRef }: { apiRef: { current: HookApi | null } }) {
  const video = useGroupVideo();
  useEffect(() => {
    apiRef.current = video;
  });
  return (
    <div>
      {video.participants.map((pid) => (
        <canvas key={pid} ref={(el) => video.registerCanvas(pid, el)} />
      ))}
    </div>
  );
}

describe('useGroupVideo', () => {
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

  it('creates an independent decoder per participant and drops deltas before keyframes', async () => {
    await render();
    await act(async () => {
      api.current!.feedParticipant('p1', 0, deltaAU());
    });
    expect(api.current!.participants).toEqual(['p1']);
    // No SPS/PPS yet: no decoder exists and the delta is ignored.
    expect(StubDecoder.instances).toHaveLength(0);

    await act(async () => {
      api.current!.feedParticipant('p1', 2, keyAU());
      api.current!.feedParticipant('p2', 0, keyAU());
    });
    expect(api.current!.participants).toEqual(['p1', 'p2']);
    expect(StubDecoder.instances).toHaveLength(2);
    expect(StubDecoder.instances[0].chunks.map((c) => c.type)).toEqual(['key']);
    expect(StubDecoder.instances[1].chunks.map((c) => c.type)).toEqual(['key']);

    await act(async () => {
      api.current!.feedParticipant('p1', 2, deltaAU());
    });
    expect(StubDecoder.instances[0].chunks.map((c) => c.type)).toEqual(['key', 'delta']);
    expect(StubDecoder.instances[1].chunks).toHaveLength(1);

    await act(async () => {
      api.current!.reset();
    });
    expect(api.current!.participants).toEqual([]);
    expect(StubDecoder.instances.every((d) => d.closed)).toBe(true);
  });
});
