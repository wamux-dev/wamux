import { useCallback, useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { Button, ConfirmDialog, Switch } from "@/components/ui";
import * as chatwootApi from "@/services/api/chatwoot";
import { useI18n } from "@/i18n/I18nContext";
import useAuth from "@/hooks/useAuth";
import { useMountLoad } from "@/hooks/useMountLoad";
import SessionsPanel from "./SessionsPanel";
import { sectionClass } from "./shared";
import '@/i18n/namespaces/instanceSettings';

interface ChatwootFormValues {
  enabled: boolean;
  baseUrl: string;
  accountId: number;
  inboxId: number;
  markAsReadOnPhoneReply: boolean;
  token: string;
  webhookSecret: string;
  signMessages: boolean;
  signDelimiter: string;
  conversationPending: boolean;
  reopenConversation: boolean;
  ignoreJids: string;
}

const EMPTY_FORM: ChatwootFormValues = {
  enabled: true,
  baseUrl: "",
  accountId: 0,
  inboxId: 0,
  markAsReadOnPhoneReply: true,
  token: "",
  webhookSecret: "",
  signMessages: false,
  signDelimiter: "\n",
  conversationPending: false,
  reopenConversation: false,
  ignoreJids: "",
};

function toForm(config: chatwootApi.ChatwootConfigResponse): ChatwootFormValues {
  return {
    enabled: config.enabled,
    baseUrl: config.baseUrl,
    accountId: config.accountId,
    inboxId: config.inboxId,
    markAsReadOnPhoneReply: config.markAsReadOnPhoneReply ?? true,
    // Secrets are write-only: fields start empty ("keep stored" on save).
    token: "",
    webhookSecret: "",
    signMessages: config.signMessages ?? false,
    signDelimiter: config.signDelimiter || "\n",
    conversationPending: config.conversationPending ?? false,
    reopenConversation: config.reopenConversation ?? false,
    ignoreJids: config.ignoreJids ?? "",
  };
}

export default function ChatwootSection({
  token,
  instanceId,
}: {
  token: string;
  instanceId: string;
}) {
  const { t } = useI18n();
  const { apiUrl } = useAuth();
  const { register, getValues, reset } = useForm<ChatwootFormValues>({
    defaultValues: EMPTY_FORM,
  });
  const [configId, setConfigId] = useState<string | null>(null);
  const [tokenConfigured, setTokenConfigured] = useState(false);
  const [webhookSecretConfigured, setWebhookSecretConfigured] = useState(false);
  const [sessions, setSessions] = useState<chatwootApi.ChatwootSession[]>([]);
  const [busy, setBusy] = useState<null | "save" | "delete" | "session">(null);
  const [confirmDelete, setConfirmDelete] = useState(false);

  const applyConfig = useCallback(
    (config: chatwootApi.ChatwootConfigResponse) => {
      setConfigId(config.id);
      setTokenConfigured(Boolean(config.tokenConfigured));
      setWebhookSecretConfigured(Boolean(config.webhookSecretConfigured));
      reset(toForm(config));
    },
    [reset]
  );

  const clearConfig = () => {
    setConfigId(null);
    setTokenConfigured(false);
    setWebhookSecretConfigured(false);
    setSessions([]);
    reset(EMPTY_FORM);
  };

  // Stable load identity: useMountLoad keys on it, and an inline closure
  // would re-run the fetch after every state change this load itself makes.
  const load = useCallback(async () => {
    const config = await chatwootApi.getChatwootConfig(token).catch(() => null);
    if (config) {
      applyConfig(config);
      const loaded = await chatwootApi.listChatwootSessions(token).catch(() => []);
      setSessions(loaded);
    }
  }, [token, applyConfig]);
  useMountLoad(load);

  const handleSave = async () => {
    const form = getValues();
    const accountId = Number(form.accountId) || 0;
    const inboxId = Number(form.inboxId) || 0;
    if (!form.baseUrl.trim() || accountId === 0 || inboxId === 0) {
      toast.error(t("instanceSettings.chatwoot.validationRequired"));
      return;
    }
    if (!configId && !tokenConfigured && !form.token) {
      toast.error(t("instanceSettings.chatwoot.validationRequired"));
      return;
    }
    const payload: chatwootApi.ChatwootConfigRequest = {
      enabled: form.enabled,
      baseUrl: form.baseUrl.trim(),
      accountId,
      inboxId,
      markAsReadOnPhoneReply: form.markAsReadOnPhoneReply,
      // Empty means "keep the stored secret" on the backend.
      token: form.token || undefined,
      webhookSecret: form.webhookSecret || undefined,
      signMessages: Boolean(form.signMessages),
      signDelimiter: form.signDelimiter || "\n",
      conversationPending: Boolean(form.conversationPending),
      reopenConversation: Boolean(form.reopenConversation),
      ignoreJids: form.ignoreJids.trim(),
    };
    setBusy("save");
    try {
      const saved = configId
        ? await chatwootApi.updateChatwootConfig(token, configId, payload)
        : await chatwootApi.createChatwootConfig(token, payload);
      applyConfig(saved);
      toast.success(t("instanceSettings.toast.chatwootSaved"));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t("instanceSettings.toast.chatwootSaveError"));
    } finally {
      setBusy(null);
    }
  };

  const handleDelete = async () => {
    if (!configId) return;
    setBusy("delete");
    try {
      await chatwootApi.deleteChatwootConfig(token, configId);
      clearConfig();
      toast.success(t("instanceSettings.toast.chatwootRemoved"));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t("instanceSettings.toast.chatwootRemoveError"));
    } finally {
      setBusy(null);
    }
  };

  const handleDeleteSession = async (id: string) => {
    setBusy("session");
    try {
      await chatwootApi.deleteChatwootSession(token, id);
      setSessions((prev) => prev.filter((s) => s.id !== id));
      toast.success(t("instanceSettings.toast.chatwootSessionRemoved"));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t("instanceSettings.toast.chatwootSessionRemoveError"));
    } finally {
      setBusy(null);
    }
  };

  const handleDeleteManySessions = async (rows: { id: string }[]) => {
    setBusy("session");
    try {
      const results = await Promise.allSettled(
        rows.map((row) => chatwootApi.deleteChatwootSession(token, row.id))
      );
      const okIds = new Set(
        rows.filter((_, i) => results[i].status === "fulfilled").map((row) => row.id)
      );
      setSessions((prev) => prev.filter((s) => !okIds.has(s.id)));
      if (results.length - okIds.size > 0) {
        toast.error(t("instanceSettings.toast.chatwootSessionRemoveError"));
      } else {
        toast.success(t("instanceSettings.toast.chatwootSessionRemoved"));
      }
    } finally {
      setBusy(null);
    }
  };

  const publicBase = (apiUrl || window.location.origin).replace(/\/+$/, "");
  const webhookUrl = `${publicBase}/chatwoot/webhook/${instanceId}`;

  const handleCopyWebhookUrl = async () => {
    try {
      await navigator.clipboard.writeText(webhookUrl);
      toast.success(t("instanceSettings.chatwoot.copied"));
    } catch {
      toast.error(t("instanceSettings.chatwoot.copyFailed"));
    }
  };

  const inputClass =
    "mt-1 w-full rounded-md border border-input bg-background px-3 py-2 text-sm";

  return (
    <>
      <section id="chatwoot" className={sectionClass(false)}>
        <h2 className="mb-1 text-lg font-semibold text-foreground">
          {t("instanceSettings.nav.chatwoot")}
        </h2>
        <p className="mb-4 text-sm text-muted-foreground">
          {t("instanceSettings.chatwoot.description")}
        </p>
        <div className="space-y-4">
          <label className="flex cursor-pointer items-center justify-between gap-4 rounded-lg border border-input/60 bg-background/40 p-3 text-sm font-medium text-foreground">
            {t("instanceSettings.chatwoot.enabled")}
            <Switch {...register("enabled")} />
          </label>
          <label className="flex items-center gap-2 text-sm text-foreground">
            <input
              id="markAsReadOnPhoneReply"
              type="checkbox"
              {...register("markAsReadOnPhoneReply")}
            />
            {t("instanceSettings.chatwoot.markAsReadOnPhoneReply")}
          </label>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <label className="text-sm sm:col-span-2">
              <span className="font-medium">{t("instanceSettings.chatwoot.baseUrl")}</span>
              <input
                className={inputClass}
                {...register("baseUrl")}
                placeholder="https://app.chatwoot.com"
              />
            </label>
            <label className="text-sm">
              <span className="font-medium">{t("instanceSettings.chatwoot.accountId")}</span>
              <input
                type="number"
                min={1}
                className={inputClass}
                {...register("accountId", { valueAsNumber: true })}
              />
            </label>
            <label className="text-sm">
              <span className="font-medium">{t("instanceSettings.chatwoot.inboxId")}</span>
              <input
                type="number"
                min={1}
                className={inputClass}
                {...register("inboxId", { valueAsNumber: true })}
              />
              <span className="mt-1 block text-xs text-muted-foreground">
                {t("instanceSettings.chatwoot.inboxHint")}
              </span>
            </label>
            <label className="text-sm">
              <span className="font-medium">{t("instanceSettings.chatwoot.token")}</span>
              <input
                type="password"
                autoComplete="off"
                className={inputClass}
                {...register("token")}
                placeholder={tokenConfigured ? t("instanceSettings.chatwoot.tokenStored") : ""}
              />
            </label>
            <label className="text-sm">
              <span className="font-medium">{t("instanceSettings.chatwoot.webhookSecret")}</span>
              <input
                type="password"
                autoComplete="off"
                className={inputClass}
                {...register("webhookSecret")}
                placeholder={
                  webhookSecretConfigured ? t("instanceSettings.chatwoot.webhookSecretStored") : ""
                }
              />
            </label>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label className="flex cursor-pointer items-center justify-between gap-3 rounded-lg border border-input/60 bg-background/40 p-3 text-sm font-medium text-foreground">
              {t("instanceSettings.chatwoot.signMessages")}
              <Switch {...register("signMessages")} />
            </label>
            <label className="text-sm">
              <span className="font-medium">{t("instanceSettings.chatwoot.signDelimiter")}</span>
              <input
                className={inputClass}
                {...register("signDelimiter")}
                placeholder="\n"
              />
              <span className="mt-1 block text-xs text-muted-foreground">
                {t("instanceSettings.chatwoot.signDelimiterHint")}
              </span>
            </label>
            <label className="flex cursor-pointer items-center justify-between gap-3 rounded-lg border border-input/60 bg-background/40 p-3 text-sm font-medium text-foreground">
              {t("instanceSettings.chatwoot.conversationPending")}
              <Switch {...register("conversationPending")} />
            </label>
            <label className="flex cursor-pointer items-center justify-between gap-3 rounded-lg border border-input/60 bg-background/40 p-3 text-sm font-medium text-foreground">
              {t("instanceSettings.chatwoot.reopenConversation")}
              <Switch {...register("reopenConversation")} />
            </label>
            <label className="text-sm sm:col-span-2">
              <span className="font-medium">{t("instanceSettings.chatwoot.ignoreJids")}</span>
              <input
                className={inputClass}
                {...register("ignoreJids")}
                placeholder="5511999999999, 123456789@lid"
              />
              <span className="mt-1 block text-xs text-muted-foreground">
                {t("instanceSettings.chatwoot.ignoreJidsHint")}
              </span>
            </label>
          </div>

          <div>
            <span className="text-sm font-medium">{t("instanceSettings.chatwoot.webhookUrl")}</span>
            <div className="mt-1 flex gap-2">
              <input
                type="text"
                readOnly
                value={webhookUrl}
                className={`${inputClass} mt-0 font-mono text-xs`}
              />
              <Button type="button" variant="outline" onClick={handleCopyWebhookUrl}>
                {t("instanceSettings.chatwoot.copy")}
              </Button>
            </div>
            <p className="mt-1 text-xs text-muted-foreground">
              {t("instanceSettings.chatwoot.webhookUrlHint")}
            </p>
          </div>

          <div className="flex flex-wrap gap-2">
            <Button type="button" onClick={handleSave} disabled={busy !== null}>
              {busy === "save" ? t("instanceSettings.action.saving") : t("instanceSettings.chatwoot.save")}
            </Button>
            {configId && (
              <Button
                type="button"
                variant="ghost"
                onClick={() => setConfirmDelete(true)}
                disabled={busy !== null}
              >
                {t("instanceSettings.chatwoot.remove")}
              </Button>
            )}
          </div>

          {configId && (
            <SessionsPanel
              title={t("instanceSettings.chatwoot.sessions")}
              busy={busy !== null}
              sessions={sessions.map((session) => ({
                id: session.id,
                title: session.pushName || session.remoteJid,
                subtitle: `${session.remoteJid} · #${session.conversationId}`,
              }))}
              deleteLabel={t("instanceSettings.chatwoot.removeSession")}
              onDelete={(row) => void handleDeleteSession(row.id)}
              openLabel={t("instanceSettings.chatwoot.openConversation")}
              onOpen={(row) => {
                const session = sessions.find((s) => s.id === row.id);
                if (!session) return;
                const values = getValues();
                const base = (values.baseUrl || "").trim().replace(/\/+$/, "");
                const accountId = Number(values.accountId) || 0;
                if (!base || accountId <= 0) return;
                const url = `${base}/app/accounts/${accountId}/conversations/${session.conversationId}`;
                window.open(url, "_blank", "noopener,noreferrer");
              }}
              onDeleteMany={handleDeleteManySessions}
            />
          )}
        </div>
      </section>

      <ConfirmDialog
        open={confirmDelete}
        destructive
        title={t("instanceSettings.confirm.removeChatwootTitle")}
        description={t("instanceSettings.confirm.removeChatwoot")}
        confirmLabel={t("instanceSettings.chatwoot.remove")}
        cancelLabel={t("common.cancel")}
        onCancel={() => setConfirmDelete(false)}
        onConfirm={() => {
          setConfirmDelete(false);
          void handleDelete();
        }}
      />
    </>
  );
}
