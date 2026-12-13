import type { MouseEvent } from 'react';

const BARS = 56;

/**
 * Recording waveform: `levels` are recent mic levels (0..1, oldest first).
 * While recording (no progress), captured bars render solid and the rest
 * faint dots on the right. While previewing a paused take, `progress`
 * (0..1) splits played bars from upcoming ones, and clicking seeks.
 */
export default function VoiceWaveform({
  levels,
  progress = null,
  onSeek,
  label,
}: {
  levels: number[];
  progress?: number | null;
  onSeek?: (fraction: number) => void;
  label: string;
}) {
  const handleClick = (event: MouseEvent<HTMLDivElement>) => {
    if (!onSeek) return;
    const rect = event.currentTarget.getBoundingClientRect();
    if (rect.width <= 0) return;
    const fraction = (event.clientX - rect.left) / rect.width;
    onSeek(Math.min(1, Math.max(0, fraction)));
  };

  return (
    <div
      role={onSeek ? 'slider' : undefined}
      aria-label={label}
      aria-valuemin={onSeek ? 0 : undefined}
      aria-valuemax={onSeek ? 1 : undefined}
      aria-valuenow={onSeek ? Math.round((progress ?? 0) * 100) : undefined}
      onClick={handleClick}
      className={`flex h-7 min-w-0 flex-1 items-center gap-[2px] ${onSeek ? 'cursor-pointer' : ''}`}
      data-testid="voice-waveform"
    >
      {Array.from({ length: BARS }, (_, index) => {
        const level = levels[index];
        const played = progress !== null && index / BARS <= progress;
        const upcoming = progress !== null && !played;
        const height = level !== undefined ? Math.max(3, Math.round(level * 24)) : 3;
        return (
          <span
            key={index}
            style={{ height: `${height}px` }}
            className={`w-[3px] shrink-0 rounded-full ${
              played ? 'bg-foreground' : upcoming ? 'bg-foreground/30' : 'bg-foreground'
            } ${level === undefined ? 'opacity-30' : ''}`}
          />
        );
      })}
    </div>
  );
}
