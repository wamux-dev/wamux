import { useCallback, useState } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui";
import * as instancesApi from "@/services/api/instances";
import { useI18n } from "@/i18n/I18nContext";
import { useMountLoad } from "@/hooks/useMountLoad";
import type { HmacStatus, InstanceHealth } from "@/types/instance";
import { sectionClass } from "./shared";
import '@/i18n/namespaces/instanceSettings';

export default function SecuritySection({
  token,
  health,
}: {
  token: string;
  health: InstanceHealth | null;
}) {
  const { t } = useI18n();
  const [hmac, setHmac] = useState<HmacStatus | null>(null);
  const [hmacKey, setHmacKey] = useState("");
  const [hmacGenerated, setHmacGenerated] = useState<string | null>(null);
  const [hmacBusy, setHmacBusy] = useState<null | "save" | "generate" | "delete">(null);

  // Stable load identity (see ChatwootSection).
  const loadHmac = useCallback(async () => {
    const status = await instancesApi.getHmacStatus(token).catch(() => null);
    if (status) setHmac(status);
  }, [token]);
  useMountLoad(loadHmac);

  const handleSaveHmac = async () => {
    setHmacBusy("save");
    try {
      const status = await instancesApi.setHmacKey(token, hmacKey.trim());
      setHmac(status);
      setHmacKey("");
      setHmacGenerated(null);
      toast.success(t('instanceSettings.toast.hmacSaved'));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('instanceSettings.toast.hmacSaveError'));
    } finally {
      setHmacBusy(null);
    }
  };

  const handleGenerateHmac = async () => {
    setHmacBusy("generate");
    try {
      const result = await instancesApi.setHmacKey(token, undefined, true);
      setHmac(result);
      setHmacGenerated(result.generatedKey || null);
      toast.success(t('instanceSettings.toast.hmacGenerated'));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('instanceSettings.toast.hmacSaveError'));
    } finally {
      setHmacBusy(null);
    }
  };

  const handleDeleteHmac = async () => {
    setHmacBusy("delete");
    try {
      await instancesApi.deleteHmacKey(token);
      setHmac((s) => (s ? { ...s, configured: false } : s));
      setHmacGenerated(null);
      toast.success(t('instanceSettings.toast.hmacRemoved'));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('instanceSettings.toast.hmacRemoveError'));
    } finally {
      setHmacBusy(null);
    }
  };


  return (
          <section id="security" className={sectionClass(false)}>
            <h2 className="mb-1 text-lg font-semibold text-foreground">
              {t('instanceSettings.nav.security')}
            </h2>
            <p className="mb-4 text-sm text-muted-foreground">{t('instanceSettings.hmac.description')}</p>
            <div className="space-y-4">
              <p className="text-sm">
                {t('instanceSettings.hmac.status')}:{' '}
                <strong>
                  {hmac?.configured
                    ? t('instanceSettings.hmac.configured')
                    : t('instanceSettings.hmac.notConfigured')}
                </strong>
                {hmac?.globalFallback ? ` (${t('instanceSettings.hmac.globalFallback')})` : ''}
              </p>
              <div className="flex flex-col gap-2 sm:flex-row">
                <input
                  type="password"
                  className="min-w-0 flex-1 rounded-md border border-input bg-background px-3 py-2 text-sm"
                  value={hmacKey}
                  onChange={(e) => setHmacKey(e.target.value)}
                  placeholder={t('instanceSettings.hmac.keyPlaceholder')}
                />
                <Button
                  type="button"
                  onClick={handleSaveHmac}
                  disabled={hmacBusy !== null || hmacKey.trim().length < 32}
                >
                  {hmacBusy === "save" ? t('instanceSettings.action.saving') : t('instanceSettings.hmac.save')}
                </Button>
                <Button type="button" variant="outline" onClick={handleGenerateHmac} disabled={hmacBusy !== null}>
                  {hmacBusy === "generate" ? t('instanceSettings.action.saving') : t('instanceSettings.hmac.generate')}
                </Button>
                <Button type="button" variant="ghost" onClick={handleDeleteHmac} disabled={hmacBusy !== null}>
                  {t('instanceSettings.hmac.remove')}
                </Button>
              </div>
              {hmacGenerated && (
                <div className="rounded-md border border-amber-500/40 bg-amber-500/10 p-3 text-sm">
                  <p className="mb-1 font-medium">{t('instanceSettings.hmac.generatedOnce')}</p>
                  <code className="break-all">{hmacGenerated}</code>
                </div>
              )}
              {health && (
                <div className="rounded-md border border-sidebar-border p-3 text-sm">
                  <p className="font-medium">
                    {t('instanceSettings.health.title')}: {health.verdict}
                  </p>
                  {health.reasons?.length > 0 && (
                    <p className="text-muted-foreground">{health.reasons.join(', ')}</p>
                  )}
                  {health.lastEventAt && (
                    <p className="text-muted-foreground">
                      {t('instanceSettings.health.lastEvent')}: {health.lastEventAt}
                    </p>
                  )}
                  {health.lastDisconnectReason && (
                    <p className="text-muted-foreground">{health.lastDisconnectReason}</p>
                  )}
                </div>
              )}
            </div>
          </section>

  );
}
