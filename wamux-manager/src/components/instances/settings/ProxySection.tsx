import { useEffect, useState } from "react";
import { toast } from "sonner";
import { Network, RefreshCw, Save, Trash2 } from "lucide-react";
import { Button, ConfirmDialog } from "@/components/ui";
import * as instancesApi from "@/services/api/instances";
import { useI18n } from "@/i18n/I18nContext";
import { useMountLoad } from "@/hooks/useMountLoad";
import { proxyFormDirty } from "@/utils/settingsDirty";
import type { ProxyConfig, ProxyTestResult } from "@/types/instance";
import { sectionClass, UnsavedMark } from "./shared";
import '@/i18n/namespaces/instanceSettings';

const emptyProxy: ProxyConfig = { protocol: "http", host: "", port: "", username: "", password: "" };

export default function ProxySection({
  instanceId,
  onDirtyChange,
}: {
  instanceId: string | undefined;
  onDirtyChange: (dirty: boolean) => void;
}) {
  const { t } = useI18n();
  const [proxy, setProxy] = useState<ProxyConfig | null>(null);
  const [proxyForm, setProxyForm] = useState<ProxyConfig>(emptyProxy);
  const [proxyTest, setProxyTest] = useState<ProxyTestResult | null>(null);
  const [proxyBusy, setProxyBusy] = useState<null | "save" | "test" | "reconnect" | "delete">(null);
  const [confirmDelete, setConfirmDelete] = useState(false);

  useMountLoad(async () => {
    if (!instanceId) return;
    const proxyData = await instancesApi.getProxy(instanceId).catch(() => null);
    setProxy(proxyData);
    if (proxyData) {
      setProxyForm({
        protocol: proxyData.protocol || "http",
        host: proxyData.host || "",
        port: proxyData.port || "",
        username: proxyData.username || "",
        password: proxyData.password || "",
      });
    }
  });

  const proxyDirty = proxyFormDirty(proxyForm, proxy);
  const unsavedLabel = t("instanceSettings.unsaved");
  useEffect(() => {
    onDirtyChange(proxyDirty);
  }, [proxyDirty, onDirtyChange]);

  const proxyErrorMessage = (e: unknown, fallback: string) =>
    e instanceof Error ? e.message : fallback;

  const handleSaveProxy = async () => {
    if (!instanceId) return;
    if (!proxyForm.host.trim() || !proxyForm.port.trim()) {
      toast.error(t('instanceSettings.toast.proxyHostPortRequired'));
      return;
    }
    setProxyBusy("save");
    try {
      await instancesApi.setProxy(instanceId, proxyForm);
      const saved = await instancesApi.getProxy(instanceId);
      setProxy(saved);
      setProxyForm({
        protocol: saved?.protocol || "http",
        host: saved?.host || "",
        port: saved?.port || "",
        username: saved?.username || "",
        password: "",
      });
      toast.success(t('instanceSettings.toast.proxySaved'));
    } catch (e) {
      toast.error(proxyErrorMessage(e, t('instanceSettings.toast.proxySaveError')));
    } finally {
      setProxyBusy(null);
    }
  };

  const handleTestProxy = async () => {
    if (!instanceId) return;
    setProxyBusy("test");
    try {
      // With a host filled in, test what is in the form; otherwise test what is
      // already saved for the instance.
      const result = await instancesApi.testProxy(
        instanceId,
        proxyForm.host.trim() ? proxyForm : undefined
      );
      setProxyTest(result);
      if (result.ok) toast.success(t('instanceSettings.toast.proxyOk'));
      else toast.error(result.error || t('instanceSettings.toast.proxyNoResponse'));
    } catch (e) {
      toast.error(proxyErrorMessage(e, t('instanceSettings.toast.proxyTestError')));
    } finally {
      setProxyBusy(null);
    }
  };

  const handleReconnectProxy = async () => {
    if (!instanceId) return;
    setProxyBusy("reconnect");
    try {
      await instancesApi.reconnectProxy(instanceId);
      toast.success(t('instanceSettings.toast.proxyReconnecting'));
    } catch (e) {
      toast.error(proxyErrorMessage(e, t('instanceSettings.toast.proxyReconnectError')));
    } finally {
      setProxyBusy(null);
    }
  };

  const handleDeleteProxy = async () => {
    if (!instanceId) return;
    setProxyBusy("delete");
    try {
      await instancesApi.deleteProxy(instanceId);
      setProxy(null);
      setProxyForm(emptyProxy);
      setProxyTest(null);
      toast.success(t('instanceSettings.toast.proxyRemoved'));
    } catch (e) {
      toast.error(proxyErrorMessage(e, t('instanceSettings.toast.proxyRemoveError')));
    } finally {
      setProxyBusy(null);
    }
  };


  return (
    <>
          <section id="proxy" className={sectionClass(proxyDirty)}>
            <div className="mb-4 flex items-center justify-between gap-3">
              <h2 className="flex items-center gap-2 text-lg font-semibold text-foreground">
                <Network className="h-5 w-5" />
                {t('instanceSettings.proxy.title')}
                {proxyDirty && <UnsavedMark label={unsavedLabel} />}
              </h2>
              <span
                className={`rounded-full border px-2 py-0.5 text-xs ${
                  proxy
                    ? "border-green-500/40 bg-green-500/10 text-green-500"
                    : "border-sidebar-border text-muted-foreground"
                }`}
              >
                {proxy ? t('instanceSettings.proxy.configured') : t('instanceSettings.proxy.notConfigured')}
              </span>
            </div>

            <div className="space-y-4">
              <p className="text-xs text-muted-foreground">
                {t('instanceSettings.proxy.description')}
              </p>

              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <div>
                  <label className="mb-1 block text-sm font-medium text-foreground">
                    {t('instanceSettings.proxy.protocol')}
                  </label>
                  <select
                    value={proxyForm.protocol || "http"}
                    onChange={(e) =>
                      setProxyForm({ ...proxyForm, protocol: e.target.value })
                    }
                    className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                  >
                    <option value="http">http</option>
                    <option value="https">https</option>
                    <option value="socks5">socks5</option>
                  </select>
                </div>
                <div>
                  <label className="mb-1 block text-sm font-medium text-foreground">
                    {t('instanceSettings.proxy.host')}
                  </label>
                  <input
                    type="text"
                    placeholder={t('instanceSettings.proxy.hostPlaceholder')}
                    value={proxyForm.host}
                    onChange={(e) =>
                      setProxyForm({ ...proxyForm, host: e.target.value })
                    }
                    className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground placeholder:text-muted-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-sm font-medium text-foreground">
                    {t('instanceSettings.proxy.port')}
                  </label>
                  <input
                    type="text"
                    placeholder={t('instanceSettings.proxy.portPlaceholder')}
                    value={proxyForm.port}
                    onChange={(e) =>
                      setProxyForm({ ...proxyForm, port: e.target.value })
                    }
                    className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground placeholder:text-muted-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-sm font-medium text-foreground">
                    {t('instanceSettings.proxy.username')} <span className="text-muted-foreground">{t('instanceSettings.proxy.optional')}</span>
                  </label>
                  <input
                    type="text"
                    value={proxyForm.username}
                    onChange={(e) =>
                      setProxyForm({ ...proxyForm, username: e.target.value })
                    }
                    className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                  />
                </div>
                <div className="sm:col-span-2">
                  <label className="mb-1 block text-sm font-medium text-foreground">
                    {t('instanceSettings.proxy.password')} <span className="text-muted-foreground">{t('instanceSettings.proxy.optional')}</span>
                  </label>
                  <input
                    type="password"
                    placeholder={proxy?.hasPassword ? t('instanceSettings.proxy.passwordUnchanged') : t('instanceSettings.proxy.passwordOptionalPlaceholder')}
                    value={proxyForm.password}
                    onChange={(e) =>
                      setProxyForm({ ...proxyForm, password: e.target.value })
                    }
                    className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground placeholder:text-muted-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                  />
                  <p className="mt-1 text-xs text-muted-foreground">
                    {t('instanceSettings.proxy.passwordHelp')}
                  </p>
                </div>
              </div>

              {proxyTest && (
                <div
                  className={`rounded-md border p-3 text-xs ${
                    proxyTest.ok
                      ? "border-green-500/40 bg-green-500/10 text-green-400"
                      : "border-destructive/40 bg-destructive/10 text-destructive"
                  }`}
                >
                  {proxyTest.ok ? (
                    <div className="space-y-1">
                      <p className="font-medium">
                        {proxyTest.protocol
                          ? t('instanceSettings.proxy.testOkProtocol', { protocol: proxyTest.protocol })
                          : t('instanceSettings.proxy.testOk')}
                      </p>
                      <p>
                        {t('instanceSettings.proxy.exitIp')}{" "}
                        <span className="font-mono">{proxyTest.ip}</span>{" "}
                        {proxyTest.anonymous ? t('instanceSettings.proxy.anonymous') : t('instanceSettings.proxy.notAnonymous')}
                      </p>
                      <p>
                        {t('instanceSettings.proxy.whatsappReachable')}{" "}
                        {proxyTest.whatsappReachable ? t('instanceSettings.yes') : t('instanceSettings.no')}
                      </p>
                      {proxyTest.latencyMs !== undefined && (
                        <p>{t('instanceSettings.proxy.latency', { ms: proxyTest.latencyMs })}</p>
                      )}
                    </div>
                  ) : (
                    <div className="space-y-1">
                      <p className="font-medium">{t('instanceSettings.proxy.testFailed')}</p>
                      {proxyTest.error && <p>{proxyTest.error}</p>}
                    </div>
                  )}
                </div>
              )}

              <div className="flex flex-wrap justify-end gap-2">
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setConfirmDelete(true)}
                  disabled={!proxy || proxyBusy !== null}
                  className="gap-2"
                >
                  <Trash2 className="h-4 w-4" />
                  {t('instanceSettings.proxy.remove')}
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  onClick={handleReconnectProxy}
                  disabled={!proxy || proxyBusy !== null}
                  className="gap-2"
                >
                  <RefreshCw className="h-4 w-4" />
                  {t('instanceSettings.proxy.reconnect')}
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  onClick={handleTestProxy}
                  disabled={proxyBusy !== null}
                  className="gap-2"
                >
                  <Network className="h-4 w-4" />
                  {proxyBusy === "test" ? t('instanceSettings.proxy.testing') : t('instanceSettings.proxy.test')}
                </Button>
                <Button
                  type="button"
                  onClick={handleSaveProxy}
                  disabled={proxyBusy !== null || !proxyDirty}
                  className="gap-2"
                >
                  <Save className="h-4 w-4" />
                  {proxyBusy === "save" ? t('instanceSettings.action.saving') : t('instanceSettings.proxy.save')}
                </Button>
              </div>
            </div>
          </section>

      <ConfirmDialog
        open={confirmDelete}
        destructive
        title={t('instanceSettings.confirm.removeProxyTitle')}
        description={t('instanceSettings.confirm.removeProxy')}
        confirmLabel={t('instanceSettings.proxy.remove')}
        cancelLabel={t('common.cancel')}
        onCancel={() => setConfirmDelete(false)}
        onConfirm={() => {
          setConfirmDelete(false);
          void handleDeleteProxy();
        }}
      />
    </>
  );
}
