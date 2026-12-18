import { useCallback, useEffect, useMemo, useState } from 'react';
import { AlertTriangle, Check, History, Loader2, Play, RefreshCw, RotateCcw, X } from 'lucide-react';
import { toast } from 'sonner';

import { Button, Input } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import * as messagesApi from '@/services/api/messages';
import '@/i18n/namespaces/instanceSettings';

const SYNC_ACTIVE = new Set(['queued', 'running', 'waiting']);

function statusTone(status: string): string {
  switch (status) {
    case 'completed':
    case 'recovered':
      return 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400';
    case 'failed':
    case 'timeout':
      return 'bg-destructive/10 text-destructive';
    case 'cancelled':
      return 'bg-muted text-muted-foreground';
    default:
      return 'bg-amber-500/10 text-amber-600 dark:text-amber-400';
  }
}

export default function MediaRecoveryPanel({
  token,
  instanceId,
}: {
  token: string;
  instanceId: string;
}) {
  const { t } = useI18n();
  const [loaded, setLoaded] = useState(false);
  const [loading, setLoading] = useState(false);
  const [starting, setStarting] = useState(false);
  const [audit, setAudit] = useState<messagesApi.MediaAuditState | null>(null);
  const [jobs, setJobs] = useState<messagesApi.MediaRecoveryJob[]>([]);
  const [syncJobs, setSyncJobs] = useState<messagesApi.HistorySyncJob[]>([]);
  const [chat, setChat] = useState('');
  const [queueing, setQueueing] = useState(false);
  const [workingJob, setWorkingJob] = useState('');

  const refresh = useCallback(
    async (silent = false) => {
      if (!token) return;
      if (!silent) setLoading(true);
      try {
        const [nextAudit, nextJobs, nextSync] = await Promise.all([
          messagesApi.getMediaAudit(token),
          messagesApi.listMediaRecoveryJobs(token),
          messagesApi.listHistorySyncJobs(token),
        ]);
        setAudit(nextAudit);
        setJobs(nextJobs);
        setSyncJobs(nextSync);
        setLoaded(true);
      } catch {
        if (!silent) toast.error(t('instanceSettings.mediaRecovery.loadError'));
      } finally {
        if (!silent) setLoading(false);
      }
    },
    [token, t]
  );

  const auditRunning = audit?.status === 'running';
  const pendingRecovery = jobs.some((job) => job.status === 'pending');
  const pendingSync = syncJobs.some((job) => SYNC_ACTIVE.has(job.status));
  useEffect(() => {
    if (!loaded || (!auditRunning && !pendingRecovery && !pendingSync)) return;
    const timer = window.setInterval(() => {
      void refresh(true);
    }, 2000);
    return () => window.clearInterval(timer);
  }, [loaded, auditRunning, pendingRecovery, pendingSync, refresh]);

  const startAudit = async () => {
    if (!token || starting) return;
    setStarting(true);
    try {
      const state = await messagesApi.startMediaAudit(token, { limit: 20, recover: true });
      setAudit(state);
      setLoaded(true);
      toast.success(t('instanceSettings.mediaRecovery.auditStarted'));
      void refresh(true);
    } catch {
      toast.error(t('instanceSettings.mediaRecovery.auditError'));
    } finally {
      setStarting(false);
    }
  };

  const cancelAudit = async () => {
    if (!token) return;
    try {
      setAudit(await messagesApi.cancelMediaAudit(token));
    } catch {
      toast.error(t('instanceSettings.mediaRecovery.auditError'));
    }
  };

  const queueHistory = async () => {
    if (!token || !chat.trim() || queueing) return;
    setQueueing(true);
    try {
      await messagesApi.createHistorySyncJob(token, { chat: chat.trim(), count: 50 });
      setChat('');
      toast.success(t('instanceSettings.mediaRecovery.historyQueued'));
      void refresh(true);
    } catch {
      toast.error(t('instanceSettings.mediaRecovery.historyError'));
    } finally {
      setQueueing(false);
    }
  };

  const cancelSyncJob = async (jobId: string) => {
    if (!token) return;
    setWorkingJob(jobId);
    try {
      await messagesApi.cancelHistorySyncJob(token, jobId);
      void refresh(true);
    } finally {
      setWorkingJob('');
    }
  };

  const resumeSyncJob = async (jobId: string) => {
    if (!token) return;
    setWorkingJob(jobId);
    try {
      await messagesApi.resumeHistorySyncJob(token, jobId);
      void refresh(true);
    } finally {
      setWorkingJob('');
    }
  };

  const auditStatusLabel = useMemo(() => {
    switch (audit?.status) {
      case 'running':
        return t('instanceSettings.mediaRecovery.running');
      case 'completed':
        return t('instanceSettings.mediaRecovery.completed');
      case 'cancelled':
        return t('instanceSettings.mediaRecovery.cancelled');
      case 'failed':
        return t('instanceSettings.mediaRecovery.failed');
      default:
        return t('instanceSettings.mediaRecovery.idle');
    }
  }, [audit?.status, t]);

  return (
    <section id="mediaRecovery" className="scroll-mt-4 rounded-lg border border-border bg-card p-6">
      <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="flex items-center gap-2 text-lg font-semibold text-foreground">
            <History className="h-5 w-5" />
            {t('instanceSettings.mediaRecovery.title')}
          </h2>
          <p className="mt-1 max-w-2xl text-xs text-muted-foreground">
            {t('instanceSettings.mediaRecovery.description')}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void refresh()}
            disabled={loading || !token}
            className="gap-1.5"
          >
            {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <RefreshCw className="h-4 w-4" />}
            {t('instanceSettings.mediaRecovery.refresh')}
          </Button>
          <Button
            type="button"
            size="sm"
            onClick={() => void startAudit()}
            disabled={starting || auditRunning || !token}
            className="gap-1.5"
          >
            {starting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Play className="h-4 w-4" />}
            {starting
              ? t('instanceSettings.mediaRecovery.scanning')
              : t('instanceSettings.mediaRecovery.scan')}
          </Button>
          {auditRunning && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => void cancelAudit()}
              className="gap-1.5"
            >
              <X className="h-4 w-4" />
              {t('instanceSettings.mediaRecovery.cancel')}
            </Button>
          )}
        </div>
      </div>

      {loaded && audit ? (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center gap-2 text-sm">
            <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${statusTone(audit.status)}`}>
              {auditStatusLabel}
            </span>
            {audit.current_chat && (
              <span className="text-xs text-muted-foreground">
                {t('instanceSettings.mediaRecovery.currentChat', { chat: audit.current_chat })}
              </span>
            )}
            {audit.error && <span className="text-xs text-destructive">{audit.error}</span>}
          </div>

          <div className="grid grid-cols-2 gap-2 sm:grid-cols-4 lg:grid-cols-7">
            {[
              ['total', audit.totals.total],
              ['recoverable', audit.totals.recoverable],
              ['needsSync', audit.totals.needs_history_sync],
              ['unavailable', audit.totals.unavailable],
              ['recovered', audit.recovered],
              ['pending', audit.pending],
              ['errors', audit.errors],
            ].map(([key, value]) => (
              <div key={String(key)} className="rounded-md border border-border/70 bg-background/50 p-2">
                <p className="text-[11px] text-muted-foreground">
                  {t(`instanceSettings.mediaRecovery.${key}`)}
                </p>
                <p className="text-lg font-semibold tabular-nums text-foreground">{value}</p>
              </div>
            ))}
          </div>

          <div>
            <h3 className="mb-2 text-sm font-medium text-foreground">
              {t('instanceSettings.mediaRecovery.perChat')}
            </h3>
            {audit.chats.length === 0 ? (
              <p className="text-xs text-muted-foreground">
                {t('instanceSettings.mediaRecovery.noChats')}
              </p>
            ) : (
              <div className="max-h-64 overflow-auto rounded-md border border-border/70">
                <table className="w-full text-left text-xs">
                  <thead className="sticky top-0 bg-muted/70 text-muted-foreground">
                    <tr>
                      <th className="px-2 py-1.5 font-medium">{t('instanceSettings.mediaRecovery.perChat')}</th>
                      <th className="px-2 py-1.5 text-right font-medium">{t('instanceSettings.mediaRecovery.total')}</th>
                      <th className="px-2 py-1.5 text-right font-medium">{t('instanceSettings.mediaRecovery.recoverable')}</th>
                      <th className="px-2 py-1.5 text-right font-medium">{t('instanceSettings.mediaRecovery.needsSync')}</th>
                      <th className="px-2 py-1.5 text-right font-medium">{t('instanceSettings.mediaRecovery.unavailable')}</th>
                      <th className="px-2 py-1.5 text-right font-medium">{t('instanceSettings.mediaRecovery.recovered')}</th>
                      <th className="px-2 py-1.5 text-right font-medium">{t('instanceSettings.mediaRecovery.pending')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {audit.chats.slice(0, 25).map((row) => (
                      <tr key={row.chat_jid} className="border-t border-border/50">
                        <td className="max-w-[240px] truncate px-2 py-1.5 font-mono" title={row.chat_jid}>
                          {row.chat_jid}
                        </td>
                        <td className="px-2 py-1.5 text-right tabular-nums">{row.total}</td>
                        <td className="px-2 py-1.5 text-right tabular-nums">{row.recoverable}</td>
                        <td className="px-2 py-1.5 text-right tabular-nums">{row.needs_history_sync}</td>
                        <td className="px-2 py-1.5 text-right tabular-nums">{row.unavailable}</td>
                        <td className="px-2 py-1.5 text-right tabular-nums">{row.recovered}</td>
                        <td className="px-2 py-1.5 text-right tabular-nums">{row.pending}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>

          {jobs.length > 0 && (
            <div>
              <h3 className="mb-2 text-sm font-medium text-foreground">
                {t('instanceSettings.mediaRecovery.recentJobs')}
              </h3>
              <div className="space-y-1.5">
                {jobs.slice(0, 5).map((job) => (
                  <div
                    key={job.job_id}
                    className="flex flex-wrap items-center gap-2 rounded-md border border-border/60 bg-background/40 px-2 py-1.5 text-xs"
                  >
                    <span className={`rounded-full px-1.5 py-0.5 font-medium ${statusTone(job.status)}`}>
                      {job.status}
                    </span>
                    <span className="truncate font-mono text-muted-foreground">{job.chat_jid}</span>
                    <span className="ml-auto tabular-nums">
                      {job.recovered}/{job.total} · {job.pending} pending · {job.unavailable} unavailable
                    </span>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      ) : (
        <p className="text-xs text-muted-foreground">
          {t('instanceSettings.mediaRecovery.idle')}
        </p>
      )}

      <div className="mt-6 border-t border-border/60 pt-4">
        <h3 className="text-sm font-medium text-foreground">
          {t('instanceSettings.mediaRecovery.historyJobs')}
        </h3>
        <p className="mt-1 text-xs text-muted-foreground">
          {t('instanceSettings.mediaRecovery.historyHelp')}
        </p>
        <div className="mt-3 flex flex-wrap gap-2">
          <Input
            value={chat}
            onChange={(event) => setChat(event.target.value)}
            placeholder={t('instanceSettings.mediaRecovery.chatPlaceholder')}
            aria-label={t('instanceSettings.mediaRecovery.chatPlaceholder')}
            className="min-w-[240px] flex-1"
          />
          <Button
            type="button"
            variant="outline"
            onClick={() => void queueHistory()}
            disabled={queueing || !chat.trim() || !token}
            className="gap-1.5"
          >
            {queueing ? <Loader2 className="h-4 w-4 animate-spin" /> : <History className="h-4 w-4" />}
            {queueing
              ? t('instanceSettings.mediaRecovery.queueing')
              : t('instanceSettings.mediaRecovery.queueHistory')}
          </Button>
        </div>
        {loaded && syncJobs.length === 0 ? (
          <p className="mt-3 text-xs text-muted-foreground">
            {t('instanceSettings.mediaRecovery.noHistoryJobs')}
          </p>
        ) : syncJobs.length > 0 ? (
          <div className="mt-3 space-y-1.5">
            {syncJobs.slice(0, 10).map((job) => (
              <div
                key={job.job_id}
                className="flex flex-wrap items-center gap-2 rounded-md border border-border/60 bg-background/40 px-2 py-1.5 text-xs"
              >
                {SYNC_ACTIVE.has(job.status) ? (
                  <Loader2 className="h-3.5 w-3.5 animate-spin text-muted-foreground" />
                ) : job.status === 'completed' ? (
                  <Check className="h-3.5 w-3.5 text-emerald-500" />
                ) : (
                  <AlertTriangle className="h-3.5 w-3.5 text-muted-foreground" />
                )}
                <span className={`rounded-full px-1.5 py-0.5 font-medium ${statusTone(job.status)}`}>
                  {job.status}
                </span>
                <span className="max-w-[220px] truncate font-mono text-muted-foreground" title={job.chat}>
                  {job.chat}
                </span>
                <span className="text-muted-foreground">
                  {job.messages
                    ? t('instanceSettings.mediaRecovery.jobMessages', { count: job.messages })
                    : ''}
                  {job.attempts > 0
                    ? ` · ${job.attempts} ${t('instanceSettings.mediaRecovery.jobAttempts')}`
                    : ''}
                </span>
                {job.error && <span className="text-destructive">{job.error}</span>}
                <div className="ml-auto flex gap-1">
                  {SYNC_ACTIVE.has(job.status) ? (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => void cancelSyncJob(job.job_id)}
                      disabled={workingJob === job.job_id}
                    >
                      {t('instanceSettings.mediaRecovery.cancelJob')}
                    </Button>
                  ) : (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => void resumeSyncJob(job.job_id)}
                      disabled={workingJob === job.job_id}
                      className="gap-1"
                    >
                      <RotateCcw className="h-3.5 w-3.5" />
                      {t('instanceSettings.mediaRecovery.resumeJob')}
                    </Button>
                  )}
                </div>
              </div>
            ))}
          </div>
        ) : null}
        <span className="sr-only" data-instance-id={instanceId} />
      </div>
    </section>
  );
}
