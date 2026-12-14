import { useEffect, useMemo, useState, useRef } from "react";
import { useParams, useNavigate } from "react-router-dom";
import { ArrowLeft, Save, Trash2, Power, Eye, EyeOff, Copy, Check, RefreshCw, Pencil, X, KeyRound } from "lucide-react";
import { Button, ConfirmDialog } from "@/components/ui";
import { InstanceSettingsSkeleton } from "@/components/base/PageSkeleton";
import { CloudSettingsCard } from "@/components/instances";
import ProxySection from "@/components/instances/settings/ProxySection";
import StorageSection from "@/components/instances/settings/StorageSection";
import ChatwootSection from "@/components/instances/settings/ChatwootSection";
import TypebotSection from "@/components/instances/settings/TypebotSection";
import SecuritySection from "@/components/instances/settings/SecuritySection";
import { sectionClass, UnsavedMark } from "@/components/instances/settings/shared";
import { toast } from "sonner";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import * as instancesApi from "@/services/api/instances";
import type { Instance, InstanceOverview, InstanceHealth } from "@/types/instance";
import { deviceLabel } from "@/utils/device";
import { cn } from "@/utils/cn";
import { sameMembers } from "@/utils/settingsDirty";
import { updateInstanceInCache, instanceKeys } from '@/hooks/useInstances';
import { usePolling } from '@/hooks/usePolling';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useI18n } from '@/i18n/I18nContext';
import '@/i18n/namespaces/instanceSettings';

const webhookSchema = z.object({
  webhookUrl: z.string().url("instanceSettings.validation.invalidUrl").optional().or(z.literal("")),
  subscribe: z.array(z.string()).optional(),
  rabbitmqEnable: z.string().optional(),
  websocketEnable: z.string().optional(),
  natsEnable: z.string().optional(),
  kafkaEnable: z.string().optional(),
  sqsEnable: z.string().optional(),
  sendDelayMs: z.number().int("instanceSettings.validation.pacingInvalid").min(0, "instanceSettings.validation.pacingInvalid").max(60000, "instanceSettings.validation.pacingInvalid").optional(),
  sendJitterMs: z.number().int("instanceSettings.validation.pacingInvalid").min(0, "instanceSettings.validation.pacingInvalid").max(60000, "instanceSettings.validation.pacingInvalid").optional(),
});

const advancedSchema = z.object({
  alwaysOnline: z.boolean().optional(),
  rejectCall: z.boolean().optional(),
  readMessages: z.boolean().optional(),
  ignoreGroups: z.boolean().optional(),
  ignoreStatus: z.boolean().optional(),
});

type WebhookFormData = z.infer<typeof webhookSchema>;
type AdvancedFormData = z.infer<typeof advancedSchema>;

// Parse the events string ("MESSAGE,QRCODE,CONNECTION") into an array. Declared
// outside the component so the parse is a pure function of the string.
function parseEvents(events: string): string[] {
  return events
    .split(",")
    .map((e) => e.trim())
    .filter(Boolean);
}

const SECTIONS = [
  { id: "connection", labelKey: "instanceSettings.nav.connection" },
  { id: "webhooks", labelKey: "instanceSettings.nav.webhooks" },
  { id: "events", labelKey: "instanceSettings.nav.events" },
  { id: "proxy", labelKey: "instanceSettings.nav.proxy" },
  { id: "storage", labelKey: "instanceSettings.nav.storage" },
  { id: "chatwoot", labelKey: "instanceSettings.nav.chatwoot" },
  { id: "typebot", labelKey: "instanceSettings.nav.typebot" },
  { id: "security", labelKey: "instanceSettings.nav.security" },
  { id: "behavior", labelKey: "instanceSettings.nav.behavior" },
  { id: "danger", labelKey: "instanceSettings.nav.danger" },
] as const;

const availableEvents = [
  "ALL",
  "MESSAGE",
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
];

export default function InstanceSettings() {
  const { t } = useI18n();
  const { instanceId } = useParams<{ instanceId: string }>();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const instanceQuery = useQuery({
    queryKey: instanceKeys.detail(instanceId ?? ''),
    queryFn: () => instancesApi.fetchInstance(instanceId as string),
    enabled: Boolean(instanceId),
    retry: false,
  });
  const instance = instanceQuery.data ?? null;
  const isLoading = instanceQuery.isLoading;
  // Mutation responses and the pairing poll write through to the cache; the
  // name matches the old useState setter so call sites stay unchanged.
  const setInstance = (next: Instance) =>
    queryClient.setQueryData(instanceKeys.detail(instanceId ?? ''), next);
  const [overview, setOverview] = useState<InstanceOverview | null>(null);
  const [editedEvents, setEditedEvents] = useState<string[] | null>(null);
  const [savingSection, setSavingSection] = useState<null | "webhook" | "behavior">(null);
  const [activeSection, setActiveSection] = useState<string>(SECTIONS[0].id);
  const scrollerRef = useRef<HTMLDivElement>(null);
  const [showToken, setShowToken] = useState(false);
  const [copied, setCopied] = useState(false);
  const [isEditingName, setIsEditingName] = useState(false);
  const [nameDraft, setNameDraft] = useState("");
  const [isRenaming, setIsRenaming] = useState(false);
  const [pendingConfirm, setPendingConfirm] = useState<null | "delete" | "disconnect">(null);
  const isInitialized = useRef(false);

  const [proxyDirty, setProxyDirty] = useState(false);
  const [health, setHealth] = useState<InstanceHealth | null>(null);

  // Phone pairing is a one-off connection action, not a persisted setting.
  const [pairPhone, setPairPhone] = useState("");
  const [pairingCode, setPairingCode] = useState<string | null>(null);
  const [isPairing, setIsPairing] = useState(false);
  const [copiedPairing, setCopiedPairing] = useState(false);

  const {
    register: registerWebhook,
    handleSubmit: handleSubmitWebhook,
    formState: { errors: webhookErrors, isDirty: webhookFormDirty },
    reset: resetWebhook,
  } = useForm<WebhookFormData>({
    resolver: zodResolver(webhookSchema),
  });

  const {
    register: registerAdvanced,
    handleSubmit: handleSubmitAdvanced,
    formState: { isDirty: behaviorDirty },
    reset: resetAdvanced,
  } = useForm<AdvancedFormData>({
    resolver: zodResolver(advancedSchema),
  });

  // Secondary per-instance data (overview, proxy, S3, HMAC, health) loads once
  // per instance id; failures are non-fatal — the section still works.
  const secondaryLoadedFor = useRef<string | null>(null);
  useEffect(() => {
    if (!instance || secondaryLoadedFor.current === instance.id) return;
    secondaryLoadedFor.current = instance.id;

    instancesApi.fetchInstanceOverview(instance.id).then(setOverview).catch(() => {});
    instancesApi
      .getInstanceHealth(instance.apikey || "")
      .then((h) => setHealth(h || null))
      .catch(() => {});
  }, [instance]);

  useEffect(() => {
    if (instanceQuery.error) {
      toast.error(t('instanceSettings.toast.loadError'));
    }
  }, [instanceQuery.error, t]);

  // Populate forms when instance data is loaded (only once)
  useEffect(() => {
    if (!instance || isInitialized.current) return;

    // Populate webhook form
    resetWebhook({
      webhookUrl: instance.webhook || "",
      rabbitmqEnable: instance.rabbitmqEnable || "",
      websocketEnable: instance.websocketEnable || "",
      natsEnable: instance.natsEnable || "",
      kafkaEnable: instance.kafkaEnable || "",
      sqsEnable: instance.sqsEnable || "",
      sendDelayMs: instance.sendDelayMs ?? 0,
      sendJitterMs: instance.sendJitterMs ?? 0,
    });

    // Populate advanced settings form
    resetAdvanced({
      alwaysOnline: instance.alwaysOnline || false,
      rejectCall: instance.rejectCall || false,
      readMessages: instance.readMessages || false,
      ignoreGroups: instance.ignoreGroups || false,
      ignoreStatus: instance.ignoreStatus || false,
    });

    isInitialized.current = true;
  }, [instance, resetWebhook, resetAdvanced]);

  // While a pairing code is on screen, poll the instance so the page flips to
  // "connected" soon after the user finishes on WhatsApp.
  usePolling(
    async () => {
      try {
        const fresh = await instancesApi.fetchInstance(instanceId as string);
        if (!fresh.connected) return;

        setInstance(fresh);
        updateInstanceInCache(fresh.instanceName, fresh);
        setPairingCode(null);
        setPairPhone('');
        toast.success(
          t('instanceSettings.connection.success', {
            name: fresh.instanceName,
          })
        );
      } catch {
        // Transient poll failure: keep the code and try again next tick.
      }
    },
    2500,
    Boolean(pairingCode && instanceId && !instance?.connected)
  );

  // Derive the event checkboxes from the instance. parseEvents returns a new
  // array each render, so it is memoized; setEditedEvents still records the
  // user's edits. This avoids setting state in an effect.
  const parsedEvents = useMemo(
    () => (instance?.events ? parseEvents(instance.events) : []),
    [instance]
  );
  const selectedEvents = editedEvents ?? parsedEvents;

  const toggleEvent = (event: string) => {
    setEditedEvents((prev) => {
      const current = prev ?? parsedEvents;
      if (event === "ALL") {
        if (current.includes("ALL")) {
          return [];
        }
        return ["ALL"];
      }

      if (current.includes("ALL")) {
        return [event];
      }

      if (current.includes(event)) {
        return current.filter((e) => e !== event);
      }
      return [...current, event];
    });
  };

  const onSubmitWebhook = async (data: WebhookFormData) => {
    if (!instance?.apikey || !instanceId) {
      toast.error(t('instanceSettings.toast.tokenNotFound'));
      return;
    }

    try {
      setSavingSection("webhook");
      const config = {
        webhookUrl: data.webhookUrl || "",
        subscribe: selectedEvents,
        rabbitmqEnable: data.rabbitmqEnable || "",
        websocketEnable: data.websocketEnable || "",
        natsEnable: data.natsEnable || "",
        kafkaEnable: data.kafkaEnable || "",
        sqsEnable: data.sqsEnable || "",
        sendDelayMs: data.sendDelayMs ?? 0,
        sendJitterMs: data.sendJitterMs ?? 0,
      };

      await instancesApi.connectInstance(instance.apikey, config);
      resetWebhook({
        webhookUrl: data.webhookUrl || "",
        rabbitmqEnable: data.rabbitmqEnable || "",
        websocketEnable: data.websocketEnable || "",
        natsEnable: data.natsEnable || "",
        kafkaEnable: data.kafkaEnable || "",
        sqsEnable: data.sqsEnable || "",
        sendDelayMs: data.sendDelayMs ?? 0,
        sendJitterMs: data.sendJitterMs ?? 0,
      });
      setEditedEvents(null);
      toast.success(t('instanceSettings.toast.webhookUpdated'));

      // Refetch instance data
      const updatedInstance = await instancesApi.fetchInstance(instanceId);
      setInstance(updatedInstance);
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : t('instanceSettings.toast.webhookUpdateError')
      );
    } finally {
      setSavingSection(null);
    }
  };

  const onSubmitAdvanced = async (data: AdvancedFormData) => {
    if (!instance?.apikey || !instance?.id || !instanceId) {
      toast.error(t('instanceSettings.toast.tokenNotFound'));
      return;
    }

    try {
      setSavingSection("behavior");
      await instancesApi.updateAdvancedSettings(
        instance.id,
        instance.apikey,
        data
      );
      resetAdvanced({
        alwaysOnline: Boolean(data.alwaysOnline),
        rejectCall: Boolean(data.rejectCall),
        readMessages: Boolean(data.readMessages),
        ignoreGroups: Boolean(data.ignoreGroups),
        ignoreStatus: Boolean(data.ignoreStatus),
      });
      toast.success(t('instanceSettings.toast.advancedUpdated'));

      // Refetch instance data
      const updatedInstance = await instancesApi.fetchInstance(instanceId);
      setInstance(updatedInstance);
    } catch (error) {
      toast.error(
        error instanceof Error
          ? error.message
          : t('instanceSettings.toast.advancedUpdateError')
      );
    } finally {
      setSavingSection(null);
    }
  };

  const handleDisconnect = async () => {
    if (!instance?.apikey || !instanceId) {
      toast.error(t('instanceSettings.toast.tokenNotFound'));
      return;
    }

    try {
      toast.info(t('instanceSettings.toast.disconnecting', { name: instance.instanceName }));
      await instancesApi.logoutInstance(instance.apikey);

      // Refetch instance data
      const updatedInstance = await instancesApi.fetchInstance(instanceId);
      setInstance(updatedInstance);

      toast.success(t('instanceSettings.toast.disconnected', { name: instance.instanceName }));
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : t('instanceSettings.toast.disconnectError')
      );
    }
  };

  const handleDelete = async () => {
    if (!instance?.id) {
      toast.error(t('instanceSettings.toast.idNotFound'));
      return;
    }

    try {
      toast.info(t('instanceSettings.toast.deleting', { name: instance.instanceName }));
      await instancesApi.deleteInstance(instance.id);
      toast.success(t('instanceSettings.toast.deleted', { name: instance.instanceName }));
      navigate("/manager/instances");
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : t('instanceSettings.toast.deleteError')
      );
    }
  };

  const handleCopyToken = async () => {
    if (!instance?.apikey) return;
    try {
      await navigator.clipboard.writeText(instance.apikey);
      setCopied(true);
      toast.success(t('instanceSettings.toast.tokenCopied'));
      setTimeout(() => setCopied(false), 2000);
    } catch {
      toast.error(t('instanceSettings.toast.copyError'));
    }
  };

  const handleGeneratePairingCode = async () => {
    if (!instance?.apikey || !instanceId) {
      toast.error(t('instanceSettings.toast.tokenNotFound'));
      return;
    }

    if (instance.connected) {
      toast.error(t('instanceSettings.connection.alreadyConnected'));
      return;
    }

    let phone = pairPhone.trim();
    if (!phone) {
      toast.error(t('instanceSettings.connection.phoneRequired'));
      return;
    }
    if (!phone.startsWith('+')) {
      phone = `+${phone}`;
    }

    setIsPairing(true);
    setPairingCode(null);
    try {
      // Empty body: webhook/events/producers are already persisted from the
      // Webhook card; this only starts the session so pairing can begin.
      await instancesApi.connectInstance(instance.apikey, {});
      const pairData = await instancesApi.pairInstance(instance.apikey, {
        subscribe: instance.events ? parseEvents(instance.events) : [],
        phone,
      });
      setPairingCode(pairData.pairingCode);
      toast.success(t('instanceSettings.connection.codeGenerated'));
    } catch (error) {
      toast.error(
        error instanceof Error
          ? error.message
          : t('instanceSettings.connection.codeError')
      );
    } finally {
      setIsPairing(false);
    }
  };

  const handleCopyPairingCode = async () => {
    if (!pairingCode) return;
    try {
      await navigator.clipboard.writeText(pairingCode);
      setCopiedPairing(true);
      toast.success(t('instanceSettings.connection.codeCopied'));
      setTimeout(() => setCopiedPairing(false), 2000);
    } catch {
      toast.error(t('instanceSettings.toast.copyError'));
    }
  };

  const startEditName = () => {
    if (!instance) return;
    setNameDraft(instance.instanceName);
    setIsEditingName(true);
  };

  const cancelEditName = () => {
    setIsEditingName(false);
    setNameDraft("");
  };

  const handleRename = async () => {
    if (!instanceId) return;

    const name = nameDraft.trim();
    if (!name) {
      toast.error(t('instanceSettings.toast.nameRequired'));
      return;
    }
    if (name === instance?.instanceName) {
      cancelEditName();
      return;
    }

    setIsRenaming(true);
    try {
      const updated = await instancesApi.renameInstance(instanceId, name);
      setInstance(updated);
      // Keep the instances list in sync without a full refetch. The list is
      // keyed by name, so update the entry under its previous name.
      if (instance?.instanceName) {
        updateInstanceInCache(instance.instanceName, {
          instanceName: updated.instanceName,
          profileName: updated.profileName,
        });
      }
      setIsEditingName(false);
      setNameDraft("");
      toast.success(t('instanceSettings.toast.renamed'));
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : t('instanceSettings.toast.renameError')
      );
    } finally {
      setIsRenaming(false);
    }
  };

  useEffect(() => {
    const root = scrollerRef.current;
    if (!root || typeof IntersectionObserver === "undefined") return;
    const nodes = SECTIONS.map((section) => document.getElementById(section.id)).filter(
      (node): node is HTMLElement => node !== null
    );
    if (nodes.length === 0) return;

    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries
          .filter((entry) => entry.isIntersecting)
          .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top);
        const id = visible[0]?.target.id;
        if (id) setActiveSection(id);
      },
      { root, rootMargin: "-10% 0px -70% 0px", threshold: 0 }
    );
    nodes.forEach((node) => observer.observe(node));
    return () => observer.disconnect();
  }, [instance, isLoading]);

  if (isLoading) return <InstanceSettingsSkeleton />;

  if (!instance) {
    return (
      <div className="flex h-full items-center justify-center">
        <div className="text-center">
          <h2 className="text-xl font-semibold text-foreground mb-2">
            {t('instanceSettings.notFoundTitle')}
          </h2>
          <p className="text-muted-foreground mb-4">
            {t('instanceSettings.notFoundDescription', { id: instanceId ?? '' })}
          </p>
          <Button onClick={() => navigate("/manager/instances")}>
            <ArrowLeft className="h-4 w-4 mr-2" />
            {t('instanceSettings.backToInstances')}
          </Button>
        </div>
    </div>
  );
  }

  const eventsDirty = editedEvents !== null && !sameMembers(editedEvents, parsedEvents);
  const webhookBusy = savingSection === "webhook";
  const behaviorBusy = savingSection === "behavior";
  const saving = savingSection !== null;
  const unsavedLabel = t("instanceSettings.unsaved");
  const showSection = (id: string) => {
    setActiveSection(id);
    document.getElementById(id)?.scrollIntoView({ behavior: "smooth", block: "start" });
  };

  return (
    <div className="h-full flex flex-col">
      {/* Header */}
      <div className="border-b border-sidebar-border bg-sidebar p-4 sm:p-6">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-4">
            <Button
              variant="ghost"
              size="icon"
              onClick={() => navigate("/manager/instances")}
              title={t('instanceSettings.backToInstances')}
              aria-label={t('instanceSettings.backToInstances')}
              className="text-sidebar-foreground hover:bg-sidebar-accent"
            >
              <ArrowLeft className="h-5 w-5" />
            </Button>
            <div>
              <h1 className="text-2xl font-bold text-foreground">
                {t('instanceSettings.pageTitle')}
              </h1>
              <p className="text-sm text-muted-foreground">
                {instance.instanceName}
              </p>
            </div>
          </div>
        </div>
      </div>

      {/* Content */}
      <div ref={scrollerRef} className="flex-1 overflow-y-auto">
        <nav
          aria-label={t("instanceSettings.nav.label")}
          className="sticky top-0 z-10 border-b border-sidebar-border bg-background"
        >
          <div className="mx-auto flex max-w-4xl gap-1 overflow-x-auto px-4 py-2 sm:px-6">
            {SECTIONS.map((section) => {
              const dirty =
                (section.id === "webhooks" && webhookFormDirty) ||
                (section.id === "events" && eventsDirty) ||
                (section.id === "proxy" && proxyDirty) ||
                (section.id === "behavior" && behaviorDirty);
              const active = activeSection === section.id;
              return (
                <button
                  key={section.id}
                  type="button"
                  data-section={section.id}
                  data-unsaved={dirty ? "true" : "false"}
                  aria-current={active ? "true" : undefined}
                  onClick={() => showSection(section.id)}
                  className={cn(
                    "inline-flex shrink-0 items-center gap-1.5 rounded-full px-3 py-1 text-sm transition-colors",
                    active
                      ? "bg-primary/10 font-medium text-primary"
                      : "text-muted-foreground hover:bg-accent hover:text-foreground"
                  )}
                >
                  {t(section.labelKey)}
                  {dirty && (
                    <span className="h-1.5 w-1.5 rounded-full bg-amber-500" aria-hidden />
                  )}
                </button>
              );
            })}
          </div>
        </nav>
        <div className="mx-auto max-w-4xl space-y-6 p-4 sm:p-6">
          {/* Instance Info Card */}
          <div className="rounded-lg border border-sidebar-border bg-card p-6">
            <h2 className="text-lg font-semibold text-foreground mb-4">
              {t('instanceSettings.info.title')}
            </h2>
            <div className="space-y-4">
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <div>
                  <label className="text-sm font-medium text-foreground">
                    {t('instanceSettings.field.instanceName')}
                  </label>
                  {isEditingName ? (
                    <div className="mt-1 flex items-center gap-2">
                      <input
                        type="text"
                        value={nameDraft}
                        autoFocus
                        maxLength={100}
                        onChange={(e) => setNameDraft(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter") {
                            e.preventDefault();
                            handleRename();
                          } else if (e.key === "Escape") {
                            cancelEditName();
                          }
                        }}
                        className="min-w-0 flex-1 rounded-md border border-input bg-background px-3 py-1.5 text-sm text-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                      />
                      <Button
                        type="button"
                        size="icon"
                        onClick={handleRename}
                        disabled={isRenaming}
                        title={t('instanceSettings.action.saveName')}
                      >
                        <Check className="h-4 w-4" />
                      </Button>
                      <Button
                        type="button"
                        size="icon"
                        variant="ghost"
                        onClick={cancelEditName}
                        disabled={isRenaming}
                        title={t('common.cancel')}
                      >
                        <X className="h-4 w-4" />
                      </Button>
                    </div>
                  ) : (
                    <div className="mt-1 flex items-center gap-2">
                      <p className="text-sm text-muted-foreground">
                        {instance.instanceName}
                      </p>
                      <button
                        type="button"
                        onClick={startEditName}
                        className="text-muted-foreground hover:text-foreground transition-colors"
                        title={t('instanceSettings.action.editName')}
                      >
                        <Pencil size={16} />
                      </button>
                    </div>
                  )}
                </div>
                <div>
                  <label className="text-sm font-medium text-foreground">
                    {t('instanceSettings.field.instanceToken')}
                  </label>
                  <div className="mt-1 flex min-w-0 items-center gap-2">
                    <p className="min-w-0 flex-1 break-all text-sm text-muted-foreground font-mono">
                      {showToken ? (instance.apikey || '') : '•'.repeat((instance.apikey || '').length)}
                    </p>
                    <button
                      type="button"
                      onClick={() => setShowToken(!showToken)}
                      className="shrink-0 text-muted-foreground hover:text-foreground transition-colors"
                      title={showToken ? t('instanceSettings.action.hideToken') : t('instanceSettings.action.showToken')}
                    >
                      {showToken ? <EyeOff size={18} /> : <Eye size={18} />}
                    </button>
                    <button
                      type="button"
                      onClick={handleCopyToken}
                      className="shrink-0 text-muted-foreground hover:text-foreground transition-colors"
                      title={t('instanceSettings.action.copyToken')}
                    >
                      {copied ? (
                        <Check size={18} className="text-green-500" />
                      ) : (
                        <Copy size={18} />
                      )}
                    </button>
                  </div>
                </div>
                <div>
                  <label className="text-sm font-medium text-foreground">
                    {t('instanceSettings.field.status')}
                  </label>
                  <p className="mt-1 text-sm text-muted-foreground">
                    {instance.status === "open" ? t('instanceSettings.status.connected') : t('instanceSettings.status.disconnected')}
                  </p>
                </div>
                {instance.owner && (
                  <div>
                    <label className="text-sm font-medium text-foreground">
                      {t('instanceSettings.field.number')}
                    </label>
                    <p className="mt-1 text-sm text-muted-foreground">
                      {instance.owner}
                    </p>
                  </div>
                )}
                {instance.profileName && (
                  <div>
                    <label className="text-sm font-medium text-foreground">
                      {t('instanceSettings.field.profileName')}
                    </label>
                    <p className="mt-1 text-sm text-muted-foreground">
                      {instance.profileName}
                    </p>
                  </div>
                )}
                {deviceLabel(overview?.platform) && (
                  <div>
                    <label className="text-sm font-medium text-foreground">
                      {t('instanceSettings.field.device')}
                    </label>
                    <p className="mt-1 text-sm text-muted-foreground">
                      {deviceLabel(overview?.platform)}
                    </p>
                  </div>
                )}
                {overview?.businessName && (
                  <div>
                    <label className="text-sm font-medium text-foreground">
                      {t('instanceSettings.field.businessName')}
                    </label>
                    <p className="mt-1 text-sm text-muted-foreground">
                      {overview.businessName}
                    </p>
                  </div>
                )}
              </div>
            </div>
          </div>

          {instance.integration === 'WHATSAPP-BUSINESS' && (
            <CloudSettingsCard instance={instance} />
          )}

          {/* Connection Settings Card */}
          <section id="connection" className={sectionClass(false)}>
            <h2 className="mb-1 flex items-center gap-2 text-lg font-semibold text-foreground">
              <KeyRound className="h-5 w-5" />
              {t('instanceSettings.connection.title')}
            </h2>
            <p className="mb-4 text-xs text-muted-foreground">
              {t('instanceSettings.connection.description')}
            </p>

            <div className="space-y-4">
              <div>
                <label
                  htmlFor="pairPhone"
                  className="mb-1 block text-sm font-medium text-foreground"
                >
                  {t('instanceSettings.connection.phone')}
                </label>
                <div className="flex flex-col gap-2 sm:flex-row">
                  <input
                    id="pairPhone"
                    type="tel"
                    value={pairPhone}
                    onChange={(e) => setPairPhone(e.target.value)}
                    placeholder={t('instanceSettings.connection.phonePlaceholder')}
                    disabled={isPairing || instance.connected}
                    className="w-full rounded-md border border-input bg-background px-3 py-2 text-foreground placeholder:text-muted-foreground focus:outline-none focus:ring-2 focus:ring-ring disabled:opacity-60 sm:flex-1"
                  />
                  <Button
                    type="button"
                    onClick={handleGeneratePairingCode}
                    disabled={
                      isPairing || instance.connected || !pairPhone.trim()
                    }
                    className="gap-2 sm:w-auto"
                  >
                    {isPairing ? (
                      <RefreshCw className="h-4 w-4 animate-spin" />
                    ) : (
                      <KeyRound className="h-4 w-4" />
                    )}
                    {isPairing
                      ? t('instanceSettings.connection.generating')
                      : t('instanceSettings.connection.generate')}
                  </Button>
                </div>
                <p className="mt-1 text-xs text-muted-foreground">
                  {t('instanceSettings.connection.phoneHelp')}
                </p>
              </div>

              {instance.connected && (
                <div className="rounded-md border border-sidebar-border bg-sidebar-accent/40 p-3 text-xs text-muted-foreground">
                  {t('instanceSettings.connection.connectedHint')}
                </div>
              )}

              {pairingCode && !instance.connected && (
                <div className="rounded-lg border border-primary/30 bg-primary/5 p-4">
                  <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
                    {t('instanceSettings.connection.codeLabel')}
                  </p>
                  <div className="mt-2 flex items-center gap-2">
                    <p className="font-mono text-2xl font-semibold tracking-[0.2em] text-foreground">
                      {pairingCode}
                    </p>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      onClick={handleCopyPairingCode}
                      title={t('instanceSettings.connection.copyCode')}
                      aria-label={t('instanceSettings.connection.copyCode')}
                    >
                      {copiedPairing ? (
                        <Check className="h-4 w-4 text-green-500" />
                      ) : (
                        <Copy className="h-4 w-4" />
                      )}
                    </Button>
                  </div>
                  <p className="mt-2 text-xs text-muted-foreground">
                    {t('instanceSettings.connection.codeHelp')}
                  </p>
                  <div className="mt-3 flex items-center gap-2 text-xs text-primary">
                    <span className="relative flex h-2 w-2">
                      <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-primary opacity-75" />
                      <span className="relative inline-flex h-2 w-2 rounded-full bg-primary" />
                    </span>
                    {t('instanceSettings.connection.waiting')}
                  </div>
                </div>
              )}
            </div>
          </section>

          {/* Webhook and events share one save: the API writes them together. */}
          <form onSubmit={handleSubmitWebhook(onSubmitWebhook)} className="space-y-6">
            <section id="webhooks" className={sectionClass(webhookFormDirty)}>
              <h2 className="mb-4 flex items-center gap-2 text-lg font-semibold text-foreground">
                {t('instanceSettings.webhook.title')}
                {webhookFormDirty && <UnsavedMark label={unsavedLabel} />}
              </h2>
              <div className="space-y-4">
                <div>
                  <label
                    htmlFor="webhookUrl"
                    className="block text-sm font-medium text-foreground mb-1"
                  >
                    {t('instanceSettings.webhook.url')}
                  </label>
                  <input
                    id="webhookUrl"
                    type="url"
                    placeholder={t('instanceSettings.webhook.urlPlaceholder')}
                    {...registerWebhook("webhookUrl")}
                    className="w-full rounded-md border border-input bg-background px-3 py-2 text-foreground placeholder:text-muted-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                  />
                  {webhookErrors.webhookUrl && (
                    <p className="mt-1 text-sm text-destructive">
                      {t(webhookErrors.webhookUrl.message ?? '')}
                    </p>
                  )}
                  <p className="mt-1 text-xs text-muted-foreground">
                    {t('instanceSettings.webhook.urlHelp')}
                  </p>
                </div>

                <div className="grid grid-cols-1 gap-4 sm:grid-cols-4">
                  <div>
                    <label
                      htmlFor="rabbitmqEnable"
                      className="block text-sm font-medium text-foreground mb-1"
                    >
                      RabbitMQ
                    </label>
                    <select
                      id="rabbitmqEnable"
                      {...registerWebhook("rabbitmqEnable")}
                      className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                    >
                      <option value="">{t('instanceSettings.option.default')}</option>
                      <option value="enabled">{t('instanceSettings.option.enabled')}</option>
                      <option value="disabled">{t('instanceSettings.option.disabled')}</option>
                    </select>
                  </div>

                  <div>
                    <label
                      htmlFor="websocketEnable"
                      className="block text-sm font-medium text-foreground mb-1"
                    >
                      WebSocket
                    </label>
                    <select
                      id="websocketEnable"
                      {...registerWebhook("websocketEnable")}
                      className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                    >
                      <option value="">{t('instanceSettings.option.default')}</option>
                      <option value="enabled">{t('instanceSettings.option.enabled')}</option>
                      <option value="disabled">{t('instanceSettings.option.disabled')}</option>
                    </select>
                  </div>

                  <div>
                    <label
                      htmlFor="natsEnable"
                      className="block text-sm font-medium text-foreground mb-1"
                    >
                      NATS
                    </label>
                    <select
                      id="natsEnable"
                      {...registerWebhook("natsEnable")}
                      className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                    >
                      <option value="">{t('instanceSettings.option.default')}</option>
                      <option value="enabled">{t('instanceSettings.option.enabled')}</option>
                      <option value="disabled">{t('instanceSettings.option.disabled')}</option>
                    </select>
                  </div>

                  <div>
                    <label
                      htmlFor="kafkaEnable"
                      className="block text-sm font-medium text-foreground mb-1"
                    >
                      Kafka
                    </label>
                    <select
                      id="kafkaEnable"
                      {...registerWebhook("kafkaEnable")}
                      className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                    >
                      <option value="">{t('instanceSettings.option.default')}</option>
                      <option value="enabled">{t('instanceSettings.option.enabled')}</option>
                      <option value="disabled">{t('instanceSettings.option.disabled')}</option>
                    </select>
                  </div>

                  <div>
                    <label
                      htmlFor="sqsEnable"
                      className="block text-sm font-medium text-foreground mb-1"
                    >
                      SQS
                    </label>
                    <select
                      id="sqsEnable"
                      {...registerWebhook("sqsEnable")}
                      className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                    >
                      <option value="">{t('instanceSettings.option.default')}</option>
                      <option value="enabled">{t('instanceSettings.option.enabled')}</option>
                      <option value="disabled">{t('instanceSettings.option.disabled')}</option>
                    </select>
                  </div>
                </div>

                <div>
                  <h3 className="text-sm font-medium text-foreground mb-1">
                    {t('instanceSettings.webhook.pacingTitle')}
                  </h3>
                  <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                    <div>
                      <label
                        htmlFor="sendDelayMs"
                        className="block text-sm font-medium text-foreground mb-1"
                      >
                        {t('instanceSettings.webhook.pacingDelay')}
                      </label>
                      <input
                        id="sendDelayMs"
                        type="number"
                        min={0}
                        max={60000}
                        step={100}
                        {...registerWebhook("sendDelayMs", { valueAsNumber: true })}
                        className="w-full rounded-md border border-input bg-background px-3 py-2 text-foreground placeholder:text-muted-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                      />
                      {webhookErrors.sendDelayMs && (
                        <p className="mt-1 text-sm text-destructive">
                          {t(webhookErrors.sendDelayMs.message ?? '')}
                        </p>
                      )}
                    </div>
                    <div>
                      <label
                        htmlFor="sendJitterMs"
                        className="block text-sm font-medium text-foreground mb-1"
                      >
                        {t('instanceSettings.webhook.pacingJitter')}
                      </label>
                      <input
                        id="sendJitterMs"
                        type="number"
                        min={0}
                        max={60000}
                        step={100}
                        {...registerWebhook("sendJitterMs", { valueAsNumber: true })}
                        className="w-full rounded-md border border-input bg-background px-3 py-2 text-foreground placeholder:text-muted-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                      />
                      {webhookErrors.sendJitterMs && (
                        <p className="mt-1 text-sm text-destructive">
                          {t(webhookErrors.sendJitterMs.message ?? '')}
                        </p>
                      )}
                    </div>
                  </div>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {t('instanceSettings.webhook.pacingHelp')}
                  </p>
                </div>

                <div className="flex justify-end">
                  <Button type="submit" disabled={saving || !webhookFormDirty} className="gap-2">
                    <Save className="h-4 w-4" />
                    {webhookBusy ? t('instanceSettings.action.saving') : t('instanceSettings.webhook.save')}
                  </Button>
                </div>
              </div>
            </section>

            <section id="events" className={sectionClass(eventsDirty)}>
              <h2 className="mb-1 flex items-center gap-2 text-lg font-semibold text-foreground">
                {t('instanceSettings.nav.events')}
                {eventsDirty && <UnsavedMark label={unsavedLabel} />}
              </h2>
              <p className="mb-4 text-xs text-muted-foreground">
                {t('instanceSettings.events.savedWithWebhook')}
              </p>
              <div className="space-y-4">
                <div>
                  <label className="block text-sm font-medium text-foreground mb-2">
                    {t('instanceSettings.webhook.events')}
                  </label>
                  <div className="space-y-2 rounded-md border border-input p-3 max-h-60 overflow-y-auto">
                    {/* ALL Option */}
                    <div className="p-2 rounded-md bg-primary/10 border border-primary/20">
                      <label className="flex items-center gap-2 cursor-pointer">
                        <input
                          type="checkbox"
                          checked={selectedEvents.includes("ALL")}
                          onChange={() => toggleEvent("ALL")}
                          className="rounded border-input w-4 h-4"
                        />
                        <span className="text-sm font-semibold text-primary">
                          {t('instanceSettings.events.ALL')}
                        </span>
                      </label>
                    </div>

                    {/* Individual Events */}
                    <div className="grid grid-cols-2 gap-2">
                      {availableEvents
                        .filter((e) => e !== "ALL")
                        .map((event) => (
                        <label
                          key={event}
                          className="flex items-center gap-2 text-sm cursor-pointer hover:bg-accent p-2 rounded"
                        >
                          <input
                            type="checkbox"
                              checked={
                                selectedEvents.includes(event) ||
                                selectedEvents.includes("ALL")
                              }
                            onChange={() => toggleEvent(event)}
                              disabled={selectedEvents.includes("ALL")}
                            className="rounded border-input"
                          />
                            <span
                              className={
                                selectedEvents.includes("ALL")
                                  ? "text-muted-foreground"
                                  : "text-foreground"
                              }
                            >
                            {t(`instanceSettings.events.${event}`)}
                          </span>
                        </label>
                      ))}
                    </div>
                  </div>
                </div>

                <div className="flex justify-end">
                  <Button type="submit" disabled={saving || !eventsDirty} className="gap-2">
                    <Save className="h-4 w-4" />
                    {webhookBusy ? t('instanceSettings.action.saving') : t('instanceSettings.events.save')}
                  </Button>
                </div>
              </div>
            </section>
          </form>

          {/* Proxy Settings Card */}
          {/* Per-instance S3 */}
          {/* Webhook HMAC + health */}
          <ProxySection instanceId={instanceId} onDirtyChange={setProxyDirty} />
          <StorageSection token={instance.apikey || ""} />
          <ChatwootSection token={instance.apikey || ""} instanceId={instanceId ?? ""} />
          <TypebotSection token={instance.apikey || ""} />
          <SecuritySection token={instance.apikey || ""} health={health} />
          {/* Advanced Settings Card */}
          <form onSubmit={handleSubmitAdvanced(onSubmitAdvanced)}>
            <section id="behavior" className={sectionClass(behaviorDirty)}>
              <h2 className="mb-4 flex items-center gap-2 text-lg font-semibold text-foreground">
                {t('instanceSettings.nav.behavior')}
                {behaviorDirty && <UnsavedMark label={unsavedLabel} />}
              </h2>
              <div className="space-y-4">
                <div className="flex items-center justify-between">
                  <div>
                    <label
                      htmlFor="alwaysOnline"
                      className="text-sm font-medium text-foreground cursor-pointer"
                    >
                      {t('instanceSettings.advanced.alwaysOnline')}
                    </label>
                    <p className="text-xs text-muted-foreground">
                      {t('instanceSettings.advanced.alwaysOnlineHelp')}
                    </p>
                  </div>
                  <input
                    id="alwaysOnline"
                    type="checkbox"
                    {...registerAdvanced("alwaysOnline")}
                    className="rounded border-input w-4 h-4"
                  />
                </div>

                <div className="flex items-center justify-between">
                  <div>
                    <label
                      htmlFor="rejectCall"
                      className="text-sm font-medium text-foreground cursor-pointer"
                    >
                      {t('instanceSettings.advanced.rejectCall')}
                    </label>
                    <p className="text-xs text-muted-foreground">
                      {t('instanceSettings.advanced.rejectCallHelp')}
                    </p>
                  </div>
                  <input
                    id="rejectCall"
                    type="checkbox"
                    {...registerAdvanced("rejectCall")}
                    className="rounded border-input w-4 h-4"
                  />
                </div>

                <div className="flex items-center justify-between">
                  <div>
                    <label
                      htmlFor="readMessages"
                      className="text-sm font-medium text-foreground cursor-pointer"
                    >
                      {t('instanceSettings.advanced.readMessages')}
                    </label>
                    <p className="text-xs text-muted-foreground">
                      {t('instanceSettings.advanced.readMessagesHelp')}
                    </p>
                  </div>
                  <input
                    id="readMessages"
                    type="checkbox"
                    {...registerAdvanced("readMessages")}
                    className="rounded border-input w-4 h-4"
                  />
                </div>

                <div className="flex items-center justify-between">
                  <div>
                    <label
                      htmlFor="ignoreGroups"
                      className="text-sm font-medium text-foreground cursor-pointer"
                    >
                      {t('instanceSettings.advanced.ignoreGroups')}
                    </label>
                    <p className="text-xs text-muted-foreground">
                      {t('instanceSettings.advanced.ignoreGroupsHelp')}
                    </p>
                  </div>
                  <input
                    id="ignoreGroups"
                    type="checkbox"
                    {...registerAdvanced("ignoreGroups")}
                    className="rounded border-input w-4 h-4"
                  />
                </div>

                <div className="flex items-center justify-between">
                  <div>
                    <label
                      htmlFor="ignoreStatus"
                      className="text-sm font-medium text-foreground cursor-pointer"
                    >
                      {t('instanceSettings.advanced.ignoreStatus')}
                    </label>
                    <p className="text-xs text-muted-foreground">
                      {t('instanceSettings.advanced.ignoreStatusHelp')}
                    </p>
                  </div>
                  <input
                    id="ignoreStatus"
                    type="checkbox"
                    {...registerAdvanced("ignoreStatus")}
                    className="rounded border-input w-4 h-4"
                  />
                </div>

                <div className="flex justify-end">
                  <Button type="submit" disabled={saving || !behaviorDirty} className="gap-2">
                    <Save className="h-4 w-4" />
                    {behaviorBusy ? t('instanceSettings.action.saving') : t('instanceSettings.behavior.save')}
                  </Button>
                </div>
              </div>
            </section>
          </form>

          {/* Danger Zone Card */}
          <section id="danger" className="scroll-mt-16 rounded-lg border border-destructive/50 bg-destructive/10 p-6">
            <h2 className="text-lg font-semibold text-destructive mb-4">
              {t('instanceSettings.danger.title')}
            </h2>
            <div className="space-y-4">
              <div className="flex items-center justify-between">
                <div>
                  <h3 className="text-sm font-medium text-foreground">
                    {t('instanceSettings.danger.disconnectTitle')}
                  </h3>
                  <p className="text-xs text-muted-foreground">
                    {t('instanceSettings.danger.disconnectHelp')}
                  </p>
                </div>
                <Button
                  variant="destructive"
                  onClick={() => setPendingConfirm("disconnect")}
                  className="gap-2"
                >
                  <Power className="h-4 w-4" />
                  {t('instanceSettings.danger.disconnect')}
                </Button>
              </div>
              <div className="flex items-center justify-between">
                <div>
                  <h3 className="text-sm font-medium text-foreground">
                    {t('instanceSettings.danger.deleteTitle')}
                  </h3>
                  <p className="text-xs text-muted-foreground">
                    {t('instanceSettings.danger.deleteHelp')}
                  </p>
                </div>
                <Button
                  variant="destructive"
                  onClick={() => setPendingConfirm("delete")}
                  className="gap-2"
                >
                  <Trash2 className="h-4 w-4" />
                  {t('instanceSettings.danger.delete')}
                </Button>
              </div>
            </div>
          </section>
        </div>
      </div>

      <ConfirmDialog
        open={pendingConfirm === "disconnect"}
        destructive
        title={t('instanceSettings.danger.disconnectTitle')}
        description={t('instanceSettings.confirm.disconnect', { name: instance?.instanceName ?? '' })}
        confirmLabel={t('instanceSettings.danger.disconnect')}
        cancelLabel={t('common.cancel')}
        onCancel={() => setPendingConfirm(null)}
        onConfirm={() => {
          setPendingConfirm(null);
          void handleDisconnect();
        }}
      />
      <ConfirmDialog
        open={pendingConfirm === "delete"}
        destructive
        title={t('instanceSettings.danger.deleteTitle')}
        description={t('instanceSettings.confirm.delete', { name: instance?.instanceName ?? '' })}
        confirmLabel={t('instanceSettings.danger.delete')}
        cancelLabel={t('common.cancel')}
        onCancel={() => setPendingConfirm(null)}
        onConfirm={() => {
          setPendingConfirm(null);
          void handleDelete();
        }}
      />
    </div>
  );
}
