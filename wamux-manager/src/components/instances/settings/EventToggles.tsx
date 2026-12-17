import { CheckCheck, X } from "lucide-react";
import { Button, Switch } from "@/components/ui";
import { useI18n } from "@/i18n/I18nContext";
import { cn } from "@/utils/cn";
import '@/i18n/namespaces/instanceSettings';

/**
 * Every subscribable event WaMux emits, in the order the backend accepts them.
 * KEEP IN SYNC with pkg/internal/event_types.AllEventTypes (and the labels in
 * instanceSettings namespace).
 */
export const CHANNEL_EVENT_TYPES = [
  "MESSAGE",
  "SEND_MESSAGE",
  "READ_RECEIPT",
  "PRESENCE",
  "HISTORY_SYNC",
  "CHAT_PRESENCE",
  "CALL",
  "CONNECTION",
  "QRCODE",
  "LABEL",
  "CONTACT",
  "GROUP",
  "NEWSLETTER",
  "TEMPLATE",
  "CLOUD_ACCOUNT",
  "IDENTITY",
  "BUTTON_CLICK",
  "PICTURE",
  "USER_ABOUT",
  "PASSKEY",
] as const;

export type ChannelEventType = (typeof CHANNEL_EVENT_TYPES)[number];

export function toggleChannelEvent(
  events: string[],
  event: string,
  allEvents: readonly string[] = CHANNEL_EVENT_TYPES
): string[] {
  if (events.includes("ALL")) {
    return allEvents.filter((item) => item !== event);
  }
  if (events.includes(event)) {
    return events.filter((item) => item !== event);
  }
  return [...events, event];
}

interface EventTogglesProps {
  /** Stable prefix for element ids so multiple channels can render side by side. */
  idPrefix: string;
  events: string[];
  onChange: (events: string[]) => void;
  disabled?: boolean;
}

/**
 * Per-channel event picker styled as switches instead of raw checkboxes, with
 * Mark All / Unmark All controls like Evolution API's events screens.
 */
export default function EventToggles({
  idPrefix,
  events,
  onChange,
  disabled = false,
}: EventTogglesProps) {
  const { t } = useI18n();
  const allEvents = CHANNEL_EVENT_TYPES;
  const allSelected = events.includes("ALL");
  const selected = new Set(events);
  const selectedCount = allSelected
    ? allEvents.length
    : allEvents.filter((event) => selected.has(event)).length;
  const noneSelected = !allSelected && selectedCount === 0;

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-xs text-muted-foreground" aria-live="polite">
          {t("instanceSettings.events.selectedCount", {
            count: selectedCount,
            total: allEvents.length,
          })}
        </p>
        <div className="flex items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="h-7 gap-1.5 px-2 text-xs"
            disabled={disabled || allSelected}
            onClick={() => onChange(["ALL"])}
          >
            <CheckCheck className="h-3.5 w-3.5" />
            {t("instanceSettings.events.markAll")}
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="h-7 gap-1.5 px-2 text-xs"
            disabled={disabled || noneSelected}
            onClick={() => onChange([])}
          >
            <X className="h-3.5 w-3.5" />
            {t("instanceSettings.events.unmarkAll")}
          </Button>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
        {allEvents.map((event) => {
          const checked = allSelected || selected.has(event);
          return (
            <label
              key={event}
              htmlFor={`${idPrefix}-${event}`}
              className={cn(
                "flex items-center justify-between gap-3 rounded-lg border px-3 py-2 transition-colors",
                checked
                  ? "border-primary/40 bg-primary/5"
                  : "border-input/60 bg-background/40 hover:bg-accent/40",
                disabled ? "cursor-not-allowed opacity-60" : "cursor-pointer"
              )}
            >
              <span className="min-w-0 text-sm text-foreground">
                {t(`instanceSettings.events.${event}`)}
              </span>
              <Switch
                id={`${idPrefix}-${event}`}
                checked={checked}
                disabled={disabled}
                onChange={() => onChange(toggleChannelEvent(events, event, allEvents))}
              />
            </label>
          );
        })}
      </div>
    </div>
  );
}
