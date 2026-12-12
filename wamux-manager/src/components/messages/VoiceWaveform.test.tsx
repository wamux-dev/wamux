import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import VoiceWaveform from './VoiceWaveform';

describe('VoiceWaveform', () => {
  let ui: MountedUI;

  beforeEach(() => {
    ui = mountUI();
  });

  afterEach(() => {
    ui.unmount();
    ui.host.remove();
  });

  const render = async (node: React.ReactNode) => {
    await act(async () => {
      ui.render(node);
    });
  };

  it('renders 56 bars with heights from levels and faint placeholders ahead', async () => {
    await render(<VoiceWaveform levels={[0.1, 0.9]} label="waveform" />);

    const bars = document.querySelectorAll('[data-testid="voice-waveform"] > span');
    expect(bars.length).toBe(56);
    expect((bars[0] as HTMLElement).style.height).toBe('3px');
    expect((bars[1] as HTMLElement).style.height).toBe('22px');
  });

  it('splits played/upcoming bars by progress and seeks on click', async () => {
    const onSeek = vi.fn();
    await render(
      <VoiceWaveform levels={Array.from({ length: 56 }, () => 0.5)} progress={0.5} onSeek={onSeek} label="waveform" />
    );

    const bars = document.querySelectorAll('[data-testid="voice-waveform"] > span');
    const played = [...bars].filter((b) => b.className.includes('bg-foreground') && !b.className.includes('/30'));
    // Bars at index/56 <= 0.5 are played: indices 0..28.
    expect(played.length).toBe(29);

    const track = document.querySelector<HTMLElement>('[data-testid="voice-waveform"]');
    vi.spyOn(track as HTMLElement, 'getBoundingClientRect').mockReturnValue({
      left: 0,
      width: 200,
      top: 0,
      bottom: 28,
      right: 200,
      height: 28,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    } as DOMRect);
    await act(async () => {
      track?.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: 150 }));
    });
    expect(onSeek).toHaveBeenCalledWith(0.75);
  });
});
