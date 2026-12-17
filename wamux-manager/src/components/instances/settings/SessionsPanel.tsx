import { useMemo, useState } from 'react';
import { Button, ConfirmDialog } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import '@/i18n/namespaces/sessions';

export interface SessionsPanelSession {
  id: string;
  title: string;
  subtitle: string;
  status?: string;
}

interface SessionsPanelProps {
  title: string;
  sessions: SessionsPanelSession[];
  busy?: boolean;
  /** Optional status toggle button per row (e.g. pause/resume Typebot). */
  onToggleStatus?: (session: SessionsPanelSession) => void;
  toggleLabel?: (session: SessionsPanelSession) => string;
  deleteLabel: string;
  onDelete: (session: SessionsPanelSession) => void;
  /** Optional external "open" action shown when both label and handler are set. */
  openLabel?: string;
  onOpen?: (session: SessionsPanelSession) => void;
  /** When provided, enables multi-select and bulk delete. */
  onDeleteMany?: (sessions: SessionsPanelSession[]) => void | Promise<void>;
  /** Hide the whole panel when there are no sessions (default true). */
  hideWhenEmpty?: boolean;
}

/**
 * Reusable bot/CRM session list: search, status filter, optional multi-select
 * bulk delete with confirmation, and per-row toggle/delete actions.
 */
export default function SessionsPanel({
  title,
  sessions,
  busy = false,
  onToggleStatus,
  toggleLabel,
  deleteLabel,
  onDelete,
  openLabel,
  onOpen,
  onDeleteMany,
  hideWhenEmpty = true,
}: SessionsPanelProps) {
  const { t } = useI18n();
  const [query, setQuery] = useState('');
  const [statusFilter, setStatusFilter] = useState('all');
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [confirmBulk, setConfirmBulk] = useState(false);

  const statuses = useMemo(() => {
    const set = new Set<string>();
    for (const s of sessions) {
      if (s.status) set.add(s.status);
    }
    return [...set].sort();
  }, [sessions]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return sessions.filter((s) => {
      if (statusFilter !== 'all' && s.status !== statusFilter) return false;
      if (!q) return true;
      return (
        s.title.toLowerCase().includes(q) ||
        s.subtitle.toLowerCase().includes(q) ||
        s.id.toLowerCase().includes(q)
      );
    });
  }, [sessions, query, statusFilter]);

  const selectedSessions = useMemo(
    () => sessions.filter((s) => selected.has(s.id)),
    [sessions, selected]
  );

  if (hideWhenEmpty && sessions.length === 0) return null;

  const toggleOne = (id: string, checked: boolean) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (checked) next.add(id);
      else next.delete(id);
      return next;
    });
  };

  const allVisibleSelected =
    filtered.length > 0 && filtered.every((s) => selected.has(s.id));

  return (
    <div>
      <h3 className="mb-2 text-sm font-medium text-foreground">{title}</h3>

      <div className="mb-2 flex flex-wrap items-center gap-2">
        <input
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={t('sessions.searchPlaceholder')}
          className="h-8 min-w-40 flex-1 rounded-md border border-input bg-background px-2 text-xs"
          aria-label={t('sessions.searchPlaceholder')}
        />
        {statuses.length > 1 && (
          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
            className="h-8 rounded-md border border-input bg-background px-2 text-xs"
            aria-label={t('sessions.filterAll')}
          >
            <option value="all">{t('sessions.filterAll')}</option>
            {statuses.map((status) => (
              <option key={status} value={status}>
                {status}
              </option>
            ))}
          </select>
        )}
        {onDeleteMany && filtered.length > 0 && (
          <label className="flex items-center gap-1.5 text-xs text-muted-foreground">
            <input
              type="checkbox"
              checked={allVisibleSelected}
              onChange={(e) => {
                setSelected((prev) => {
                  const next = new Set(prev);
                  for (const s of filtered) {
                    if (e.target.checked) next.add(s.id);
                    else next.delete(s.id);
                  }
                  return next;
                });
              }}
              aria-label={t('sessions.selectAll')}
            />
            {t('sessions.selectAll')}
          </label>
        )}
      </div>

      {onDeleteMany && selectedSessions.length > 0 && (
        <div className="mb-2 flex flex-wrap items-center gap-2 rounded-md border border-sidebar-border bg-sidebar px-3 py-2 text-xs">
          <span className="font-medium">
            {t('sessions.selectedCount', { count: selectedSessions.length })}
          </span>
          <Button
            type="button"
            size="sm"
            variant="destructive"
            disabled={busy}
            onClick={() => setConfirmBulk(true)}
          >
            {t('sessions.deleteSelected')}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() => setSelected(new Set())}
          >
            {t('sessions.clearSelection')}
          </Button>
        </div>
      )}

      {filtered.length === 0 ? (
        <p className="rounded-md border border-border px-3 py-4 text-center text-xs text-muted-foreground">
          {t('sessions.empty')}
        </p>
      ) : (
        <ul className="divide-y divide-border rounded-md border border-border">
          {filtered.map((session) => (
            <li
              key={session.id}
              className="flex items-center justify-between gap-2 px-3 py-2 text-sm"
            >
              <span className="flex min-w-0 items-center gap-2">
                {onDeleteMany && (
                  <input
                    type="checkbox"
                    checked={selected.has(session.id)}
                    onChange={(e) => toggleOne(session.id, e.target.checked)}
                    aria-label={t('sessions.select', { name: session.title })}
                  />
                )}
                <span className="min-w-0">
                  <span className="block truncate font-medium">{session.title}</span>
                  <span className="block truncate text-xs text-muted-foreground">
                    {session.subtitle}
                  </span>
                </span>
              </span>
              <span className="flex shrink-0 gap-1">
                {onOpen && openLabel && (
                  <Button
                    type="button"
                    variant="ghost"
                    disabled={busy}
                    onClick={() => onOpen(session)}
                  >
                    {openLabel}
                  </Button>
                )}
                {onToggleStatus && toggleLabel && (
                  <Button
                    type="button"
                    variant="ghost"
                    disabled={busy}
                    onClick={() => onToggleStatus(session)}
                  >
                    {toggleLabel(session)}
                  </Button>
                )}
                <Button
                  type="button"
                  variant="ghost"
                  disabled={busy}
                  onClick={() => onDelete(session)}
                >
                  {deleteLabel}
                </Button>
              </span>
            </li>
          ))}
        </ul>
      )}

      <ConfirmDialog
        open={confirmBulk}
        destructive
        title={t('sessions.bulkTitle')}
        description={t('sessions.bulkDescription', { count: selectedSessions.length })}
        confirmLabel={t('sessions.bulkConfirm')}
        cancelLabel={t('common.cancel')}
        onCancel={() => setConfirmBulk(false)}
        onConfirm={() => {
          setConfirmBulk(false);
          const targets = selectedSessions;
          setSelected(new Set());
          void onDeleteMany?.(targets);
        }}
      />
    </div>
  );
}
