/**
 * Curated emoji grid for the composer. Deliberately a small static set
 * (no emoji-mart dataset): the ~64 most-used reactions/faces cover casual
 * chat without shipping megabytes of Unicode data in the bundle.
 */
const EMOJIS = [
  '😀', '😁', '😂', '🤣', '😊', '😍', '😘', '😎',
  '🤔', '😅', '😭', '😡', '😴', '🥳', '😇', '🤗',
  '😬', '🙄', '😯', '😲', '🥺', '😈', '👻', '💀',
  '👍', '👎', '👏', '🙏', '💪', '🙌', '🤝', '👌',
  '✌️', '🤞', '🫶', '🫡', '❤️', '💔', '💯', '🔥',
  '🎉', '🎂', '⚽', '🏆', '💰', '📱', '💻', '🎵',
  '🚗', '✈️', '☀️', '🌙', '⭐', '💡', '📌', '✅',
  '❌', '❓', '‼️', '👀', '💤', '💩', '🤡', '🥹',
];

export default function EmojiPicker({ onPick }: { onPick: (emoji: string) => void }) {
  return (
    <div
      className="grid max-h-56 w-72 grid-cols-8 gap-0.5 overflow-y-auto rounded-xl border border-border bg-popover p-2 shadow-lg"
      data-testid="emoji-picker"
    >
      {EMOJIS.map((emoji) => (
        <button
          key={emoji}
          type="button"
          onClick={() => onPick(emoji)}
          aria-label={emoji}
          className="rounded-md px-1 py-1 text-lg leading-none transition-transform hover:scale-125 hover:bg-accent"
        >
          {emoji}
        </button>
      ))}
    </div>
  );
}
