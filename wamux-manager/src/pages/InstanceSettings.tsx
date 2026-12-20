import { useEffect, useMemo, useState, useRef } from "react";
import { useParams, useNavigate } from "react-router-dom";
import { ArrowLeft, Save, Trash2, Power, Eye, EyeOff, Copy, Check, RefreshCw, Pencil, X, KeyRound, FileText } from "lucide-react";
import { Button, ConfirmDialog, Switch } from "@/components/ui";
import { InstanceSettingsSkeleton } from "@/components/base/PageSkeleton";
import { CloudSettingsCard } from "@/components/instances";
import InstanceLogs from "@/components/dashboard/InstanceLogs";
import EventToggles from "@/components/instances/settings/EventToggles";
import ProxySection from "@/components/instances/settings/ProxySection";
import StorageSection from "@/components/instances/settings/StorageSection";
import ChatwootSection from "@/components/instances/settings/ChatwootSection";
import TypebotSection from "@/components/instances/settings/TypebotSection";
import AISection from "@/components/instances/settings/AISection";
import SecuritySection from "@/components/instances/settings/SecuritySection";
import MediaRecoveryPanel from "@/components/instances/settings/MediaRecoveryPanel";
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
  webhookEnabled: z.boolean().optional(),
  webhookByEvents: z.boolean().optional(),
  webhookBase64: z.boolean().optional(),
  websocketEnabled: z.boolean().optional(),
  rabbitmqEnabled: z.boolean().optional(),
  natsEnabled: z.boolean().optional(),
  kafkaEnabled: z.boolean().optional(),
  sqsEnabled: z.boolean().optional(),
  sendDelayMs: z.number().int("instanceSettings.validation.pacingInvalid").min(0, "instanceSettings.validation.pacingInvalid").max(60000, "instanceSettings.validation.pacingInvalid").optional(),
  sendJitterMs: z.number().int("instanceSettings.validation.pacingInvalid").min(0, "instanceSettings.validation.pacingInvalid").max(60000, "instanceSettings.validation.pacingInvalid").optional(),
});

const advancedSchema = z.object({
  alwaysOnline: z.boolean().optional(),
  rejectCall: z.boolean().optional(),
  msgRejectCall: z.string().max(500).optional(),
  readMessages: z.boolean().optional(),
  ignoreGroups: z.boolean().optional(),
  ignoreStatus: z.boolean().optional(),
  readStatus: z.boolean().optional(),
  syncFullHistory: z.boolean().optional(),
});

type WebhookFormData = z.infer<typeof webhookSchema>;
type AdvancedFormData = z.infer<typeof advancedSchema>;
type ProducerKey = "websocket" | "rabbitmq" | "nats" | "kafka" | "sqs";
type ChannelKey = "webhook" | ProducerKey;
type ChannelEvents = Record<ChannelKey, string[]>;
type ProducerEnableField =
  | "websocketEnabled"
  | "rabbitmqEnabled"
  | "natsEnabled"
  | "kafkaEnabled"
  | "sqsEnabled";

const PRODUCERS: {
  key: ProducerKey;
  labelKey: string;
  helpKey: string;
  enableField: ProducerEnableField;
  inputId: string;
}[] = [
  {
    key: "websocket",
    labelKey: "instanceSettings.channels.websocket",
    helpKey: "instanceSettings.channels.websocketHelp",
    enableField: "websocketEnabled",
    inputId: "websocketEnable",
  },
  {
    key: "rabbitmq",
    labelKey: "instanceSettings.channels.rabbitmq",
    helpKey: "instanceSettings.channels.rabbitmqHelp",
    enableField: "rabbitmqEnabled",
    inputId: "rabbitmqEnable",
  },
  {
    key: "nats",
    labelKey: "instanceSettings.channels.nats",
    helpKey: "instanceSettings.channels.natsHelp",
    enableField: "natsEnabled",
    inputId: "natsEnable",
  },
  {
    key: "kafka",
    labelKey: "instanceSettings.channels.kafka",
    helpKey: "instanceSettings.channels.kafkaHelp",
    enableField: "kafkaEnabled",
    inputId: "kafkaEnable",
  },
  {
    key: "sqs",
    labelKey: "instanceSettings.channels.sqs",
    helpKey: "instanceSettings.channels.sqsHelp",
    enableField: "sqsEnabled",
    inputId: "sqsEnable",
  },
];

// Parse the events string ("MESSAGE,QRCODE,CONNECTION") into an array. Declared
// outside the component so the parse is a pure function of the string.
function parseEvents(events: string): string[] {
  return events
    .split(",")
    .map((e) => e.trim())
    .filter(Boolean);
}

function parseChannelEvents(value?: string): string[] {
  if (!value || value === "NONE") return [];
  return parseEvents(value);
}

function isChannelEnabled(value?: string): boolean {
  return value === "enabled" || value === "true" || value === "global";
}

// An empty per-channel field means "inherit the instance Events list" for
// backwards compatibility; NONE is the explicit empty selection.
function inheritedChannelEvents(value: string | undefined, fallback: string[]): string[] {
  if (value === undefined || value === "") return fallback;
  return parseChannelEvents(value);
}

function buildInitialChannelEvents(instance: Instance | null | undefined): ChannelEvents {
  const webhook = parseChannelEvents(instance?.events);
  return {
    webhook,
    websocket: inheritedChannelEvents(instance?.websocketEvents, webhook),
    rabbitmq: inheritedChannelEvents(instance?.rabbitmqEvents, webhook),
    nats: inheritedChannelEvents(instance?.natsEvents, webhook),
    kafka: inheritedChannelEvents(instance?.kafkaEvents, webhook),
    sqs: inheritedChannelEvents(instance?.sqsEvents, webhook),
  };
}

function initialWebhookFormValues(instance: Instance): WebhookFormData {
  return {
    webhookUrl: instance.webhook || "",
    // New/empty instances start with the toggle off; an existing URL comes on
    // unless it was explicitly disabled in the backend.
    webhookEnabled: Boolean(instance.webhook) && instance.webhookEnabled !== false,
    webhookByEvents: Boolean(instance.webhookByEvents),
    webhookBase64: instance.webhookBase64 ?? true,
    websocketEnabled: isChannelEnabled(instance.websocketEnable),
    rabbitmqEnabled: isChannelEnabled(instance.rabbitmqEnable),
    natsEnabled: isChannelEnabled(instance.natsEnable),
    kafkaEnabled: isChannelEnabled(instance.kafkaEnable),
    sqsEnabled: isChannelEnabled(instance.sqsEnable),
    sendDelayMs: instance.sendDelayMs ?? 0,
    sendJitterMs: instance.sendJitterMs ?? 0,
  };
}

const SECTIONS = [
  { id: "connection", labelKey: "instanceSettings.nav.connection" },
  { id: "webhooks", labelKey: "instanceSettings.nav.webhooks" },
  { id: "events", labelKey: "instanceSettings.nav.events" },
  { id: "proxy", labelKey: "instanceSettings.nav.proxy" },
  { id: "storage", labelKey: "instanceSettings.nav.storage" },
  { id: "chatwoot", labelKey: "instanceSettings.nav.chatwoot" },
  { id: "typebot", labelKey: "instanceSettings.nav.typebot" },
  { id: "ai", labelKey: "instanceSettings.nav.ai" },
  { id: "security", labelKey: "instanceSettings.nav.security" },
  { id: "behavior", labelKey: "instanceSettings.nav.behavior" },
  { id: "mediaRecovery", labelKey: "instanceSettings.nav.mediaRecovery" },
  { id: "logs", labelKey: "instanceSettings.nav.logs" },
  { id: "danger", labelKey: "instanceSettings.nav.danger" },
] as const;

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
  const [editedChannelEvents, setEditedChannelEvents] = useState<ChannelEvents | null>(null);
  const [activeProducer, setActiveProducer] = useState<ProducerKey>("websocket");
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
    formState: { errors: webhookErrors, isDirty: webhookFormAnyDirty, dirtyFields: webhookDirtyFields },
    reset: resetWebhook,
    watch: watchWebhook,
  } = useForm<WebhookFormData>({
    resolver: zodResolver(webhookSchema),
  });

  const {
    register: registerAdvanced,
    handleSubmit: handleSubmitAdvanced,
    formState: { isDirty: behaviorDirty },
    reset: resetAdvanced,
    watch: watchAdvanced,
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
    resetWebhook(initialWebhookFormValues(instance));

    // Populate advanced settings form
    resetAdvanced({
      alwaysOnline: instance.alwaysOnline || false,
      rejectCall: instance.rejectCall || false,
      msgRejectCall: instance.msgRejectCall || '',
      readMessages: instance.readMessages || false,
      ignoreGroups: instance.ignoreGroups || false,
      ignoreStatus: instance.ignoreStatus || false,
      readStatus: instance.readStatus || false,
      syncFullHistory: instance.syncFullHistory !== false,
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

  // Derive per-channel event switches from the instance; edits are kept in one
  // map so "unmark all" and per-channel independence work without fighting the
  // single form's default values.
  const initialChannelEvents = useMemo(
    () => buildInitialChannelEvents(instance),
    [instance]
  );
  const channelEvents = editedChannelEvents ?? initialChannelEvents;
  const updateChannelEvents = (channel: ChannelKey, next: string[]) => {
    setEditedChannelEvents((prev) => ({
      ...(prev ?? initialChannelEvents),
      [channel]: next,
    }));
  };

  const webhookChannelEventsDirty = !sameMembers(
    channelEvents.webhook,
    initialChannelEvents.webhook
  );
  const producerChannels = PRODUCERS.map((producer) => producer.key);
  const producerChannelEventsDirty = producerChannels.some(
    (key) => !sameMembers(channelEvents[key], initialChannelEvents[key])
  );
  const webhookFieldsDirty = Boolean(
    webhookDirtyFields.webhookUrl ||
      webhookDirtyFields.webhookEnabled ||
      webhookDirtyFields.webhookByEvents ||
      webhookDirtyFields.webhookBase64 ||
      webhookDirtyFields.sendDelayMs ||
      webhookDirtyFields.sendJitterMs
  );
  const producerFieldsDirty = Boolean(
    webhookDirtyFields.websocketEnabled ||
      webhookDirtyFields.rabbitmqEnabled ||
      webhookDirtyFields.natsEnabled ||
      webhookDirtyFields.kafkaEnabled ||
      webhookDirtyFields.sqsEnabled
  );
  const webhookDirty = webhookFieldsDirty || webhookChannelEventsDirty;
  const eventsDirty = producerFieldsDirty || producerChannelEventsDirty;
  const webhookFormDirty = webhookFormAnyDirty || webhookChannelEventsDirty || producerChannelEventsDirty;

  const onSubmitWebhook = async (data: WebhookFormData) => {
    if (!instance?.apikey || !instanceId) {
      toast.error(t('instanceSettings.toast.tokenNotFound'));
      return;
    }

    try {
      setSavingSection("webhook");
      const config = {
        webhookUrl: data.webhookUrl || "",
        webhookEnabled: Boolean(data.webhookEnabled),
        webhookByEvents: Boolean(data.webhookByEvents),
        webhookBase64: Boolean(data.webhookBase64),
        subscribe: channelEvents.webhook,
        rabbitmqEnable: data.rabbitmqEnabled ? "enabled" : "disabled",
        websocketEnable: data.websocketEnabled ? "enabled" : "disabled",
        natsEnable: data.natsEnabled ? "enabled" : "disabled",
        kafkaEnable: data.kafkaEnabled ? "enabled" : "disabled",
        sqsEnable: data.sqsEnabled ? "enabled" : "disabled",
        websocketEvents: channelEvents.websocket,
        rabbitmqEvents: channelEvents.rabbitmq,
        natsEvents: channelEvents.nats,
        kafkaEvents: channelEvents.kafka,
        sqsEvents: channelEvents.sqs,
        sendDelayMs: data.sendDelayMs ?? 0,
        sendJitterMs: data.sendJitterMs ?? 0,
      };

      await instancesApi.connectInstance(instance.apikey, config);
      resetWebhook({
        ...data,
        webhookUrl: data.webhookUrl || "",
        sendDelayMs: data.sendDelayMs ?? 0,
        sendJitterMs: data.sendJitterMs ?? 0,
      });
      setEditedChannelEvents(null);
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
        msgRejectCall: data.msgRejectCall || '',
        readMessages: Boolean(data.readMessages),
        ignoreGroups: Boolean(data.ignoreGroups),
        ignoreStatus: Boolean(data.ignoreStatus),
        readStatus: Boolean(data.readStatus),
        syncFullHistory: data.syncFullHistory !== false,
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

  const webhookBusy = savingSection === "webhook";
  const behaviorBusy = savingSection === "behavior";
  const saving = savingSection !== null;
  const unsavedLabel = t("instanceSettings.unsaved");
  const showSection = (id: string) => {
    setActiveSection(id);
    document.getElementById(id)?.scrollIntoView({ behavior: "smooth", block: "start" });
  };

  return (
    <div className="flex h-full min-h-0 flex-col lg:flex-row">
      {/* Desktop settings sidebar: uses the spare horizontal space instead of
          stacking a page header and a pinned nav above the form. */}
      <aside className="hidden w-56 shrink-0 flex-col border-r border-sidebar-border bg-sidebar/40 lg:flex">
        <div className="border-b border-sidebar-border p-4">
          <button
            type="button"
            onClick={() => navigate("/manager/instances")}
            title={t('instanceSettings.backToInstances')}
            className="mb-3 inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            {t('instanceSettings.backToInstances')}
          </button>
          <h1 className="text-lg font-bold leading-tight text-foreground">
            {t('instanceSettings.pageTitle')}
          </h1>
          <p
            className="mt-0.5 truncate text-xs text-muted-foreground"
            title={instance.instanceName}
          >
            {instance.instanceName}
          </p>
        </div>
        <nav
          aria-label={t("instanceSettings.nav.label")}
          className="min-h-0 flex-1 overflow-y-auto p-2"
        >
          <div className="space-y-0.5">
            {SECTIONS.map((section) => {
              const dirty =
                (section.id === "webhooks" && webhookDirty) ||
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
                    "flex w-full items-center justify-between gap-2 rounded-md px-3 py-2 text-left text-sm transition-colors",
                    active
                      ? "bg-primary/10 font-medium text-primary"
                      : "text-muted-foreground hover:bg-accent hover:text-foreground"
                  )}
                >
                  <span className="truncate">{t(section.labelKey)}</span>
                  {dirty && (
                    <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-amber-500" aria-hidden />
                  )}
                </button>
              );
            })}
          </div>
        </nav>
      </aside>

      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        {/* Compact mobile toolbar replaces the old big header + horizontal chips. */}
        <div className="flex items-center gap-2 border-b border-sidebar-border bg-background/95 px-3 py-2 lg:hidden">
          <Button
            variant="ghost"
            size="icon"
            onClick={() => navigate("/manager/instances")}
            title={t('instanceSettings.backToInstances')}
            aria-label={t('instanceSettings.backToInstances')}
            className="h-8 w-8 shrink-0"
          >
            <ArrowLeft className="h-4 w-4" />
          </Button>
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm font-semibold text-foreground">
              {t('instanceSettings.pageTitle')}
            </p>
            <p className="truncate text-[11px] text-muted-foreground">
              {instance.instanceName}
            </p>
          </div>
          <select
            aria-label={t('instanceSettings.nav.label')}
            value={activeSection}
            onChange={(event) => showSection(event.target.value)}
            className="max-w-[48vw] rounded-md border border-input bg-background px-2 py-1.5 text-xs font-medium text-foreground focus:outline-none focus:ring-2 focus:ring-ring"
          >
            {SECTIONS.map((section) => (
              <option key={section.id} value={section.id}>
                {t(section.labelKey)}
              </option>
            ))}
          </select>
        </div>

        {/* Content */}
        <div ref={scrollerRef} className="min-h-0 flex-1 overflow-y-auto">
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
            <section id="webhooks" className={sectionClass(webhookDirty)}>
              <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0">
                  <h2 className="flex items-center gap-2 text-lg font-semibold text-foreground">
                    {t('instanceSettings.webhook.title')}
                    {webhookDirty && <UnsavedMark label={unsavedLabel} />}
                  </h2>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {t('instanceSettings.webhook.description')}
                  </p>
                </div>
                <label
                  htmlFor="webhookEnabled"
                  className="flex cursor-pointer items-center gap-2 text-sm font-medium text-foreground"
                >
                  {t('instanceSettings.webhook.enabled')}
                  <Switch id="webhookEnabled" {...registerWebhook("webhookEnabled")} />
                </label>
              </div>
              <div className="space-y-4">
                <div>
                  <label
                    htmlFor="webhookUrl"
                    className="mb-1 block text-sm font-medium text-foreground"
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

                <div className="flex items-center justify-between gap-4 rounded-lg border border-input/60 bg-background/40 p-3">
                  <div className="min-w-0">
                    <label
                      htmlFor="webhookByEvents"
                      className="block cursor-pointer text-sm font-medium text-foreground"
                    >
                      {t('instanceSettings.webhook.byEvents')}
                    </label>
                    <p className="mt-0.5 text-xs text-muted-foreground">
                      {t('instanceSettings.webhook.byEventsHelp')}
                    </p>
                  </div>
                  <Switch id="webhookByEvents" {...registerWebhook("webhookByEvents")} />
                </div>

                <div className="flex items-center justify-between gap-4 rounded-lg border border-input/60 bg-background/40 p-3">
                  <div className="min-w-0">
                    <label
                      htmlFor="webhookBase64"
                      className="block cursor-pointer text-sm font-medium text-foreground"
                    >
                      {t('instanceSettings.webhook.base64')}
                    </label>
                    <p className="mt-0.5 text-xs text-muted-foreground">
                      {t('instanceSettings.webhook.base64Help')}
                    </p>
                  </div>
                  <Switch id="webhookBase64" {...registerWebhook("webhookBase64")} />
                </div>

                <div className="rounded-lg border border-input/60 bg-background/40 p-4">
                  <h3 className="mb-3 text-sm font-semibold text-foreground">
                    {t('instanceSettings.webhook.events')}
                  </h3>
                  <EventToggles
                    idPrefix="events-webhook"
                    events={channelEvents.webhook}
                    onChange={(next) => updateChannelEvents("webhook", next)}
                  />
                </div>

                <div>
                  <h3 className="mb-1 text-sm font-medium text-foreground">
                    {t('instanceSettings.webhook.pacingTitle')}
                  </h3>
                  <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                    <div>
                      <label
                        htmlFor="sendDelayMs"
                        className="mb-1 block text-sm font-medium text-foreground"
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
                        className="mb-1 block text-sm font-medium text-foreground"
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
                {t('instanceSettings.channels.title')}
                {eventsDirty && <UnsavedMark label={unsavedLabel} />}
              </h2>
              <p className="mb-4 text-xs text-muted-foreground">
                {t('instanceSettings.channels.description')}
              </p>
              <div className="space-y-4">
                <div
                  role="tablist"
                  aria-label={t('instanceSettings.channels.title')}
                  className="flex flex-wrap gap-1 rounded-lg border border-input/60 bg-background/40 p-1"
                >
                  {PRODUCERS.map((producer) => {
                    const enabled = Boolean(watchWebhook(producer.enableField));
                    const selected = activeProducer === producer.key;
                    const channelDirty =
                      Boolean(webhookDirtyFields[producer.enableField]) ||
                      !sameMembers(
                        channelEvents[producer.key],
                        initialChannelEvents[producer.key]
                      );
                    return (
                      <button
                        key={producer.key}
                        type="button"
                        role="tab"
                        id={`producer-tab-${producer.key}`}
                        aria-selected={selected}
                        aria-controls={`producer-panel-${producer.key}`}
                        onClick={() => setActiveProducer(producer.key)}
                        className={cn(
                          "inline-flex items-center gap-2 rounded-md px-3 py-1.5 text-sm transition-colors",
                          selected
                            ? "bg-primary/10 font-medium text-primary"
                            : "text-muted-foreground hover:bg-accent hover:text-foreground"
                        )}
                      >
                        <span
                          className={cn(
                            "h-1.5 w-1.5 rounded-full",
                            enabled ? "bg-green-500" : "bg-muted-foreground/40"
                          )}
                          aria-hidden="true"
                        />
                        {t(producer.labelKey)}
                        {channelDirty && (
                          <span
                            className="h-1.5 w-1.5 rounded-full bg-amber-500"
                            aria-hidden="true"
                          />
                        )}
                      </button>
                    );
                  })}
                </div>

                {PRODUCERS.filter((producer) => producer.key === activeProducer).map(
                  (producer) => (
                    <div
                      key={producer.key}
                      role="tabpanel"
                      id={`producer-panel-${producer.key}`}
                      aria-labelledby={`producer-tab-${producer.key}`}
                      className="space-y-4"
                    >
                      <div className="flex items-center justify-between gap-4 rounded-lg border border-input/60 bg-background/40 p-3">
                        <div className="min-w-0">
                          <label
                            htmlFor={producer.inputId}
                            className="block cursor-pointer text-sm font-medium text-foreground"
                          >
                            {t('instanceSettings.channels.enabled')} · {t(producer.labelKey)}
                          </label>
                          <p className="mt-0.5 text-xs text-muted-foreground">
                            {t(producer.helpKey)}
                          </p>
                        </div>
                        <Switch
                          id={producer.inputId}
                          {...registerWebhook(producer.enableField)}
                        />
                      </div>

                      <EventToggles
                        idPrefix={`events-${producer.key}`}
                        events={channelEvents[producer.key]}
                        onChange={(next) => updateChannelEvents(producer.key, next)}
                      />
                    </div>
                  )
                )}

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
          <AISection token={instance.apikey || ""} />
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
                  <Switch id="alwaysOnline" {...registerAdvanced("alwaysOnline")} />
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
                  <Switch id="rejectCall" {...registerAdvanced("rejectCall")} />
                </div>

                {Boolean(watchAdvanced("rejectCall")) && (
                  <div>
                    <label
                      htmlFor="msgRejectCall"
                      className="mb-1 block text-sm font-medium text-foreground"
                    >
                      {t('instanceSettings.advanced.msgRejectCall')}
                    </label>
                    <input
                      id="msgRejectCall"
                      type="text"
                      maxLength={500}
                      placeholder={t('instanceSettings.advanced.msgRejectCallPlaceholder')}
                      {...registerAdvanced("msgRejectCall")}
                      className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground placeholder:text-muted-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                    />
                    <p className="mt-1 text-xs text-muted-foreground">
                      {t('instanceSettings.advanced.msgRejectCallHelp')}
                    </p>
                  </div>
                )}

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
                  <Switch id="readMessages" {...registerAdvanced("readMessages")} />
                </div>

                <div className="flex items-center justify-between">
                  <div>
                    <label
                      htmlFor="readStatus"
                      className="text-sm font-medium text-foreground cursor-pointer"
                    >
                      {t('instanceSettings.advanced.readStatus')}
                    </label>
                    <p className="text-xs text-muted-foreground">
                      {t('instanceSettings.advanced.readStatusHelp')}
                    </p>
                  </div>
                  <Switch id="readStatus" {...registerAdvanced("readStatus")} />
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
                  <Switch id="ignoreGroups" {...registerAdvanced("ignoreGroups")} />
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
                  <Switch id="ignoreStatus" {...registerAdvanced("ignoreStatus")} />
                </div>

                <div className="flex items-center justify-between">
                  <div>
                    <label
                      htmlFor="syncFullHistory"
                      className="text-sm font-medium text-foreground cursor-pointer"
                    >
                      {t('instanceSettings.advanced.syncFullHistory')}
                    </label>
                    <p className="text-xs text-muted-foreground">
                      {t('instanceSettings.advanced.syncFullHistoryHelp')}
                    </p>
                  </div>
                  <Switch id="syncFullHistory" {...registerAdvanced("syncFullHistory")} />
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

          {/* Media recovery + background history-sync diagnostics */}
          <MediaRecoveryPanel token={instance.apikey || ""} instanceId={instance.id} />

          {/* Instance Logs */}
          <section id="logs" className={sectionClass(false)}>
            <h2 className="mb-1 flex items-center gap-2 text-lg font-semibold text-foreground">
              <FileText className="h-5 w-5" />
              {t("instanceSettings.logs.title")}
            </h2>
            <p className="mb-4 text-xs text-muted-foreground">
              {t("instanceSettings.logs.description")}
            </p>
            <InstanceLogs
              instanceId={instance.id}
              instanceName={instance.instanceName}
              embedded
            />
          </section>

          {/* Danger Zone Card */}
          <section id="danger" className="scroll-mt-4 rounded-lg border border-destructive/50 bg-destructive/10 p-6">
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
