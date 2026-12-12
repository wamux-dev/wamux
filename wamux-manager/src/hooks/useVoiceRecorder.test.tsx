import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { useVoiceRecorder, type VoiceRecording } from './useVoiceRecorder';

interface FakeRecorder {
  mimeType: string;
  state: string;
  ondataavailable: ((event: { data: Blob }) => void) | null;
  onstop: (() => void) | null;
  start: (timeslice?: number) => void;
  stop: () => void;
  pause: () => void;
  resume: () => void;
  requestData: () => void;
}

let recorders: FakeRecorder[] = [];
const trackStop = vi.fn();

class FakeMediaRecorder implements FakeRecorder {
  mimeType: string;
  state = 'inactive';
  ondataavailable: FakeRecorder['ondataavailable'] = null;
  onstop: FakeRecorder['onstop'] = null;

  constructor(_stream: unknown, options?: { mimeType?: string }) {
    this.mimeType = options?.mimeType ?? 'audio/webm';
    recorders.push(this);
  }

  static isTypeSupported(mime: string) {
    return mime.startsWith('audio/webm');
  }

  start() {
    this.state = 'recording';
  }

  stop() {
    this.state = 'inactive';
    this.onstop?.();
  }

  pause() {
    this.state = 'paused';
  }

  resume() {
    this.state = 'recording';
  }

  requestData() {}
}

function Probe({ onReady }: { onReady: (api: ReturnType<typeof useVoiceRecorder>) => void }) {
  const api = useVoiceRecorder();
  onReady(api);
  return (
    <div>
      <span data-testid="recording">{String(api.recording)}</span>
      <span data-testid="supported">{String(api.supported)}</span>
      <span data-testid="status">{api.status}</span>
      <span data-testid="preview">{api.previewBlob ? api.previewBlob.size : -1}</span>
    </div>
  );
}

describe('useVoiceRecorder', () => {
  let ui: MountedUI;
  let api: ReturnType<typeof useVoiceRecorder>;

  beforeEach(() => {
    recorders = [];
    trackStop.mockClear();
    Object.defineProperty(navigator, 'mediaDevices', {
      configurable: true,
      value: {
        getUserMedia: vi.fn(async () => ({
          getTracks: () => [{ stop: trackStop }],
        })),
      },
    });
    Object.defineProperty(globalThis, 'MediaRecorder', {
      configurable: true,
      value: FakeMediaRecorder,
    });
    ui = mountUI();
  });

  afterEach(() => {
    ui.unmount();
    ui.host.remove();
    vi.restoreAllMocks();
  });

  const render = async () => {
    await act(async () => {
      ui.render(
        <Probe
          onReady={(next) => {
            api = next;
          }}
        />
      );
    });
  };

  it('captures chunks into a blob and releases the mic on stop', async () => {
    await render();
    expect(api.supported).toBe(true);

    await act(async () => {
      await api.start();
    });
    expect(document.querySelector('[data-testid="recording"]')?.textContent).toBe('true');

    const recorder = recorders[0];
    act(() => {
      recorder.ondataavailable?.({ data: new Blob(['abc'], { type: 'audio/webm' }) });
    });

    const box: { value: VoiceRecording | null } = { value: null };
    await act(async () => {
      box.value = await api.stop();
    });

    expect(box.value).not.toBeNull();
    expect(box.value?.blob.size).toBe(3);
    expect(box.value?.mimeType).toContain('audio/webm');
    expect(document.querySelector('[data-testid="recording"]')?.textContent).toBe('false');
    expect(trackStop).toHaveBeenCalled();
  });

  it('discards on cancel without resolving audio', async () => {
    await render();
    await act(async () => {
      await api.start();
    });
    act(() => {
      recorders[0].ondataavailable?.({ data: new Blob(['x']) });
    });

    await act(async () => {
      api.cancel();
    });

    expect(document.querySelector('[data-testid="recording"]')?.textContent).toBe('false');
    expect(trackStop).toHaveBeenCalled();
    expect(await api.stop()).toBeNull();
  });

  it('pauses with a preview snapshot, resumes, and stop-from-paused keeps every chunk', async () => {
    await render();
    await act(async () => {
      await api.start();
    });
    const recorder = recorders[0];
    act(() => {
      recorder.ondataavailable?.({ data: new Blob(['abc']) });
    });

    await act(async () => {
      api.pause();
    });
    expect(document.querySelector('[data-testid="status"]')?.textContent).toBe('paused');
    // Preview holds exactly what was recorded before the pause.
    expect(document.querySelector('[data-testid="preview"]')?.textContent).toBe('3');

    await act(async () => {
      api.resume();
    });
    expect(document.querySelector('[data-testid="status"]')?.textContent).toBe('recording');
    expect(document.querySelector('[data-testid="preview"]')?.textContent).toBe('-1');
    act(() => {
      recorder.ondataavailable?.({ data: new Blob(['de']) });
    });

    // Pause again and stop from paused: both chunks survive. The snapshot
    // taken at the second pause must not leak into later writes.
    await act(async () => {
      api.pause();
    });
    expect(document.querySelector('[data-testid="preview"]')?.textContent).toBe('5');

    const box: { value: VoiceRecording | null } = { value: null };
    await act(async () => {
      box.value = await api.stop();
    });
    expect(box.value?.blob.size).toBe(5);
    expect(document.querySelector('[data-testid="status"]')?.textContent).toBe('idle');
  });
});
