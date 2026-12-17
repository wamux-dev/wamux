import { useCallback, useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { Button, ConfirmDialog, Switch } from "@/components/ui";
import * as typebotApi from "@/services/api/typebot";
import { useI18n } from "@/i18n/I18nContext";
import { useMountLoad } from "@/hooks/useMountLoad";
import SessionsPanel from "./SessionsPanel";
import { sectionClass } from "./shared";
import '@/i18n/namespaces/instanceSettings';
import '@/i18n/namespaces/bots';

interface TypebotFormValues {
  enabled: boolean;
  description: string;
  url: string;
  typebot: string;
  expire: number;
  keywordFinish: string;
  unknownMessage: string;
  delayMessage: number;
  listeningFromMe: boolean;
  stopBotFromMe: boolean;
}

const EMPTY_FORM: TypebotFormValues = {
  enabled: true,
  description: "",
  url: "",
  typebot: "",
  expire: 0,
  keywordFinish: "",
  unknownMessage: "",
  delayMessage: 0,
  listeningFromMe: false,
  stopBotFromMe: true,
};

function toForm(config: typebotApi.TypebotConfig): TypebotFormValues {
  return {
    enabled: config.enabled,
    description: config.description ?? "",
    url: config.url ?? "",
    typebot: config.typebot ?? "",
    expire: config.expire ?? 0,
    keywordFinish: config.keywordFinish ?? "",
    unknownMessage: config.unknownMessage ?? "",
    delayMessage: config.delayMessage ?? 0,
    listeningFromMe: config.listeningFromMe ?? false,
    stopBotFromMe: config.stopBotFromMe ?? true,
  };
}

// The schema allows several bots per instance (first enabled wins at
// runtime); this section edits the active one — the first enabled bot,
// else the first configured.
export default function TypebotSection({ token }: { token: string }) {
  const { t } = useI18n();
  const { register, getValues, reset } = useForm<TypebotFormValues>({
    defaultValues: EMPTY_FORM,
  });
  const [configId, setConfigId] = useState<string | null>(null);
  const [bots, setBots] = useState<typebotApi.TypebotConfig[]>([]);
  const [sessions, setSessions] = useState<typebotApi.TypebotSession[]>([]);
  const [busy, setBusy] = useState<null | "save" | "delete" | "session">(null);
  const [confirmDelete, setConfirmDelete] = useState(false);

  const applyConfig = useCallback(
    (config: typebotApi.TypebotConfig) => {
      setConfigId(config.id);
      reset(toForm(config));
    },
    [reset]
  );

  const clearConfig = useCallback(() => {
    setConfigId(null);
    setSessions([]);
    reset(EMPTY_FORM);
  }, [reset]);

  // Stable load identity (see ChatwootSection): an inline closure would
  // re-run the fetch after every state change this load itself makes.
  const load = useCallback(async () => {
    const listed = await typebotApi.listTypebotBots(token).catch(() => []);
    setBots(listed);
    const active = listed.find((b) => b.enabled) ?? listed[0];
    if (active) {
      applyConfig(active);
      const loaded = await typebotApi.listTypebotSessions(token).catch(() => []);
      setSessions(loaded);
    }
  }, [token, applyConfig]);
  useMountLoad(load);

  const refreshSessions = useCallback(async () => {
    const loaded = await typebotApi.listTypebotSessions(token).catch(() => []);
    setSessions(loaded);
  }, [token]);

  const handleSelectBot = async (bot: typebotApi.TypebotConfig) => {
    applyConfig(bot);
    await refreshSessions();
  };

  const handleNewBot = () => {
    setConfigId(null);
    setSessions([]);
    reset(EMPTY_FORM);
  };

  const handleDuplicateBot = async (bot: typebotApi.TypebotConfig) => {
    setBusy("save");
    try {
      const saved = await typebotApi.createTypebotBot(token, {
        enabled: false,
        description: bot.description
          ? `${bot.description} (${t("bots.copySuffix")})`
          : t("bots.copySuffix"),
        url: bot.url,
        typebot: bot.typebot,
        expire: bot.expire,
        keywordFinish: bot.keywordFinish,
        unknownMessage: bot.unknownMessage,
        delayMessage: bot.delayMessage,
        listeningFromMe: bot.listeningFromMe,
        stopBotFromMe: bot.stopBotFromMe,
      });
      setBots((prev) => [...prev, saved]);
      applyConfig(saved);
      toast.success(t("instanceSettings.toast.typebotSaved"));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t("instanceSettings.toast.typebotSaveError"));
    } finally {
      setBusy(null);
    }
  };

  const handleSave = async () => {
    const form = getValues();
    if (!form.url.trim() || !form.typebot.trim()) {
      toast.error(t("instanceSettings.typebot.validationRequired"));
      return;
    }
    const payload: typebotApi.TypebotConfigRequest = {
      enabled: form.enabled,
      description: form.description,
      url: form.url.trim(),
      typebot: form.typebot.trim(),
      expire: Number(form.expire) || 0,
      keywordFinish: form.keywordFinish,
      unknownMessage: form.unknownMessage,
      delayMessage: Number(form.delayMessage) || 0,
      listeningFromMe: form.listeningFromMe,
      stopBotFromMe: form.stopBotFromMe,
    };
    setBusy("save");
    try {
      const saved = configId
        ? await typebotApi.updateTypebotBot(token, configId, payload)
        : await typebotApi.createTypebotBot(token, payload);
      setBots((prev) =>
        configId ? prev.map((b) => (b.id === saved.id ? saved : b)) : [...prev, saved]
      );
      applyConfig(saved);
      toast.success(t("instanceSettings.toast.typebotSaved"));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t("instanceSettings.toast.typebotSaveError"));
    } finally {
      setBusy(null);
    }
  };

  const handleDelete = async () => {
    if (!configId) return;
    setBusy("delete");
    try {
      await typebotApi.deleteTypebotBot(token, configId);
      setBots((prev) => prev.filter((b) => b.id !== configId));
      clearConfig();
      toast.success(t("instanceSettings.toast.typebotRemoved"));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t("instanceSettings.toast.typebotRemoveError"));
    } finally {
      setBusy(null);
    }
  };

  const handleSessionStatus = async (session: typebotApi.TypebotSession) => {
    const next = session.status === "paused" ? "opened" : "paused";
    setBusy("session");
    try {
      await typebotApi.updateTypebotSessionStatus(token, session.id, next);
      setSessions((prev) =>
        prev.map((s) => (s.id === session.id ? { ...s, status: next } : s))
      );
      toast.success(
        t(
          next === "paused"
            ? "instanceSettings.toast.typebotSessionPaused"
            : "instanceSettings.toast.typebotSessionResumed"
        )
      );
    } catch (e) {
      toast.error(
        e instanceof Error ? e.message : t("instanceSettings.toast.typebotSessionStatusError")
      );
    } finally {
      setBusy(null);
    }
  };

  const handleDeleteSession = async (id: string) => {
    setBusy("session");
    try {
      await typebotApi.deleteTypebotSession(token, id);
      setSessions((prev) => prev.filter((s) => s.id !== id));
      toast.success(t("instanceSettings.toast.typebotSessionRemoved"));
    } catch (e) {
      toast.error(
        e instanceof Error ? e.message : t("instanceSettings.toast.typebotSessionRemoveError")
      );
    } finally {
      setBusy(null);
    }
  };

  const handleDeleteManySessions = async (rows: { id: string }[]) => {
    setBusy("session");
    try {
      const results = await Promise.allSettled(
        rows.map((row) => typebotApi.deleteTypebotSession(token, row.id))
      );
      const okIds = new Set(
        rows.filter((_, i) => results[i].status === "fulfilled").map((row) => row.id)
      );
      setSessions((prev) => prev.filter((s) => !okIds.has(s.id)));
      const failed = results.length - okIds.size;
      if (failed > 0) {
        toast.error(t("instanceSettings.toast.typebotSessionRemoveError"));
      } else {
        toast.success(t("instanceSettings.toast.typebotSessionRemoved"));
      }
    } finally {
      setBusy(null);
    }
  };

  const inputClass =
    "mt-1 w-full rounded-md border border-input bg-background px-3 py-2 text-sm";

  return (
    <>
      <section id="typebot" className={sectionClass(false)}>
        <h2 className="mb-1 text-lg font-semibold text-foreground">
          {t("instanceSettings.nav.typebot")}
        </h2>
        <p className="mb-4 text-sm text-muted-foreground">
          {t("instanceSettings.typebot.description")}
        </p>
        <div className="space-y-4">
          <div>
            <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
              <h3 className="text-sm font-medium text-foreground">{t("bots.title")}</h3>
              <Button type="button" variant="outline" size="sm" onClick={handleNewBot} disabled={busy !== null}>
                {t("bots.new")}
              </Button>
            </div>
            <p className="mb-2 text-xs text-muted-foreground">{t("bots.hint")}</p>
            {bots.length > 0 && (
              <ul className="divide-y divide-border rounded-md border border-border">
                {bots.map((bot) => (
                  <li
                    key={bot.id}
                    className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-sm"
                  >
                    <span className="min-w-0">
                      <span className="block truncate font-medium">
                        {bot.description || bot.typebot || bot.id}
                        {bot.enabled && (
                          <span className="ml-2 rounded-full bg-green-500/10 px-2 py-0.5 text-xs text-green-600 dark:text-green-400">
                            {t("bots.active")}
                          </span>
                        )}
                      </span>
                      <span className="block truncate text-xs text-muted-foreground">
                        {bot.url} · {bot.typebot}
                      </span>
                    </span>
                    <span className="flex shrink-0 gap-1">
                      <Button
                        type="button"
                        variant={configId === bot.id ? "default" : "ghost"}
                        size="sm"
                        disabled={busy !== null}
                        onClick={() => void handleSelectBot(bot)}
                      >
                        {t("bots.edit")}
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        disabled={busy !== null}
                        onClick={() => void handleDuplicateBot(bot)}
                      >
                        {t("bots.duplicate")}
                      </Button>
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </div>
          <label className="flex cursor-pointer items-center justify-between gap-4 rounded-lg border border-input/60 bg-background/40 p-3 text-sm font-medium text-foreground">
            {t("instanceSettings.typebot.enabled")}
            <Switch {...register("enabled")} />
          </label>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <label className="text-sm">
              <span className="font-medium">{t("instanceSettings.typebot.url")}</span>
              <input
                className={inputClass}
                {...register("url")}
                placeholder="https://viewer.typebot.io"
              />
            </label>
            <label className="text-sm">
              <span className="font-medium">{t("instanceSettings.typebot.typebot")}</span>
              <input className={inputClass} {...register("typebot")} placeholder="meu-fluxo" />
            </label>
            <label className="text-sm">
              <span className="font-medium">{t("instanceSettings.typebot.descriptionLabel")}</span>
              <input className={inputClass} {...register("description")} />
            </label>
            <label className="text-sm">
              <span className="font-medium">{t("instanceSettings.typebot.expire")}</span>
              <input
                type="number"
                min={0}
                className={inputClass}
                {...register("expire", { valueAsNumber: true })}
              />
              <span className="mt-1 block text-xs text-muted-foreground">
                {t("instanceSettings.typebot.expireHint")}
              </span>
            </label>
            <label className="text-sm">
              <span className="font-medium">{t("instanceSettings.typebot.keywordFinish")}</span>
              <input className={inputClass} {...register("keywordFinish")} placeholder="#sair" />
            </label>
            <label className="text-sm">
              <span className="font-medium">{t("instanceSettings.typebot.delayMessage")}</span>
              <input
                type="number"
                min={0}
                className={inputClass}
                {...register("delayMessage", { valueAsNumber: true })}
              />
            </label>
            <label className="text-sm sm:col-span-2">
              <span className="font-medium">{t("instanceSettings.typebot.unknownMessage")}</span>
              <input className={inputClass} {...register("unknownMessage")} />
            </label>
          </div>
          <div className="flex flex-col gap-2 text-sm text-foreground">
            <label className="flex cursor-pointer items-center justify-between gap-4 rounded-lg border border-input/60 bg-background/40 p-3">
              <span className="min-w-0">{t("instanceSettings.typebot.listeningFromMe")}</span>
              <Switch {...register("listeningFromMe")} />
            </label>
            <label className="flex cursor-pointer items-center justify-between gap-4 rounded-lg border border-input/60 bg-background/40 p-3">
              <span className="min-w-0">{t("instanceSettings.typebot.stopBotFromMe")}</span>
              <Switch {...register("stopBotFromMe")} />
            </label>
          </div>

          <div className="flex flex-wrap gap-2">
            <Button type="button" onClick={handleSave} disabled={busy !== null}>
              {busy === "save" ? t("instanceSettings.action.saving") : t("instanceSettings.typebot.save")}
            </Button>
            {configId && (
              <Button
                type="button"
                variant="ghost"
                onClick={() => setConfirmDelete(true)}
                disabled={busy !== null}
              >
                {t("instanceSettings.typebot.remove")}
              </Button>
            )}
          </div>

          {configId && (
            <SessionsPanel
              title={t("instanceSettings.typebot.sessions")}
              busy={busy !== null}
              sessions={sessions.map((session) => ({
                id: session.id,
                title: session.pushName || session.remoteJid,
                subtitle: `${session.remoteJid} · ${session.status}`,
                status: session.status,
              }))}
              onToggleStatus={(row) => {
                const session = sessions.find((s) => s.id === row.id);
                if (session) void handleSessionStatus(session);
              }}
              toggleLabel={(row) => {
                const session = sessions.find((s) => s.id === row.id);
                return session?.status === "paused"
                  ? t("instanceSettings.typebot.resumeSession")
                  : t("instanceSettings.typebot.pauseSession");
              }}
              deleteLabel={t("instanceSettings.typebot.removeSession")}
              onDelete={(row) => void handleDeleteSession(row.id)}
              onDeleteMany={handleDeleteManySessions}
            />
          )}
        </div>
      </section>

      <ConfirmDialog
        open={confirmDelete}
        destructive
        title={t("instanceSettings.confirm.removeTypebotTitle")}
        description={t("instanceSettings.confirm.removeTypebot")}
        confirmLabel={t("instanceSettings.typebot.remove")}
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
