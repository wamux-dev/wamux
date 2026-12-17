import { useCallback, useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { Button, ConfirmDialog, Switch } from "@/components/ui";
import * as aiApi from "@/services/api/aiagent";
import { useI18n } from "@/i18n/I18nContext";
import { useMountLoad } from "@/hooks/useMountLoad";
import { cn } from "@/utils/cn";
import { sectionClass } from "./shared";
import '@/i18n/namespaces/instanceSettings';

interface AIFormValues {
  enabled: boolean;
  provider: aiApi.AIProvider;
  name: string;
  baseUrl: string;
  apiKey: string;
  model: string;
  systemPrompt: string;
  contextMessages: number;
  temperature: number;
  maxTokens: number;
  timeoutMs: number;
  ignoreGroups: boolean;
}

const EMPTY_FORM: AIFormValues = {
  enabled: true,
  provider: "openai",
  name: "",
  baseUrl: "https://api.openai.com/v1",
  apiKey: "",
  model: "gpt-4o-mini",
  systemPrompt: "",
  contextMessages: 12,
  temperature: 0.7,
  maxTokens: 0,
  timeoutMs: 30000,
  ignoreGroups: true,
};

const PROVIDERS: { id: aiApi.AIProvider; labelKey: string }[] = [
  { id: "openai", labelKey: "instanceSettings.ai.providerOpenAI" },
  { id: "dify", labelKey: "instanceSettings.ai.providerDify" },
  { id: "flowise", labelKey: "instanceSettings.ai.providerFlowise" },
  { id: "webhook", labelKey: "instanceSettings.ai.providerWebhook" },
];

const PROVIDER_URL_KEYS: Record<string, { label: string; placeholder: string; help: string }> = {
  openai: {
    label: "instanceSettings.ai.baseUrlOpenAI",
    placeholder: "https://api.openai.com/v1",
    help: "instanceSettings.ai.baseUrlOpenAIHelp",
  },
  dify: {
    label: "instanceSettings.ai.baseUrlDify",
    placeholder: "https://api.dify.ai/v1",
    help: "instanceSettings.ai.baseUrlDifyHelp",
  },
  flowise: {
    label: "instanceSettings.ai.baseUrlFlowise",
    placeholder: "https://seu-flowise",
    help: "instanceSettings.ai.baseUrlFlowiseHelp",
  },
  webhook: {
    label: "instanceSettings.ai.baseUrlWebhook",
    placeholder: "https://n8n.example.com/webhook/agente",
    help: "instanceSettings.ai.baseUrlWebhookHelp",
  },
};

function toForm(config: aiApi.AIConfig): AIFormValues {
  return {
    enabled: config.enabled,
    provider: (["openai", "dify", "flowise", "webhook"].includes(config.provider)
      ? config.provider
      : "openai") as aiApi.AIProvider,
    name: config.name ?? "",
    baseUrl: config.baseUrl ?? "",
    apiKey: "",
    model: config.model ?? "",
    systemPrompt: config.systemPrompt ?? "",
    contextMessages: config.contextMessages ?? 12,
    temperature: config.temperature ?? 0.7,
    maxTokens: config.maxTokens ?? 0,
    timeoutMs: config.timeoutMs ?? 30000,
    ignoreGroups: config.ignoreGroups ?? true,
  };
}

export default function AISection({ token }: { token: string }) {
  const { t } = useI18n();
  const { register, getValues, reset, watch, setValue } = useForm<AIFormValues>({
    defaultValues: EMPTY_FORM,
  });
  const [configId, setConfigId] = useState<string | null>(null);
  const [apiKeyConfigured, setApiKeyConfigured] = useState(false);
  const [sessions, setSessions] = useState<aiApi.AISession[]>([]);
  const [busy, setBusy] = useState<null | "save" | "delete" | "session">(null);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const provider = watch("provider");

  const applyConfig = useCallback(
    (config: aiApi.AIConfig) => {
      setConfigId(config.id);
      setApiKeyConfigured(Boolean(config.apiKeyConfigured));
      reset(toForm(config));
    },
    [reset]
  );

  const load = useCallback(async () => {
    const config = await aiApi.getAIConfig(token).catch(() => null);
    if (config) {
      applyConfig(config);
      const loaded = await aiApi.listAISessions(token).catch(() => []);
      setSessions(loaded);
    }
  }, [token, applyConfig]);
  useMountLoad(load);

  const handleSave = async () => {
    const form = getValues();
    if (!form.baseUrl.trim()) {
      toast.error(t("instanceSettings.ai.validationRequired"));
      return;
    }
    if (form.provider === "openai" && !form.model.trim()) {
      toast.error(t("instanceSettings.ai.validationRequired"));
      return;
    }
    if (form.provider === "dify" && !apiKeyConfigured && !form.apiKey.trim()) {
      toast.error(t("instanceSettings.ai.validationRequired"));
      return;
    }
    if (
      form.provider === "flowise" &&
      !form.model.trim() &&
      !form.baseUrl.toLowerCase().includes("/prediction")
    ) {
      toast.error(t("instanceSettings.ai.validationRequired"));
      return;
    }
    const payload: aiApi.AIConfigRequest = {
      enabled: form.enabled,
      provider: form.provider,
      name: form.name.trim(),
      baseUrl: form.baseUrl.trim(),
      apiKey: form.apiKey || undefined,
      model: form.model.trim(),
      systemPrompt: form.systemPrompt,
      contextMessages: Number(form.contextMessages) || 0,
      temperature: Number(form.temperature) || 0,
      maxTokens: Number(form.maxTokens) || 0,
      timeoutMs: Number(form.timeoutMs) || 30000,
      ignoreGroups: form.ignoreGroups,
    };
    setBusy("save");
    try {
      const saved = configId
        ? await aiApi.updateAIConfig(token, configId, payload)
        : await aiApi.createAIConfig(token, payload);
      applyConfig(saved);
      const loaded = await aiApi.listAISessions(token).catch(() => []);
      setSessions(loaded);
      toast.success(t("instanceSettings.toast.aiSaved"));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t("instanceSettings.toast.aiSaveError"));
    } finally {
      setBusy(null);
    }
  };

  const handleDelete = async () => {
    if (!configId) return;
    setBusy("delete");
    try {
      await aiApi.deleteAIConfig(token, configId);
      setConfigId(null);
      setApiKeyConfigured(false);
      setSessions([]);
      reset(EMPTY_FORM);
      toast.success(t("instanceSettings.toast.aiRemoved"));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t("instanceSettings.toast.aiRemoveError"));
    } finally {
      setBusy(null);
    }
  };

  const handleDeleteSession = async (id: string) => {
    setBusy("session");
    try {
      await aiApi.deleteAISession(token, id);
      setSessions((prev) => prev.filter((s) => s.id !== id));
      toast.success(t("instanceSettings.toast.aiSessionRemoved"));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t("instanceSettings.toast.aiSessionRemoveError"));
    } finally {
      setBusy(null);
    }
  };

  const inputClass =
    "mt-1 w-full rounded-md border border-input bg-background px-3 py-2 text-sm";
  const urlKeys = PROVIDER_URL_KEYS[provider] ?? PROVIDER_URL_KEYS.openai;

  return (
    <>
      <section id="ai" className={sectionClass(false)}>
        <h2 className="mb-1 text-lg font-semibold text-foreground">
          {t("instanceSettings.nav.ai")}
        </h2>
        <p className="mb-4 text-sm text-muted-foreground">
          {t("instanceSettings.ai.description")}
        </p>
        <div className="space-y-4">
          <label className="flex cursor-pointer items-center justify-between gap-3 rounded-lg border border-input/60 bg-background/40 p-3 text-sm font-medium text-foreground">
            {t("instanceSettings.ai.enabled")}
            <Switch {...register("enabled")} />
          </label>

          <div>
            <span className="text-sm font-medium text-foreground">
              {t("instanceSettings.ai.provider")}
            </span>
            <div
              role="tablist"
              aria-label={t("instanceSettings.ai.provider")}
              className="mt-2 flex flex-wrap gap-1 rounded-lg border border-input/60 bg-background/40 p-1"
            >
              {PROVIDERS.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  role="tab"
                  aria-selected={provider === item.id}
                  onClick={() => setValue("provider", item.id, { shouldDirty: true })}
                  className={cn(
                    "rounded-md px-3 py-1.5 text-sm transition-colors",
                    provider === item.id
                      ? "bg-primary/10 font-medium text-primary"
                      : "text-muted-foreground hover:bg-accent hover:text-foreground"
                  )}
                >
                  {t(item.labelKey)}
                </button>
              ))}
            </div>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <label className="text-sm">
              <span className="font-medium">{t("instanceSettings.ai.name")}</span>
              <input className={inputClass} {...register("name")} />
            </label>
            <label className="text-sm">
              <span className="font-medium">{t(urlKeys.label)}</span>
              <input className={inputClass} {...register("baseUrl")} placeholder={t(urlKeys.placeholder)} />
              <span className="mt-1 block text-xs text-muted-foreground">{t(urlKeys.help)}</span>
            </label>
            <label className="text-sm">
              <span className="font-medium">{t("instanceSettings.ai.apiKey")}</span>
              <input
                type="password"
                autoComplete="off"
                className={inputClass}
                {...register("apiKey")}
                placeholder={apiKeyConfigured ? t("instanceSettings.ai.apiKeyStored") : t("instanceSettings.ai.apiKeyPlaceholder")}
              />
            </label>

            {(provider === "openai" || provider === "flowise") && (
              <>
                <label className="text-sm">
                  <span className="font-medium">
                    {t(provider === "flowise" ? "instanceSettings.ai.modelFlowise" : "instanceSettings.ai.model")}
                  </span>
                  <input
                    className={inputClass}
                    {...register("model")}
                    placeholder={provider === "flowise" ? "chatflow-id" : "gpt-4o-mini"}
                  />
                </label>
                <label className="text-sm sm:col-span-2">
                  <span className="font-medium">{t("instanceSettings.ai.systemPrompt")}</span>
                  <textarea
                    rows={4}
                    className={inputClass}
                    {...register("systemPrompt")}
                    placeholder={t("instanceSettings.ai.systemPromptPlaceholder")}
                  />
                </label>
                <label className="text-sm">
                  <span className="font-medium">{t("instanceSettings.ai.contextMessages")}</span>
                  <input
                    type="number"
                    min={0}
                    max={100}
                    className={inputClass}
                    {...register("contextMessages", { valueAsNumber: true })}
                  />
                </label>
                <label className="text-sm">
                  <span className="font-medium">{t("instanceSettings.ai.temperature")}</span>
                  <input
                    type="number"
                    min={0}
                    max={2}
                    step={0.1}
                    className={inputClass}
                    {...register("temperature", { valueAsNumber: true })}
                  />
                </label>
                <label className="text-sm">
                  <span className="font-medium">{t("instanceSettings.ai.maxTokens")}</span>
                  <input
                    type="number"
                    min={0}
                    className={inputClass}
                    {...register("maxTokens", { valueAsNumber: true })}
                  />
                </label>
              </>
            )}

            {provider === "webhook" && (
              <p className="text-xs text-muted-foreground sm:col-span-2">
                {t("instanceSettings.ai.webhookHint")}
              </p>
            )}

            <label className="text-sm">
              <span className="font-medium">{t("instanceSettings.ai.timeoutMs")}</span>
              <input
                type="number"
                min={1000}
                max={120000}
                step={1000}
                className={inputClass}
                {...register("timeoutMs", { valueAsNumber: true })}
              />
            </label>
          </div>

          <label className="flex cursor-pointer items-center justify-between gap-3 rounded-lg border border-input/60 bg-background/40 p-3 text-sm font-medium text-foreground">
            {t("instanceSettings.ai.ignoreGroups")}
            <Switch {...register("ignoreGroups")} />
          </label>

          <div className="flex flex-wrap gap-2">
            <Button type="button" onClick={handleSave} disabled={busy !== null}>
              {busy === "save" ? t("instanceSettings.action.saving") : t("instanceSettings.ai.save")}
            </Button>
            {configId && (
              <Button
                type="button"
                variant="ghost"
                onClick={() => setConfirmDelete(true)}
                disabled={busy !== null}
              >
                {t("instanceSettings.ai.remove")}
              </Button>
            )}
          </div>

          {configId && sessions.length > 0 && (
            <div>
              <h3 className="mb-2 text-sm font-medium text-foreground">
                {t("instanceSettings.ai.sessions")}
              </h3>
              <ul className="divide-y divide-border rounded-md border border-border">
                {sessions.map((session) => (
                  <li
                    key={session.id}
                    className="flex items-center justify-between gap-2 px-3 py-2 text-sm"
                  >
                    <span className="min-w-0">
                      <span className="block truncate font-medium">{session.remoteJid}</span>
                      <span className="block truncate text-xs text-muted-foreground">
                        {session.conversationId
                          ? `#${session.conversationId}`
                          : t("instanceSettings.ai.localHistory")}
                      </span>
                    </span>
                    <Button
                      type="button"
                      variant="ghost"
                      disabled={busy !== null}
                      onClick={() => handleDeleteSession(session.id)}
                    >
                      {t("instanceSettings.ai.removeSession")}
                    </Button>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>
      </section>

      <ConfirmDialog
        open={confirmDelete}
        destructive
        title={t("instanceSettings.confirm.removeAITitle")}
        description={t("instanceSettings.confirm.removeAI")}
        confirmLabel={t("instanceSettings.ai.remove")}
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
