// GENERATED from docs/swagger.json by scripts/gen-types.mjs — do not edit by hand.
// Regenerate with: bun run gen:types   (fails CI freshness when stale: bun run check:types)

export interface AiagentModelAIConfigRequest {
  apiKey?: string;
  baseUrl?: string;
  contextMessages?: number;
  enabled?: boolean;
  ignoreGroups?: boolean;
  maxTokens?: number;
  model?: string;
  name?: string;
  provider?: string;
  systemPrompt?: string;
  temperature?: number;
  timeoutMs?: number;
}

export interface AiagentModelAIConfigResponse {
  apiKeyConfigured?: boolean;
  baseUrl?: string;
  contextMessages?: number;
  createdAt?: string;
  enabled?: boolean;
  id?: string;
  ignoreGroups?: boolean;
  instanceId?: string;
  maxTokens?: number;
  model?: string;
  name?: string;
  provider?: string;
  systemPrompt?: string;
  temperature?: number;
  timeoutMs?: number;
  updatedAt?: string;
}

export interface AiagentModelAISession {
  conversationId?: string;
  createdAt?: string;
  history?: string;
  id?: string;
  instanceId?: string;
  remoteJid?: string;
  updatedAt?: string;
}

export interface AuditEntry {
  action?: string;
  actor?: string;
  createdAt?: string;
  detail?: string;
  id?: string;
  target?: string;
}

export interface CallRecordingInfo {
  audioBytes?: number;
  audioFile?: string;
  callId?: string;
  durationSeconds?: number;
  endedAt?: string;
  id?: string;
  instanceId?: string;
  startedAt?: string;
  videoBytes?: number;
  videoFile?: string;
}

export interface CallServiceCallIDStruct {
  callId?: string;
}

export interface CallServiceCallInfo {
  callId?: string;
  group?: boolean;
  groupId?: string;
  incoming?: boolean;
  peer?: string;
  startedAt?: string;
  state?: string;
  video?: boolean;
}

export interface CallServiceGroupCallActionStruct {
  callId?: string;
  raised?: boolean;
  target?: string;
}

export interface CallServiceGroupParticipantInfo {
  handRaised?: boolean;
  jid?: string;
  pn?: string;
  state?: string;
}

export interface CallServiceGroupStateInfo {
  callId?: string;
  participants?: Array<CallServiceGroupParticipantInfo>;
  rekeyRequested?: boolean;
  transactionId?: number;
}

export interface CallServiceRejectCallStruct {
  callCreator?: TypesJID;
  callId?: string;
}

export interface CallServiceStartCallStruct {
  number?: string;
  video?: boolean;
}

export interface CallServiceStartGroupCallStruct {
  groupId?: string;
  targets?: Array<string>;
  video?: boolean;
}

export interface ChatServiceBodyStruct {
  chat?: string;
}

export interface ChatServiceEphemeralStruct {
  chat?: string;
  /** Expiration is the disappearing-messages timer in SECONDS (0 disables it). Official clients use 0, 86400 (24h), 604800 (7d) or 7776000 (90d). */
  expiration?: number;
}

export interface ChatServiceHistorySyncJob {
  attempts?: number;
  chat?: string;
  completed_at?: string;
  count?: number;
  created_at?: string;
  error?: string;
  instance_id?: string;
  job_id?: string;
  messages?: number;
  next_attempt_at?: string;
  sent_at?: string;
  started_at?: string;
  status?: string;
  updated_at?: string;
}

export interface ChatServiceHistorySyncRequestStruct {
  chat?: string;
  count?: number;
  messageInfo?: TypesMessageInfo;
  timestamp?: number;
}

export interface ChatServiceLidMappingResult {
  /** Keys are the exact values the caller sent; null means no mapping. */
  lids?: Record<string, string>;
  pns?: Record<string, string>;
}

export interface ChatServiceLidMappingStruct {
  lids?: Array<string>;
  pns?: Array<string>;
}

export interface ChatwootModelChatwootSession {
  configId?: string;
  contactId?: number;
  conversationId?: number;
  createdAt?: string;
  id?: string;
  instanceId?: string;
  pushName?: string;
  remoteJid?: string;
  updatedAt?: string;
}

export interface ChatwootModelConfigRequest {
  accountId?: number;
  baseUrl?: string;
  conversationPending?: boolean;
  enabled?: boolean;
  ignoreJids?: string;
  inboxId?: number;
  markAsReadOnPhoneReply?: boolean;
  reopenConversation?: boolean;
  signDelimiter?: string;
  signMessages?: boolean;
  token?: string;
  webhookSecret?: string;
}

export interface ChatwootModelConfigResponse {
  accountId?: number;
  baseUrl?: string;
  conversationPending?: boolean;
  createdAt?: string;
  enabled?: boolean;
  id?: string;
  ignoreJids?: string;
  inboxId?: number;
  instanceId?: string;
  markAsReadOnPhoneReply?: boolean;
  reopenConversation?: boolean;
  signDelimiter?: string;
  signMessages?: boolean;
  tokenConfigured?: boolean;
  updatedAt?: string;
  webhookSecretConfigured?: boolean;
}

export interface CloudBusinessProfile {
  about?: string;
  address?: string;
  description?: string;
  email?: string;
  profilePictureUrl?: string;
  vertical?: string;
  websites?: Array<string>;
}

export interface CloudCredentialsInput {
  accessToken?: string;
  appId?: string;
  businessId?: string;
  displayPhoneNumber?: string;
  enforceWindow?: boolean;
  phoneNumberId?: string;
  tokenExpiresAt?: string;
  wabaId?: string;
}

export interface CloudEmbeddedOptions {
  /** Coexistence onboards a number already in use with the WhatsApp Business app, keeping the app working next to the API. */
  coexistence?: boolean;
}

export interface CloudTemplateInput {
  category?: string;
  components?: unknown;
  language?: string;
  name?: string;
}

export interface CommunityServiceAddParticipantStruct {
  communityJid?: string;
  groupJid?: Array<string>;
}

export interface CommunityServiceCreateCommunityStruct {
  communityName?: string;
}

export interface DocmodelsAsyncJob {
  attempts?: number;
  createdAt?: string;
  error?: string;
  jobId?: string;
  kind?: string;
  messageId?: string;
  nextAttemptAt?: string;
  status?: string;
  updatedAt?: string;
}

export interface DocmodelsAvatar {
  direct_path?: string;
  hash?: string;
  id?: string;
  type?: string;
  url?: string;
}

export interface DocmodelsAvatarBatchResult {
  error?: string;
  id?: string;
  jid?: string;
  type?: string;
  url?: string;
}

export interface DocmodelsBlocklist {
  DHash?: string;
  JIDs?: Array<string>;
}

export interface DocmodelsChatActionResult {
  timestamp?: string;
}

export interface DocmodelsCheckUser {
  IsInWhatsapp?: boolean;
  JID?: string;
  LID?: unknown;
  Query?: string;
  RemoteJID?: string;
  VerifiedName?: string;
}

export interface DocmodelsCheckUserCollection {
  Users?: Array<DocmodelsCheckUser>;
}

export interface DocmodelsCloudAction {
  action?: string;
  extra?: Record<string, unknown>;
}

export interface DocmodelsCloudApp {
  appId?: string;
  appSecret?: string;
  graphVersion?: string;
  verifyToken?: string;
}

export interface DocmodelsCloudCatalog {
  name?: string;
}

export interface DocmodelsCloudCoexistenceSync {
  /** contacts and/or history; both when omitted. */
  types?: Array<string>;
}

export interface DocmodelsCloudData {
  data?: unknown;
}

export interface DocmodelsCloudEmbeddedSelect {
  phoneNumberId?: string;
  state?: string;
  wabaId?: string;
}

export interface DocmodelsCloudFlowSend {
  body?: string;
  flowAction?: string;
  flowActionPayload?: unknown;
  flowCta?: string;
  flowMessageVersion?: string;
  flowToken?: string;
  footer?: string;
  header?: string;
  number?: string;
  recipient?: string;
  recipientType?: string;
}

export interface DocmodelsCloudGroupCreate {
  description?: string;
  participants?: Array<string>;
  subject?: string;
}

export interface DocmodelsCloudImage {
  image?: string;
}

export interface DocmodelsCloudMarkRead {
  messageId?: string;
  /** Also shows "typing..." to the user until the next message (up to 25 s). */
  typing?: boolean;
}

export interface DocmodelsCloudParticipants {
  participants?: Array<string>;
}

export interface DocmodelsCloudPin {
  pin?: string;
}

export interface DocmodelsCloudReconcile {
  newBsuid?: string;
  oldBsuid?: string;
  parentBsuid?: string;
  waId?: string;
}

export interface DocmodelsCloudRequestCode {
  language?: string;
  method?: "SMS" | "VOICE";
}

export interface DocmodelsCloudSend {
  recipient?: string;
  waId?: string;
  wamid?: string;
}

export interface DocmodelsCloudVerifyCode {
  code?: string;
}

export interface DocmodelsCommunity {
  JID?: string;
  Name?: string;
}

export interface DocmodelsCommunityMutation {
  JID?: string;
  Participants?: Array<{
    Error?: number;
    JID?: string;
  }>;
}

export interface DocmodelsConnectionStatus {
  Connected?: boolean;
  LoggedIn?: boolean;
  Name?: string;
  channel?: string;
}

export interface DocmodelsContact {
  BusinessName?: string;
  FirstName?: string;
  Found?: boolean;
  FullName?: string;
  Jid?: string;
  PushName?: string;
}

export interface DocmodelsDownloadMedia {
  base64?: string;
}

export interface DocmodelsEnvelope {
  data?: unknown;
  message?: string;
}

export interface DocmodelsErrorResponse {
  error?: string;
}

export interface DocmodelsGroup {
  AddressingMode?: string;
  AnnounceVersionID?: string;
  CreatorCountryCode?: string;
  DefaultMembershipApprovalMode?: string;
  DisappearingTimer?: number;
  GroupCreated?: string;
  IsAnnounce?: boolean;
  IsDefaultSubGroup?: boolean;
  IsEphemeral?: boolean;
  IsIncognito?: boolean;
  IsJoinApprovalRequired?: boolean;
  IsLocked?: boolean;
  IsParent?: boolean;
  JID?: string;
  LinkedParentJID?: string;
  MemberAddMode?: string;
  Name?: string;
  NameSetAt?: string;
  NameSetBy?: string;
  NameSetByPN?: string;
  OwnerJID?: string;
  OwnerPN?: string;
  ParticipantCount?: number;
  ParticipantVersionID?: string;
  Participants?: Array<DocmodelsGroupParticipant>;
  Suspended?: boolean;
  Topic?: string;
  TopicDeleted?: boolean;
  TopicID?: string;
  TopicSetAt?: string;
  TopicSetBy?: string;
  TopicSetByPN?: string;
}

export interface DocmodelsGroupCreateResult {
  added?: Array<string>;
  failed?: Array<string>;
  jid?: string;
  name?: string;
  owner?: string;
}

export interface DocmodelsGroupParticipant {
  AddRequest?: unknown;
  DisplayName?: string;
  Error?: number;
  IsAdmin?: boolean;
  IsSuperAdmin?: boolean;
  JID?: string;
  LID?: string;
  PhoneNumber?: string;
}

export interface DocmodelsHistorySyncResult {
  ID?: string;
  Timestamp?: string;
}

export interface DocmodelsInstance {
  alwaysOnline?: boolean;
  client_name?: string;
  connected?: boolean;
  createdAt?: string;
  disconnect_reason?: string;
  events?: string;
  expiration?: number;
  id?: string;
  ignoreGroups?: boolean;
  ignoreStatus?: boolean;
  integration?: string;
  jid?: string;
  kafkaEnable?: string;
  msgRejectCall?: string;
  name?: string;
  natsEnable?: string;
  os_name?: string;
  proxy?: string;
  qrcode?: string;
  rabbitmqEnable?: string;
  readMessages?: boolean;
  rejectCall?: boolean;
  sendDelayMs?: number;
  sendJitterMs?: number;
  token?: string;
  webhook?: string;
  websocketEnable?: string;
}

export interface DocmodelsInstanceOverview {
  chatsCount?: number;
  connected?: boolean;
  contactsCount?: number;
  messagesCount?: number;
  platform?: string;
  profileName?: string;
  profilePicUrl?: string;
}

export interface DocmodelsLabel {
  color?: number;
  deleted?: boolean;
  id?: string;
  /** IsActive is false for built-in lists the user turned off. */
  isActive?: boolean;
  name?: string;
  predefinedId?: string;
  /** Type is WhatsApp's label/list type (5 CUSTOM, 4 PREDEFINED, 16 LEAD, 0 NONE, 1 UNREAD, 2 GROUPS, 3 FAVORITES...). */
  type?: number;
}

export interface DocmodelsLimits {
  newChatCapping?: DocmodelsNewChatCapping;
  reachoutTimelock?: DocmodelsReachoutTimelock;
}

export interface DocmodelsLogEntry {
  instance_id?: string;
  level?: string;
  message?: string;
  timestamp?: string;
}

export interface DocmodelsMessageActionResult {
  timestamp?: string;
}

export interface DocmodelsMessageBody {
  conversation?: string;
}

export interface DocmodelsMessageInfo {
  Chat?: string;
  ID?: string;
  IsFromMe?: boolean;
  IsGroup?: boolean;
  Sender?: string;
  Timestamp?: string;
}

export interface DocmodelsMessageMutationResult {
  messageId?: string;
  timestamp?: string;
}

export interface DocmodelsMessageSend {
  Info?: DocmodelsMessageInfo;
  Message?: DocmodelsMessageBody;
  channel?: string;
  cloud?: DocmodelsCloudSend;
}

export interface DocmodelsMessageStats {
  byDay?: Array<{
    count?: number;
    key?: string;
  }>;
  byStatus?: Array<{
    count?: number;
    key?: string;
  }>;
  topSources?: Array<{
    count?: number;
    key?: string;
    name?: string;
    phone?: string;
  }>;
  total?: number;
}

export interface DocmodelsMessageStatus {
  result?: DocmodelsMessageStatusRow;
  timestamp?: string;
}

export interface DocmodelsMessageStatusRow {
  id?: string;
  instance_id?: string;
  message_id?: string;
  source?: string;
  status?: string;
  timestamp?: string;
}

export interface DocmodelsNewChatCapping {
  cappingStatus?: string;
  cycleEnds?: number;
  totalQuota?: number;
  usedQuota?: number;
}

export interface DocmodelsNewsletter {
  id?: string;
  state?: DocmodelsNewsletterState;
  thread_metadata?: DocmodelsNewsletterThreadMetadata;
  viewer_metadata?: DocmodelsNewsletterViewerMetadata;
}

export interface DocmodelsNewsletterMedia {
  direct_path?: string;
  hash?: unknown;
  id?: string;
  type?: string;
  url?: string;
}

export interface DocmodelsNewsletterMessage {
  id?: string;
  message?: {
    conversation?: string;
  };
  serverId?: number;
  timestamp?: string;
}

export interface DocmodelsNewsletterSettings {
  reaction_codes?: {
    value?: string;
  };
}

export interface DocmodelsNewsletterState {
  type?: string;
}

export interface DocmodelsNewsletterTextField {
  id?: string;
  text?: string;
  update_time?: string;
}

export interface DocmodelsNewsletterThreadMetadata {
  creation_time?: string;
  description?: DocmodelsNewsletterTextField;
  invite?: string;
  name?: DocmodelsNewsletterTextField;
  picture?: DocmodelsNewsletterMedia;
  preview?: DocmodelsNewsletterMedia;
  settings?: DocmodelsNewsletterSettings;
  subscribers_count?: string;
  verification?: string;
}

export interface DocmodelsNewsletterViewerMetadata {
  mute?: string;
  role?: string;
}

export interface DocmodelsPairResult {
  pairingCode?: string;
}

export interface DocmodelsPasskeyCeremony {
  code?: string;
  error?: string;
  publicKey?: unknown;
  skipHandoffUX?: boolean;
  stage?: string;
}

export interface DocmodelsPasskeyOK {
  ok?: boolean;
}

export interface DocmodelsPrivacy {
  CallAdd?: string;
  Defense?: string;
  GroupAdd?: string;
  LastSeen?: string;
  Messages?: string;
  Online?: string;
  Profile?: string;
  ReadReceipts?: string;
  Status?: string;
  Stickers?: string;
}

export interface DocmodelsProfileName {
  name?: string;
}

export interface DocmodelsProfilePicture {
  image?: string;
}

export interface DocmodelsProfileStatus {
  status?: string;
}

export interface DocmodelsProxyGet {
  hasPassword?: boolean;
  host?: string;
  port?: string;
  protocol?: string;
  username?: string;
}

export interface DocmodelsProxySet {
  hasAuth?: boolean;
  host?: string;
  port?: string;
  protocol?: string;
}

export interface DocmodelsQRCode {
  connected?: boolean;
  /** Paired/Connected are set when the instance already has a WhatsApp session. No QR is issued in that case; the manager should wait for Connected. */
  paired?: boolean;
  qrcode?: string;
}

export interface DocmodelsReachoutTimelock {
  enforcementType?: string;
  isActive?: boolean;
  timeEnforcementEnds?: number;
}

export interface DocmodelsResolveLid {
  jid?: string;
  lid?: string;
  phoneNumber?: string;
}

export interface DocmodelsRootInfo {
  clientName?: string;
  documentation?: string;
  error?: string;
  manager?: string;
  message?: string;
  status?: number;
  version?: string;
  whatsappWebVersion?: string;
}

export interface DocmodelsServerOK {
  status?: string;
}

export interface DocmodelsServerStats {
  messages?: DocmodelsMessageStats;
  storage?: DocmodelsStorageStats;
  system?: DocmodelsSystemStats;
}

export interface DocmodelsStorageStats {
  dataDir?: string;
  dataFiles?: number;
  dataUsedMB?: number;
  dbMessagesMB?: number;
  dbTotalMB?: number;
  diskAvailableMB?: number;
  diskPath?: string;
  diskTotalMB?: number;
  diskUsedMB?: number;
  diskUsedPct?: number;
  mediaEnabled?: boolean;
}

export interface DocmodelsSystemStats {
  goVersion?: string;
  goroutines?: number;
  heapInuseMB?: number;
  hostMemAvailableMB?: number;
  hostMemTotalMB?: number;
  hostMemUsedPct?: number;
  loadAvg1?: number;
  loadAvg15?: number;
  loadAvg5?: number;
  memAllocMB?: number;
  memSysMB?: number;
  numCpu?: number;
  numGC?: number;
  uptimeSeconds?: number;
  version?: string;
}

export interface DocmodelsTranscription {
  text?: string;
}

export interface DocmodelsTypebotStatusChange {
  remoteJid?: string;
  status?: string;
  success?: boolean;
}

export interface DocmodelsTypebotSuccess {
  success?: boolean;
}

export interface DocmodelsUserCollection {
  Users?: Record<string, DocmodelsUserInfo>;
}

export interface DocmodelsUserInfo {
  Devices?: Array<string>;
  LID?: string;
  PictureID?: string;
  PictureURL?: string;
  Status?: string;
  VerifiedName?: unknown;
}

export interface GroupServiceAddParticipantStruct {
  action?: WhatsmeowParticipantChange;
  /** AutoInvite, for action=add only, sends a private group invite to participants whose direct add was blocked and returned an invite code. Defaults to true; send false to keep only the failed add result. */
  autoInvite?: boolean;
  groupJid?: TypesJID;
  participants?: Array<string>;
}

export interface GroupServiceCreateGroupStruct {
  groupName?: string;
  participants?: Array<string>;
}

export interface GroupServiceGetGroupInfoStruct {
  groupJid?: string;
}

export interface GroupServiceGetGroupInviteLinkStruct {
  groupJid?: string;
  reset?: boolean;
}

export interface GroupServiceGetGroupRequestParticipantsStruct {
  groupJid?: string;
}

export interface GroupServiceGroupParticipantTag {
  id?: string;
  phoneNumber?: string;
  tag?: string;
  timestamp?: number;
}

export interface GroupServiceJoinGroupStruct {
  code?: string;
}

export interface GroupServiceLeaveGroupStruct {
  groupJid?: TypesJID;
}

export interface GroupServiceMemberShareHistoryMode {
  membersCanShareHistory?: boolean;
}

export interface GroupServiceSetGroupDescriptionStruct {
  description?: string;
  groupJid?: string;
}

export interface GroupServiceSetGroupMemberTagStruct {
  groupJid?: string;
  tag?: string;
}

export interface GroupServiceSetGroupNameStruct {
  groupJid?: string;
  name?: string;
}

export interface GroupServiceSetGroupPhotoStruct {
  groupJid?: string;
  image?: string;
}

export interface GroupServiceSetMemberShareHistoryModeStruct {
  groupJid?: string;
  membersCanShareHistory?: boolean;
}

export interface GroupServiceUpdateGroupRequestParticipantsStruct {
  /** approve, reject */
  action?: string;
  groupJid?: string;
  participants?: Array<string>;
}

export interface GroupServiceUpdateGroupSettingsStruct {
  /** announcement, not_announcement, locked, unlocked */
  action?: string;
  groupJid?: string;
}

export interface InstanceModelAdvancedSettings {
  alwaysOnline?: boolean;
  ignoreGroups?: boolean;
  ignoreStatus?: boolean;
  msgRejectCall?: string;
  readMessages?: boolean;
  readStatus?: boolean;
  rejectCall?: boolean;
  syncFullHistory?: boolean;
}

export interface InstanceServiceConnectStruct {
  immediate?: boolean;
  kafkaEnable?: string;
  kafkaEvents?: Array<string>;
  natsEnable?: string;
  natsEvents?: Array<string>;
  phone?: string;
  rabbitmqEnable?: string;
  rabbitmqEvents?: Array<string>;
  sendDelayMs?: number;
  sendJitterMs?: number;
  sqsEnable?: string;
  sqsEvents?: Array<string>;
  subscribe?: Array<string>;
  webhookBase64?: boolean;
  webhookByEvents?: boolean;
  webhookEnabled?: boolean;
  /** WebhookUrl is a pointer so an explicit "" clears the webhook while an omitted field leaves the current value untouched. "disabled" also disables delivery (see the dispatch check in the whatsmeow servi */
  webhookUrl?: string;
  websocketEnable?: string;
  /** Per-channel event lists. Pointer so omitted leaves the stored channel list untouched, while an explicit [] clears it (stored as NONE). */
  websocketEvents?: Array<string>;
}

export interface InstanceServiceCreateStruct {
  advancedSettings?: InstanceModelAdvancedSettings;
  cloud?: CloudCredentialsInput;
  instanceId?: string;
  integration?: string;
  kafkaEnable?: string;
  name?: string;
  proxy?: InstanceServiceProxyConfig;
  sendDelayMs?: number;
  sendJitterMs?: number;
  sqsEnable?: string;
  token?: string;
  /** WebSocketEnable publishes the instance's events to /ws: "enabled" or "disabled". */
  websocketEnable?: string;
}

export interface InstanceServiceForceReconnectStruct {
  number?: string;
}

export interface InstanceServiceHmacConfigStatus {
  /** Configured is true when the instance has its own signing key. */
  configured?: boolean;
  /** GlobalFallback is true when a process-global key would be used instead. */
  globalFallback?: boolean;
}

export interface InstanceServicePairStruct {
  phone?: string;
  subscribe?: Array<string>;
}

export interface InstanceServiceProxyConfig {
  host?: string;
  password?: string;
  /** PasswordEnc is the encrypted password form used by pool-assigned instances so the pool credential is not persisted in plaintext. It is decrypted into Password before the proxy is used. */
  password_enc?: string;
  port?: string;
  protocol?: string;
  username?: string;
}

export interface InstanceServiceProxyTestResult {
  /** Anonymous is true when IP differs from ServerIP — the point of a proxy. */
  anonymous?: boolean;
  error?: string;
  /** IP is the address the outside world sees when this proxy is used. */
  ip?: string;
  latencyMs?: number;
  ok?: boolean;
  protocol?: string;
  /** ServerIP is what the outside world sees without the proxy, so the caller can tell a working proxy from one that silently passes traffic through. */
  serverIp?: string;
  /** WhatsAppReachable reports whether web.whatsapp.com answered through the proxy. A proxy can reach the open internet and still be blocked by WhatsApp, and that distinction is the useful one here. */
  whatsappReachable?: boolean;
}

export interface InstanceServiceRenameStruct {
  name?: string;
}

export interface InstanceServiceS3ConfigStruct {
  accessKey?: string;
  bucket?: string;
  enabled?: boolean;
  endpoint?: string;
  mediaDelivery?: string;
  pathStyle?: boolean;
  publicUrl?: string;
  region?: string;
  secretKey?: string;
}

export interface InstanceServiceSetProxyStruct {
  host: string;
  password?: string;
  port: string;
  protocol?: string;
  username?: string;
}

export interface LabelServiceChatLabelStruct {
  jid?: string;
  labelId?: string;
}

export interface LabelServiceEditLabelStruct {
  color?: number;
  deleted?: boolean;
  /** IsActive optionally enables/disables a built-in list. */
  isActive?: boolean;
  labelId?: string;
  name?: string;
  /** Type optionally sets the WhatsApp list/label type (0..17, e.g. 5 CUSTOM). */
  type?: number;
}

export interface LabelServiceMessageLabelStruct {
  jid?: string;
  labelId?: string;
  messageId?: string;
}

export interface MessageModelMessage {
  /** AlbumID is the WhatsApp album container id; AlbumIndex is the item's position. Both are empty/zero for non-album messages. */
  album_id?: string;
  album_index?: number;
  /** AudioMediaUrl/AudioMimetype point at the clip embedded in a sticker-with-sound message, stored separately from the sticker image. */
  audio_media_url?: string;
  audio_mimetype?: string;
  /** Channel is "baileys" for the existing WhatsApp Web path and "cloud" for the official Cloud API. Existing rows default to baileys. */
  channel?: string;
  /** ChatJid is the conversation (peer for a direct chat, the group JID for a group). SenderJid is the author of the message. Both are canonical, non-device JIDs, so they join with the history endpoint's ` */
  chat_jid?: string;
  /** ContactID is the Cloud BSUID-first identity key. It is empty for Baileys. */
  contact_id?: string;
  /** FileName and FileSize describe an attachment as WhatsApp reports it, so they are known even when the file itself was not stored. */
  file_name?: string;
  file_size?: number;
  file_thumbnail?: Array<number>;
  id?: string;
  instance_id?: string;
  is_forwarded?: boolean;
  is_from_me?: boolean;
  media_mimetype?: string;
  /** MediaState is computed on read (not persisted): stored, recoverable, needs_history_sync or unavailable. It lets the manager filter the media gallery without exposing the media descriptor itself. */
  media_state?: string;
  media_url?: string;
  /** A WhatsApp message id is only unique per account: two instances on this server in the same conversation receive the same id, each with its own view of the message (direction, chat, status). Uniqueness */
  message_id?: string;
  /** MessageType is the coarse type (text/image/video/...). TextContent holds the body or caption. MediaUrl/MediaMimetype are set when the media was stored (e.g. MinIO). QuotedMessageID references a replie */
  message_type?: string;
  /** PageCount and FileThumbnail come with the message, so a document can show its length and a preview without its file being downloaded. */
  page_count?: number;
  quoted_message_id?: string;
  recipient_user_id?: string;
  referral?: Array<number>;
  sender_jid?: string;
  sender_user_id?: string;
  source?: string;
  status?: string;
  text_content?: string;
  /** Timestamp is "YYYY-MM-DD HH:MM:SS" text, so it sorts and compares lexicographically. The index is what lets the retention job find the rows to delete with a range scan instead of a full table scan per */
  timestamp?: string;
}

export interface MessageServiceChatPresenceStruct {
  /** Delay, in milliseconds, keeps the "composing"/"recording" indicator alive for the given duration (re-sending it periodically) and then sends "paused". Only applies when State is "composing". 0 = singl */
  delay?: number;
  isAudio?: boolean;
  number?: string;
  state?: string;
}

export interface MessageServiceChatReadStruct {
  chat?: string;
  timestamp?: string;
}

export interface MessageServiceContactInfoResult {
  chat_jid?: string;
  jid?: string;
  name?: string;
  number?: string;
  phone?: string;
}

export interface MessageServiceDownloadMediaStruct {
  /** Audio, on a sticker-with-sound message, downloads the embedded clip instead of the sticker image. */
  audio?: boolean;
  chat?: string;
  fromMe?: boolean;
  /** Optional message context. When the media is gone (403/404/410) and this is provided, the server asks the sender's phone to re-upload it (media retry) and the next request with the same `id` returns th */
  id?: string;
  isGroup?: boolean;
  message?: WaE2EMessage;
  participant?: string;
}

export interface MessageServiceEditMessageStruct {
  chat?: string;
  message?: string;
  messageId?: string;
}

export interface MessageServiceHistoryCapabilities {
  contractVersion?: string;
  maxPageSize?: number;
  ordering?: Array<string>;
  pagination?: string;
}

export interface MessageServiceHistoryContextResult {
  has_newer?: boolean;
  has_older?: boolean;
  messages?: Array<MessageModelMessage>;
  target_message_id?: string;
}

export interface MessageServiceHistoryCursor {
  before?: string;
  before_id?: string;
}

export interface MessageServiceHistoryPage {
  contract_version?: string;
  has_more?: boolean;
  messages?: Array<MessageModelMessage>;
  next_cursor?: MessageServiceHistoryCursor;
}

export interface MessageServiceMarkPlayedStruct {
  id?: Array<string>;
  number?: string;
}

export interface MessageServiceMarkReadStruct {
  id?: Array<string>;
  number?: string;
}

export interface MessageServiceMediaAuditChatState {
  chat_jid?: string;
  error?: string;
  errors?: number;
  job_id?: string;
  needs_history_sync?: number;
  pending?: number;
  processed?: number;
  recoverable?: number;
  recovered?: number;
  status?: string;
  total?: number;
  unavailable?: number;
  unavailable_result?: number;
}

export interface MessageServiceMediaAuditRequestStruct {
  chat?: string;
  limit?: number;
  recover?: boolean;
}

export interface MessageServiceMediaAuditState {
  chats?: Array<MessageServiceMediaAuditChatState>;
  current_chat?: string;
  error?: string;
  errors?: number;
  finished_at?: string;
  job_id?: string;
  limit?: number;
  pending?: number;
  processed?: number;
  recover?: boolean;
  recovered?: number;
  started_at?: string;
  status?: string;
  totals?: MessageServiceMediaAuditTotals;
  truncated?: boolean;
  unavailable?: number;
  updated_at?: string;
}

export interface MessageServiceMediaAuditTotals {
  chats?: number;
  needs_history_sync?: number;
  recoverable?: number;
  total?: number;
  unavailable?: number;
}

export interface MessageServiceMediaBatchRecoveryResult {
  job_id?: string;
  pending?: number;
  recovered?: number;
  status?: string;
  total?: number;
  unavailable?: number;
}

export interface MessageServiceMediaRecoveryJob {
  chat_jid?: string;
  error?: string;
  errors?: number;
  finished_at?: string;
  job_id?: string;
  pending?: number;
  recovered?: number;
  started_at?: string;
  status?: string;
  total?: number;
  unavailable?: number;
  updated_at?: string;
}

export interface MessageServiceMediaRecoveryResult {
  media_mimetype?: string;
  media_url?: string;
  status?: string;
}

export interface MessageServiceMessageStatusStruct {
  id?: string;
}

export interface MessageServiceMessageStruct {
  chat?: string;
  messageId?: string;
}

export interface MessageServiceReactStruct {
  fromMe?: boolean;
  id?: string;
  number?: string;
  participant?: string;
  reaction?: string;
}

export interface MessageServiceRecoverChatMediaStruct {
  chat?: string;
  limit?: number;
}

export interface MessageServiceSubscribePresenceStruct {
  number?: string;
}

export interface NewsletterServiceCreateNewsletterStruct {
  description?: string;
  name?: string;
}

export interface NewsletterServiceGetNewsletterInviteStruct {
  key?: string;
}

export interface NewsletterServiceGetNewsletterMessagesStruct {
  before_id?: number;
  count?: number;
  jid?: TypesJID;
}

export interface NewsletterServiceGetNewsletterStruct {
  jid?: TypesJID;
}

export interface PollModelPollResults {
  /** hash -> count */
  optionCounts?: Record<string, number>;
  pollChatJid?: string;
  pollMessageId?: string;
  totalVotes?: number;
  voters?: Array<PollModelVoterInfo>;
  votes?: Array<PollModelPollVote>;
}

export interface PollModelPollVote {
  companyId?: string;
  id?: string;
  instanceId?: string;
  pollChatJid?: string;
  pollMessageId?: string;
  receivedAt?: string;
  /** SHA-256 hashes */
  selectedOptions?: Array<string>;
  voteMessageId?: string;
  votedAt?: string;
  voterJid?: string;
  voterName?: string;
  voterPhone?: string;
}

export interface PollModelVoterInfo {
  jid?: string;
  name?: string;
  phone?: string;
  selectedOptions?: Array<string>;
  votedAt?: string;
}

export interface ProxypoolServiceCreateInput {
  enabled?: boolean;
  host?: string;
  label?: string;
  max_devices?: number;
  password?: string;
  port?: string;
  protocol?: string;
  proxy_url?: string;
  username?: string;
}

export interface ProxypoolServiceEntryView {
  assigned_count?: number;
  created_at?: string;
  enabled?: boolean;
  has_password?: boolean;
  id?: string;
  label?: string;
  max_devices?: number;
  proxy_url?: string;
  updated_at?: string;
}

export interface ProxypoolServiceUpdateInput {
  enabled?: boolean;
  host?: string;
  label?: string;
  max_devices?: number;
  password?: string;
  port?: string;
  protocol?: string;
  proxy_url?: string;
  username?: string;
}

export interface RbacTokenView {
  active?: boolean;
  createdAt?: string;
  expiresAt?: string;
  id?: string;
  instanceIds?: Array<string>;
  lastUsedAt?: string;
  name?: string;
  revokedAt?: string;
  tokenPrefix?: string;
  userId?: string;
  userName?: string;
  userRole?: string;
}

export interface RbacUser {
  createdAt?: string;
  email?: string;
  id?: string;
  name?: string;
  role?: string;
  updatedAt?: string;
}

export interface SendMessageServiceAddressMessageStruct {
  body?: string;
  /** Country code; Meta supports only IN. */
  country?: string;
  id?: string;
  number?: string;
  quoted?: SendMessageServiceQuotedStruct;
  recipient?: string;
  recipientType?: string;
  savedAddresses?: Array<Record<string, unknown>>;
  validationErrors?: Record<string, string>;
  values?: Record<string, unknown>;
}

export interface SendMessageServiceAlbumContainer {
  expectedImageCount?: number;
  expectedVideoCount?: number;
  id?: string;
  timestamp?: string;
}

export interface SendMessageServiceAlbumItem {
  /** Caption is shown under this item only. */
  caption?: string;
  /** FileName is optional metadata for the item. */
  fileName?: string;
  /** Media is a URL, a data URI, or raw base64. */
  media?: string;
  /** Mediatype is image or video. */
  mediatype?: "image" | "video";
  /** Mimetype is optional. The server detects the real type from the bytes. */
  mimetype?: string;
}

export interface SendMessageServiceAlbumSendResult {
  album?: SendMessageServiceAlbumContainer;
  items?: Array<SendMessageServiceMessageSendStruct>;
}

export interface SendMessageServiceAlbumStruct {
  delay?: number;
  formatJid?: boolean;
  /** Id optionally sets the album container's WhatsApp message id. */
  id?: string;
  items?: Array<SendMessageServiceAlbumItem>;
  mentionAll?: boolean;
  mentionedJid?: Array<string>;
  number?: string;
  quoted?: SendMessageServiceQuotedStruct;
}

export interface SendMessageServiceButton {
  /** Code placed in the clipboard when type=copy. */
  copyCode?: string;
  /** ISO currency code for type=pix (e.g. BRL). */
  currency?: string;
  /** Label rendered inside the button (reply / copy / url / call). Ignored for pix. */
  displayText?: string;
  /** Callback payload for `reply` or code-to-copy internal id for `copy`. */
  id?: string;
  /** Pix key value matching the keyType. */
  key?: string;
  /** Pix key type. One of: phone, email, cpf, cnpj, random. */
  keyType?: "phone" | "email" | "cpf" | "cnpj" | "random";
  /** Merchant display name shown on the Pix sheet. */
  name?: string;
  /** Destination phone number (E.164) when type=call. */
  phoneNumber?: string;
  /** Button kind. One of: reply, copy, url, call, pix. */
  type?: "reply" | "copy" | "url" | "call" | "pix";
  /** Target URL when type=url. */
  url?: string;
}

export interface SendMessageServiceButtonStruct {
  /** Buttons array. See combination rules on the parent type description. */
  buttons?: Array<SendMessageServiceButton>;
  /** Typing delay (milliseconds) applied before sending the message. */
  delay?: number;
  /** Body description text (required). */
  description?: string;
  /** Footer text (required). */
  footer?: string;
  /** If false, skips automatic formatting/validation of `number` into a JID. */
  formatJid?: boolean;
  /** Optional WhatsApp message id. Idempotency-Key fills this so a retry is the same message. */
  id?: string;
  /** Optional image URL used as header for reply-only buttons. */
  imageUrl?: string;
  /** Mention every participant (groups only). */
  mentionAll?: boolean;
  /** JIDs to mention inside the body text. */
  mentionedJid?: Array<string>;
  /** Destination phone number. */
  number?: string;
  /** Quoted (reply-to) context. */
  quoted?: SendMessageServiceQuotedStruct;
  recipient?: string;
  recipientType?: string;
  /** Header title (required). */
  title?: string;
  /** Optional video URL used as header for reply-only buttons. */
  videoUrl?: string;
}

export interface SendMessageServiceCallButtonStruct {
  body?: string;
  /** Button label, at most 20 characters. Meta's default is "Call Now". */
  displayText?: string;
  id?: string;
  number?: string;
  /** Returned as cta_payload on the calls webhook when the call starts. */
  payload?: string;
  quoted?: SendMessageServiceQuotedStruct;
  recipient?: string;
  recipientType?: string;
  /** How long the button works, 1 to 43200 minutes. Meta's default is 7 days. */
  ttlMinutes?: number;
}

export interface SendMessageServiceCarouselButtonStruct {
  /** Code placed in the clipboard when type=COPY. */
  copyCode?: string;
  /** Label rendered inside the button. */
  displayText?: string;
  /** Context-dependent: REPLY payload, URL target (type=URL) or phone number (type=CALL). */
  id?: string;
  /** Button kind (case-insensitive). One of: REPLY (default), URL, CALL, COPY. */
  type?: "REPLY" | "URL" | "CALL" | "COPY" | "reply" | "url" | "call" | "copy";
}

export interface SendMessageServiceCarouselCardBodyStruct {
  /** Main text of the card. */
  text?: string;
}

export interface SendMessageServiceCarouselCardHeaderStruct {
  /** Public URL to an image. Downloaded, uploaded to WhatsApp servers and used as card media. */
  imageUrl?: string;
  /** Optional subtitle rendered below the title. */
  subtitle?: string;
  /** Optional visible title above the media. */
  title?: string;
  /** Public URL to a video. Used only when `imageUrl` is empty. */
  videoUrl?: string;
}

export interface SendMessageServiceCarouselCardStruct {
  /** Card body text (required). */
  body?: SendMessageServiceCarouselCardBodyStruct;
  /** Buttons shown on the card. See CarouselButtonStruct for combination rules. */
  buttons?: Array<SendMessageServiceCarouselButtonStruct>;
  /** Optional footer rendered under the body. */
  footer?: string;
  /** Card header (media + title/subtitle). */
  header?: SendMessageServiceCarouselCardHeaderStruct;
}

export interface SendMessageServiceCarouselStruct {
  /** Optional message body shown above the cards. */
  body?: string;
  /** Cards displayed in order. At least one card is required. */
  cards?: Array<SendMessageServiceCarouselCardStruct>;
  /** Typing delay (milliseconds) applied before sending the message. */
  delay?: number;
  /** Optional message footer shown below the cards. */
  footer?: string;
  /** If false, skips automatic formatting/validation of `number` into a JID. */
  formatJid?: boolean;
  /** Optional WhatsApp message id. Idempotency-Key fills this so a retry is the same message. */
  id?: string;
  /** Destination phone number. */
  number?: string;
  /** Quoted (reply-to) context. */
  quoted?: SendMessageServiceQuotedStruct;
}

export interface SendMessageServiceCatalogStruct {
  body?: string;
  footer?: string;
  id?: string;
  number?: string;
  quoted?: SendMessageServiceQuotedStruct;
  recipient?: string;
  recipientType?: string;
  thumbnailProductRetailerId?: string;
}

export interface SendMessageServiceCloudSendInfo {
  recipient?: string;
  waId?: string;
  wamid?: string;
}

export interface SendMessageServiceContactRequestStruct {
  body?: string;
  id?: string;
  number?: string;
  quoted?: SendMessageServiceQuotedStruct;
  recipient?: string;
  recipientType?: string;
}

export interface SendMessageServiceContactStruct {
  /** Contacts sends several contact cards in one message. Mutually exclusive with Vcard. Two or more entries send a ContactsArrayMessage; a single entry keeps the single-card ContactMessage shape. */
  contacts?: Array<UtilsVCardStruct>;
  delay?: number;
  /** DisplayName names a multi-contact message (used as its history/preview text; WhatsApp clients may not render it as a bubble title). Empty defaults to the first contact's full name. */
  displayName?: string;
  formatJid?: boolean;
  id?: string;
  mentionAll?: boolean;
  mentionedJid?: Array<string>;
  number?: string;
  quoted?: SendMessageServiceQuotedStruct;
  recipient?: string;
  recipientType?: string;
  vcard?: UtilsVCardStruct;
}

export interface SendMessageServiceEventLocationStruct {
  address?: string;
  latitude?: number;
  longitude?: number;
  name?: string;
}

export interface SendMessageServiceEventStruct {
  delay?: number;
  description?: string;
  endTime?: string;
  extraGuestsAllowed?: boolean;
  formatJid?: boolean;
  hasReminder?: boolean;
  id?: string;
  isCanceled?: boolean;
  isScheduleCall?: boolean;
  /** Call link (only call.whatsapp.com; external links go in description). */
  joinLink?: string;
  location?: SendMessageServiceEventLocationStruct;
  mentionAll?: boolean;
  mentionedJid?: Array<string>;
  name?: string;
  number?: string;
  quoted?: SendMessageServiceQuotedStruct;
  reminderOffsetSec?: number;
  startTime?: string;
  /** Optional text sent BEFORE the event card (the event itself has no caption). Respects mentionAll/mentionedJid/delay. */
  text?: string;
}

export interface SendMessageServiceLinkStruct {
  delay?: number;
  description?: string;
  formatJid?: boolean;
  id?: string;
  imgUrl?: string;
  mentionAll?: boolean;
  mentionedJid?: Array<string>;
  number?: string;
  quoted?: SendMessageServiceQuotedStruct;
  recipient?: string;
  recipientType?: string;
  text?: string;
  title?: string;
  url?: string;
}

export interface SendMessageServiceListStruct {
  /** Label of the button that opens the list. Defaults to "Ver Menu" when empty. */
  buttonText?: string;
  /** Typing delay (milliseconds) applied before sending the message. */
  delay?: number;
  /** Body description text (required). */
  description?: string;
  /** Footer text (required). */
  footerText?: string;
  /** If false, skips automatic formatting/validation of `number` into a JID. */
  formatJid?: boolean;
  /** Optional WhatsApp message id. Idempotency-Key fills this so a retry is the same message. */
  id?: string;
  /** Mention every participant (groups only). */
  mentionAll?: boolean;
  /** JIDs to mention inside the body text. */
  mentionedJid?: Array<string>;
  /** Destination phone number. */
  number?: string;
  /** Quoted (reply-to) context. */
  quoted?: SendMessageServiceQuotedStruct;
  recipient?: string;
  recipientType?: string;
  /** Sections with rows. At least one section with one row is required. */
  sections?: Array<SendMessageServiceSection>;
  /** Header title (required). */
  title?: string;
}

export interface SendMessageServiceLocationRequestStruct {
  body?: string;
  id?: string;
  number?: string;
  quoted?: SendMessageServiceQuotedStruct;
  recipient?: string;
  recipientType?: string;
}

export interface SendMessageServiceLocationStruct {
  address?: string;
  delay?: number;
  formatJid?: boolean;
  id?: string;
  latitude?: number;
  longitude?: number;
  mentionAll?: boolean;
  mentionedJid?: Array<string>;
  name?: string;
  number?: string;
  quoted?: SendMessageServiceQuotedStruct;
  recipient?: string;
  recipientType?: string;
}

export interface SendMessageServiceMediaStruct {
  caption?: string;
  /** Convert controls automatic media conversion for videos/GIFs. Defaults to true. When false, non-MP4 videos and incompatible codecs are rejected instead of being transcoded to H.264/AAC MP4. */
  convert?: boolean;
  delay?: number;
  filename?: string;
  formatJid?: boolean;
  forwardingScore?: number;
  /** GifAttribution credits the GIF source as WhatsApp displays it (GIPHY, TENOR, KLIPY; case-insensitive). Only meaningful with gifPlayback/type "gif". Empty or NONE sends no attribution. */
  gifAttribution?: string;
  /** GifPlayback sends the media as a looping animation (no sound, no video controls). Set it for GIFs. `type: "gif"` implies it. An animated GIF is transcoded to a silent MP4 first, since WhatsApp does no */
  gifPlayback?: boolean;
  id?: string;
  mentionAll?: boolean;
  mentionedJid?: Array<string>;
  number?: string;
  quoted?: SendMessageServiceQuotedStruct;
  recipient?: string;
  recipientType?: string;
  type?: string;
  url?: string;
  viewOnce?: boolean;
}

export interface SendMessageServiceMessageSendStruct {
  /** Channel is additive: "baileys" or "cloud". */
  channel?: string;
  /** Cloud carries the Graph message id and BSUID/phone actually used. */
  cloud?: SendMessageServiceCloudSendInfo;
  info?: TypesMessageInfo;
  message?: WaE2EMessage;
  messageContextInfo?: WaE2EContextInfo;
}

export interface SendMessageServicePollStruct {
  delay?: number;
  /** EndTime closes the poll at this Unix timestamp in milliseconds. */
  endTime?: number;
  formatJid?: boolean;
  /** HideVoters hides the names of voters in the poll (WhatsApp's hideParticipantName / "hide voter names" option). */
  hideVoters?: boolean;
  id?: string;
  maxAnswer?: number;
  mentionAll?: boolean;
  mentionedJid?: Array<string>;
  number?: string;
  options?: Array<string>;
  question?: string;
  quoted?: SendMessageServiceQuotedStruct;
}

export interface SendMessageServicePollVoteStruct {
  delay?: number;
  formatJid?: boolean;
  id?: string;
  number?: string;
  pollFromMe?: boolean;
  pollMessageId?: string;
  pollSender?: string;
  votes?: Array<string>;
}

export interface SendMessageServiceProductListSection {
  productRetailerIds?: Array<string>;
  title?: string;
}

export interface SendMessageServiceProductListStruct {
  body?: string;
  catalogId?: string;
  footer?: string;
  header?: string;
  id?: string;
  number?: string;
  quoted?: SendMessageServiceQuotedStruct;
  recipient?: string;
  recipientType?: string;
  sections?: Array<SendMessageServiceProductListSection>;
}

export interface SendMessageServiceProductStruct {
  body?: string;
  /** Catalog owner JID. When empty, the instance's own JID is used. */
  businessOwnerJid?: string;
  /** CatalogId is the Meta catalog that owns the product. Required by Cloud. */
  catalogId?: string;
  currency?: string;
  delay?: number;
  description?: string;
  footer?: string;
  formatJid?: boolean;
  id?: string;
  /** Product image: base64 or an external URL (downloaded and re-uploaded). */
  imageBase64?: string;
  imageUrl?: string;
  mentionAll?: boolean;
  mentionedJid?: Array<string>;
  number?: string;
  /** Price in thousandths of the currency unit: R$ 10,00 => 10000. */
  price?: number;
  /** Product data shown on the card. ProductId must be the product's ID in your catalog -- get it from the official app / Commerce Manager. */
  productId?: string;
  /** ProductRetailerId is the retailer/SKU id used by Cloud product messages. */
  productRetailerId?: string;
  quoted?: SendMessageServiceQuotedStruct;
  recipient?: string;
  recipientType?: string;
  retailerId?: string;
  title?: string;
  url?: string;
}

export interface SendMessageServiceQuotedStruct {
  /** Message is the optional quoted content. When provided it is placed in the reply's ContextInfo.QuotedMessage so contacts see a real, tappable quote card (issue #189). When omitted the key alone is sent */
  message?: string;
  messageId?: string;
  participant?: string;
}

export interface SendMessageServiceRow {
  /** Optional secondary line below the title. */
  description?: string;
  /** Callback payload returned when the user taps the row. Auto-generated if empty. */
  rowId?: string;
  /** Row main label. */
  title?: string;
}

export interface SendMessageServiceSection {
  /** Rows inside this section. */
  rows?: Array<SendMessageServiceRow>;
  /** Section heading (optional; rendered as a group separator). */
  title?: string;
}

export interface SendMessageServiceStatusTextStruct {
  id?: string;
  text?: string;
}

export interface SendMessageServiceStickerStruct {
  /** Audio, when set, is a short clip (Ogg/Opus) played with the sticker: a sticker-with-sound. WhatsApp Web instances only; the Cloud API has no equivalent and rejects it. */
  audio?: string;
  delay?: number;
  formatJid?: boolean;
  id?: string;
  mentionAll?: boolean;
  mentionedJid?: Array<string>;
  number?: string;
  quoted?: SendMessageServiceQuotedStruct;
  sticker?: string;
}

export interface SendMessageServiceTemplateStruct {
  components?: unknown;
  id?: string;
  language?: string;
  /** Cloud only: send a marketing template through Meta's Marketing Messages API, which optimises delivery. productPolicy is CLOUD_API_FALLBACK (default) or STRICT. */
  marketingMessages?: boolean;
  name?: string;
  number?: string;
  productPolicy?: string;
  recipient?: string;
  recipientType?: string;
}

export interface SendMessageServiceTextStruct {
  delay?: number;
  formatJid?: boolean;
  forwardingScore?: number;
  id?: string;
  mentionAll?: boolean;
  mentionedJid?: Array<string>;
  number?: string;
  quoted?: SendMessageServiceQuotedStruct;
  recipient?: string;
  recipientType?: string;
  text?: string;
}

export interface SendMessageServiceTranscribeStruct {
  base64?: string;
  filename?: string;
  language?: string;
  url?: string;
}

export interface TypebotModelTypebot {
  createdAt?: string;
  /** DelayMessage é a pausa em milissegundos antes de cada mensagem enviada, para a resposta não parecer instantânea demais. */
  delayMessage?: number;
  description?: string;
  enabled?: boolean;
  /** Expire é o tempo em minutos sem interação após o qual a sessão é encerrada e a próxima mensagem começa um fluxo novo. Zero desliga a expiração. */
  expire?: number;
  id?: string;
  instanceId?: string;
  /** KeywordFinish é a palavra que o contato manda para encerrar (ex.: "#sair"). */
  keywordFinish?: string;
  /** ListeningFromMe faz o bot reagir também às mensagens enviadas pela própria instância. StopBotFromMe encerra a sessão quando o operador escreve manualmente na conversa — é o que permite assumir um aten */
  listeningFromMe?: boolean;
  stopBotFromMe?: boolean;
  typebot?: string;
  /** UnknownMessage é enviado quando o Typebot responde sem nenhum texto. */
  unknownMessage?: string;
  updatedAt?: string;
  /** URL base do Typebot (ex.: https://viewer.exemplo.net) e o nome público do fluxo, que é o {typebot} da rota /api/v1/typebots/{typebot}/startChat. */
  url?: string;
}

export interface TypebotModelTypebotRequest {
  delayMessage?: number;
  description?: string;
  enabled?: boolean;
  expire?: number;
  keywordFinish?: string;
  listeningFromMe?: boolean;
  stopBotFromMe?: boolean;
  typebot?: string;
  unknownMessage?: string;
  url?: string;
}

export interface TypebotModelTypebotSession {
  /** AwaitUser indica que a última mensagem foi do bot e estamos esperando o contato responder. */
  awaitUser?: boolean;
  createdAt?: string;
  id?: string;
  instanceId?: string;
  /** Contagem para o limite por contato. Fica na sessão, e não em memória, porque a sessão já é gravada a cada mensagem — o custo é praticamente zero e o estado sobrevive a um restart, que é justamente qua */
  msgCount?: number;
  /** PausedReason registra por que uma pausa automática aconteceu, para que a origem continue visível depois — o webhook de alerta é entregue uma vez só e pode se perder. */
  pausedReason?: string;
  pushName?: string;
  /** RemoteJid identifica o contato (ex.: 5588999999999@s.whatsapp.net). */
  remoteJid?: string;
  sessionId?: string;
  status?: string;
  typebotId?: string;
  updatedAt?: string;
  windowStart?: string;
}

export interface UserServiceBlockStruct {
  number?: string;
}

export interface UserServiceCheckUserStruct {
  formatJid?: boolean;
  number?: Array<string>;
}

export interface UserServiceGetAvatarStruct {
  number?: string;
  preview?: boolean;
}

export interface UserServiceGetAvatarsStruct {
  number?: Array<string>;
  preview?: boolean;
}

export interface UserServicePrivacyStruct {
  callAdd?: TypesPrivacySetting;
  groupAdd?: TypesPrivacySetting;
  lastSeen?: TypesPrivacySetting;
  online?: TypesPrivacySetting;
  profile?: TypesPrivacySetting;
  readReceipts?: TypesPrivacySetting;
  status?: TypesPrivacySetting;
}

export interface UserServiceResolveLidStruct {
  groupJid?: string;
  lid?: string;
}

export interface UserServiceSaveContactStruct {
  /** First name (optional). When empty, the first word of fullName is used. */
  firstName?: string;
  /** Full name saved for the contact. */
  fullName?: string;
  /** Destination number (with country code). */
  number?: string;
  /** When true (default), sync with the primary phone's addressbook (equivalent to the "Sync contact to phone" toggle in WhatsApp Web). */
  saveOnPhone?: boolean;
}

export interface UserServiceSetProfileNameStruct {
  name?: string;
}

export interface UserServiceSetProfilePictureStruct {
  image?: string;
}

export interface UserServiceSetProfileStatusStruct {
  status?: string;
}

export interface UtilsVCardStruct {
  fullName?: string;
  organization?: string;
  phone?: string;
}

export interface WhatsmeowServiceInstanceHealth {
  blockedReason?: string;
  conflicts?: number;
  connected?: boolean;
  eventRunningAgeMs?: number;
  eventType?: string;
  instanceId?: string;
  lastAckAt?: string;
  lastDisconnectAt?: string;
  lastDisconnectReason?: string;
  lastEventAt?: string;
  lastFrameAt?: string;
  lastInboundAt?: string;
  lastKeepAliveRestoredAt?: string;
  lastKeepAliveTimeoutAt?: string;
  observedSince?: string;
  openedAt?: string;
  reasons?: Array<string>;
  reconnectDrops?: number;
  reconnectOpens?: number;
  reconnecting?: boolean;
  verdict?: string;
}

export interface PkgInstanceHandlerHmacKeyRequest {
  /** Generate asks the server to create a strong random key and return it once in the response (so it can be saved). Ignored when HmacKey is set. */
  generate?: boolean;
  /** HmacKey is the signing secret, at least 32 characters. Required unless Generate is true. */
  hmacKey?: string;
}

export interface PkgInstanceHandlerHmacKeyResponse {
  configured?: boolean;
  generatedKey?: string;
  globalFallback?: boolean;
}

export interface PkgInstanceHandlerInventory {
  contractVersion?: string;
  instances?: Array<PkgInstanceHandlerInventoryItem>;
  observedAt?: string;
  runtimeId?: string;
}

export interface PkgInstanceHandlerInventoryItem {
  autoReconnect?: boolean;
  connected?: boolean;
  connectionStatus?: string;
  createdAt?: string;
  health?: WhatsmeowServiceInstanceHealth;
  instanceId?: string;
  instanceName?: string;
  ownerFingerprint?: string;
}

export interface PkgRbacHandlerLoginRequest {
  email?: string;
  password?: string;
}

export interface PkgRbacHandlerLoginResponse {
  token?: string;
  tokenInfo?: RbacTokenView;
}

export interface PkgRbacHandlerTokenCreatedResponse {
  token?: string;
  tokenInfo?: RbacTokenView;
}

export interface PkgRbacHandlerTokenRequest {
  expiresAt?: string;
  instanceIds?: Array<string>;
  name?: string;
  userId?: string;
}

export interface PkgRbacHandlerUserRequest {
  email?: string;
  name?: string;
  /** optional, min 8 chars, for POST /rbac/login */
  password?: string;
  role?: "admin" | "operator" | "viewer";
}

export type TypesAddressingMode = "pn" | "lid";

export type TypesBotEditType = "first" | "inner" | "last" | "full";

export interface TypesBroadcastRecipient {
  lid?: TypesJID;
  pn?: TypesJID;
}

export type TypesBusinessActualActors = 1 | 2 | 3;

export type TypesBusinessHostStorage = 1 | 2;

export interface TypesBusinessPrivacyMode {
  actualActors?: TypesBusinessActualActors;
  hostStorage?: TypesBusinessHostStorage;
  timestamp?: string;
}

export interface TypesDeviceSentMeta {
  /** The destination user. This should match the MessageInfo.Recipient field. */
  destinationJID?: string;
  phash?: string;
}

export type TypesEditAttribute = "" | "1" | "2" | "3" | "7" | "8";

export interface TypesJID {
  device?: number;
  integrator?: number;
  rawAgent?: number;
  server?: string;
  user?: string;
}

export interface TypesMessageInfo {
  /** The addressing mode of the message (phone number or LID) */
  addressingMode?: TypesAddressingMode;
  /** BizPrivacyMode is the privacy mode from <biz actual_actors host_storage privacy_mode_ts/> on a message from a business. It is nil when the node or any attribute is missing, an enum value is unknown, o */
  bizPrivacyMode?: TypesBusinessPrivacyMode;
  /** When sending a read receipt to a broadcast list message, the Chat is the broadcast list and Sender is you, so this field contains the recipient of the read receipt. */
  broadcastListOwner?: TypesJID;
  broadcastRecipients?: Array<TypesBroadcastRecipient>;
  category?: string;
  /** The chat where the message was sent. */
  chat?: TypesJID;
  /** Metadata for direct messages sent from another one of the user's own devices. */
  deviceSentMeta?: TypesDeviceSentMeta;
  edit?: TypesEditAttribute;
  id?: string;
  /** Whether the message was sent by the current user instead of someone else. */
  isFromMe?: boolean;
  /** Whether the chat is a group chat or broadcast list. */
  isGroup?: boolean;
  isGroupStatus?: boolean;
  isNewsletterStatus?: boolean;
  /** The original transport tag was status, not message. */
  isStatusStanza?: boolean;
  mediaType?: string;
  msgBotInfo?: TypesMsgBotInfo;
  msgMetaInfo?: TypesMsgMetaInfo;
  multicast?: boolean;
  pushName?: string;
  /** The alternative address of the recipient of the message for DMs. */
  recipientAlt?: TypesJID;
  /** The user who sent the message. */
  sender?: TypesJID;
  /** The alternative address of the user who sent the message */
  senderAlt?: TypesJID;
  serverID?: number;
  timestamp?: string;
  type?: string;
  verifiedName?: TypesVerifiedName;
}

export interface TypesMsgBotInfo {
  /** For messages sent to bots */
  clientThreadID?: string;
  editSenderTimestampMS?: string;
  editTargetID?: string;
  editType?: TypesBotEditType;
}

export interface TypesMsgMetaInfo {
  deprecatedLIDSession?: boolean;
  /** Explicit meta session_scope, when present. */
  sessionScope?: string;
  targetChat?: TypesJID;
  /** Bot things */
  targetID?: string;
  targetSender?: TypesJID;
  threadMessageID?: string;
  threadMessageSenderJID?: TypesJID;
}

export type TypesPrivacySetting = "" | "all" | "contacts" | "contact_allowlist" | "contact_blacklist" | "match_last_seen" | "known" | "none" | "on_standard" | "off";

export interface TypesVerifiedName {
  actualActors?: number;
  certificate?: WaVnameCertVerifiedNameCertificate;
  details?: WaVnameCertVerifiedNameCertificate_Details;
  hostStorage?: number;
  /** Issuer is the certificate issuer: smb:wa for the Business app or ent:wa for the API. */
  issuer?: TypesVerifiedNameIssuer;
  /** PrivacyMode is set only when actual_actors, host_storage and privacy_mode_ts are all present with known values, as in WhatsApp Web. */
  privacyMode?: TypesBusinessPrivacyMode;
  privacyModeTS?: string;
  /** Serial is the verified_name serial attribute, or the certificate serial when the attribute is absent. */
  serial?: string;
  /** One of the VerifiedLevel* constants, or empty when not reported. */
  verifiedLevel?: string;
  version?: number;
}

export type TypesVerifiedNameIssuer = "smb:wa" | "ent:wa";

export interface TypesWebAuthnResponse {
  id?: string;
  rawId?: Array<number>;
  response?: TypesWebAuthnResponseData;
  type?: string;
}

export interface TypesWebAuthnResponseData {
  authenticatorData?: Array<number>;
  clientDataJSON?: Array<number>;
  signature?: Array<number>;
  userHandle?: Array<number>;
}

export interface WaAICommonAIMediaCollectionMessage {
  collectionID?: string;
  expectedMediaCount?: number;
  hasGlobalCaption?: boolean;
}

export interface WaAICommonAIMediaCollectionMetadata {
  collectionID?: string;
  uploadOrderIndex?: number;
}

export interface WaAICommonAIMetadataOperation {
  bizAiMetadataSync?: WaAICommonBizAIMetadataSync;
  hatchMetadataSync?: WaAICommonHatchMetadataSync;
}

export interface WaAICommonAIProvenance {
  c2PaMetadata?: WaAICommonAIProvenance_Metadata;
  iptcMetadata?: WaAICommonAIProvenance_Metadata;
}

export interface WaAICommonAIProvenance_Metadata {
  createdWithGenAi?: boolean;
  editedWithGenAi?: boolean;
}

export interface WaAICommonAIRegenerateMetadata {
  messageKey?: WaCommonMessageKey;
  responseTimestampMS?: number;
}

export interface WaAICommonAIRichResponseUnifiedResponse {
  data?: Array<number>;
}

export type WaAICommonAISubscriptionRequestType = 0 | 1 | 2 | 3;

export interface WaAICommonAISubscriptionUpsellMetadata {
  requestType?: WaAICommonAISubscriptionRequestType;
}

export interface WaAICommonAIThreadInfo {
  clientInfo?: WaAICommonAIThreadInfo_AIThreadClientInfo;
  serverInfo?: WaAICommonAIThreadInfo_AIThreadServerInfo;
}

export interface WaAICommonAIThreadInfo_AIThreadClientInfo {
  sourceChatJID?: string;
  type?: WaAICommonAIThreadInfo_AIThreadClientInfo_AIThreadType;
}

export type WaAICommonAIThreadInfo_AIThreadClientInfo_AIThreadType = 0 | 1 | 2 | 3 | 4;

export interface WaAICommonAIThreadInfo_AIThreadServerInfo {
  title?: string;
}

export interface WaAICommonBizAIMetadataSync {
  /** Types that are valid to be assigned to Operation: *BizAIMetadataSync_ServerEvent_ */
  operation?: unknown;
}

export interface WaAICommonBotAgeCollectionMetadata {
  ageCollectionEligible?: boolean;
  ageCollectionType?: WaAICommonBotAgeCollectionMetadata_AgeCollectionType;
  shouldTriggerAgeCollectionOnClient?: boolean;
}

export type WaAICommonBotAgeCollectionMetadata_AgeCollectionType = 0 | 1;

export interface WaAICommonBotAgentDeepLinkMetadata {
  clientPublicKey?: Array<number>;
  token?: string;
}

export interface WaAICommonBotAgentMetadata {
  deepLinkMetadata?: WaAICommonBotAgentDeepLinkMetadata;
}

export interface WaAICommonBotCapabilityMetadata {
  capabilities?: Array<WaAICommonBotCapabilityMetadata_BotCapabilityType>;
}

export type WaAICommonBotCapabilityMetadata_BotCapabilityType = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 12 | 13 | 14 | 15 | 16 | 17 | 18 | 19 | 20 | 21 | 22 | 23 | 24 | 25 | 26 | 27 | 28 | 29 | 30 | 31 | 32 | 33 | 34 | 35 | 36 | 37 | 38 | 39 | 40 | 41 | 42 | 43 | 44 | 45 | 46 | 47 | 48 | 49 | 50 | 51 | 52 | 53 | 54 | 55 | 56 | 57 | 58 | 59 | 60 | 61 | 62 | 63 | 64 | 65 | 66 | 67 | 68 | 69 | 70 | 71 | 72 | 73 | 74 | 75 | 76 | 77 | 78 | 79 | 80 | 81 | 82;

export interface WaAICommonBotCommandMetadata {
  commandDescription?: string;
  commandName?: string;
  commandPrompt?: string;
}

export interface WaAICommonBotDocumentMessageMetadata {
  pluginType?: WaAICommonBotDocumentMessageMetadata_DocumentPluginType;
}

export type WaAICommonBotDocumentMessageMetadata_DocumentPluginType = 0 | 1;

export interface WaAICommonBotFeedbackMessage {
  kind?: WaAICommonBotFeedbackMessage_BotFeedbackKind;
  kindNegative?: number;
  kindPositive?: number;
  kindReport?: WaAICommonBotFeedbackMessage_ReportKind;
  messageKey?: WaCommonMessageKey;
  sideBySideSurveyMetadata?: WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata;
  text?: string;
}

export type WaAICommonBotFeedbackMessage_BotFeedbackKind = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 12 | 13 | 14;

export type WaAICommonBotFeedbackMessage_ReportKind = 0 | 1;

export interface WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata {
  analyticsData?: WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata_SideBySideSurveyAnalyticsData;
  isSelectedResponsePrimary?: boolean;
  messageIDToEdit?: string;
  metaAiAnalyticsData?: WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata_SidebySideSurveyMetaAiAnalyticsData;
  responseOtid?: string;
  responseTimestampMSString?: string;
  selectedRequestID?: string;
  simonSessionFbid?: string;
  surveyID?: number;
}

export interface WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata_SideBySideSurveyAnalyticsData {
  simonSessionFbid?: string;
  tessaEvent?: string;
  tessaSessionFbid?: string;
}

export interface WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata_SidebySideSurveyMetaAiAnalyticsData {
  abandonEvent?: WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata_SidebySideSurveyMetaAiAnalyticsData_SideBySideSurveyAbandonEventData;
  cardImpressionEvent?: WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata_SidebySideSurveyMetaAiAnalyticsData_SideBySideSurveyCardImpressionEventData;
  ctaClickEvent?: WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata_SidebySideSurveyMetaAiAnalyticsData_SideBySideSurveyCTAClickEventData;
  ctaImpressionEvent?: WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata_SidebySideSurveyMetaAiAnalyticsData_SideBySideSurveyCTAImpressionEventData;
  primaryResponseID?: string;
  responseEvent?: WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata_SidebySideSurveyMetaAiAnalyticsData_SideBySideSurveyResponseEventData;
  surveyID?: number;
  testArmName?: string;
  timestampMSString?: string;
}

export interface WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata_SidebySideSurveyMetaAiAnalyticsData_SideBySideSurveyAbandonEventData {
  abandonDwellTimeMSString?: string;
}

export interface WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata_SidebySideSurveyMetaAiAnalyticsData_SideBySideSurveyCTAClickEventData {
  clickDwellTimeMSString?: string;
  isSurveyExpired?: boolean;
}

export interface WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata_SidebySideSurveyMetaAiAnalyticsData_SideBySideSurveyCTAImpressionEventData {
  isSurveyExpired?: boolean;
}

export type WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata_SidebySideSurveyMetaAiAnalyticsData_SideBySideSurveyCardImpressionEventData = Record<string, unknown>;

export interface WaAICommonBotFeedbackMessage_SideBySideSurveyMetadata_SidebySideSurveyMetaAiAnalyticsData_SideBySideSurveyResponseEventData {
  responseDwellTimeMSString?: string;
  selectedResponseID?: string;
}

export interface WaAICommonBotGroupMetadata {
  participantsMetadata?: Array<WaAICommonBotGroupParticipantMetadata>;
}

export interface WaAICommonBotGroupParticipantMetadata {
  botFbid?: string;
}

export interface WaAICommonBotHistoryShareMetadata {
  participantsMetadata?: Array<WaAICommonBotGroupParticipantMetadata>;
}

export interface WaAICommonBotImagineMetadata {
  imagineType?: WaAICommonBotImagineMetadata_ImagineType;
  shortPrompt?: string;
}

export type WaAICommonBotImagineMetadata_ImagineType = 0 | 1 | 2 | 3 | 4;

export interface WaAICommonBotInfrastructureDiagnostics {
  botBackend?: WaAICommonBotInfrastructureDiagnostics_BotBackend;
  isThinking?: boolean;
  toolsUsed?: Array<string>;
}

export type WaAICommonBotInfrastructureDiagnostics_BotBackend = 0 | 1;

export interface WaAICommonBotLinkedAccount {
  type?: WaAICommonBotLinkedAccount_BotLinkedAccountType;
}

export type WaAICommonBotLinkedAccount_BotLinkedAccountType = 0;

export interface WaAICommonBotLinkedAccountsMetadata {
  acAuthTokens?: Array<number>;
  acErrorCode?: number;
  accounts?: Array<WaAICommonBotLinkedAccount>;
}

export interface WaAICommonBotMediaMetadata {
  directPath?: string;
  fileEncSHA256?: string;
  fileSHA256?: string;
  mediaKey?: string;
  mediaKeyTimestamp?: number;
  mimetype?: string;
  orientationType?: WaAICommonBotMediaMetadata_OrientationType;
}

export type WaAICommonBotMediaMetadata_OrientationType = 1 | 2 | 3;

export interface WaAICommonBotMemoryFact {
  fact?: string;
  factID?: string;
}

export interface WaAICommonBotMemoryMetadata {
  addedFacts?: Array<WaAICommonBotMemoryFact>;
  disclaimer?: string;
  removedFacts?: Array<WaAICommonBotMemoryFact>;
}

export interface WaAICommonBotMemuMetadata {
  faceImages?: Array<WaAICommonBotMediaMetadata>;
}

export interface WaAICommonBotMessageOrigin {
  type?: WaAICommonBotMessageOrigin_BotMessageOriginType;
}

export interface WaAICommonBotMessageOriginMetadata {
  origins?: Array<WaAICommonBotMessageOrigin>;
}

export type WaAICommonBotMessageOrigin_BotMessageOriginType = 0 | 1;

export interface WaAICommonBotMessageSharingInfo {
  botEntryPointOrigin?: WaAICommonBotMetricsEntryPoint;
  forwardScore?: number;
}

export interface WaAICommonBotMetadata {
  aiConversationContext?: Array<number>;
  aiMediaCollectionMetadata?: WaAICommonAIMediaCollectionMetadata;
  botAgeCollectionMetadata?: WaAICommonBotAgeCollectionMetadata;
  botDocumentMessageMetadata?: WaAICommonBotDocumentMessageMetadata;
  botGroupMetadata?: WaAICommonBotGroupMetadata;
  botHistoryShareMetadata?: WaAICommonBotHistoryShareMetadata;
  botInfrastructureDiagnostics?: WaAICommonBotInfrastructureDiagnostics;
  botLinkedAccountsMetadata?: WaAICommonBotLinkedAccountsMetadata;
  botMessageOriginMetadata?: WaAICommonBotMessageOriginMetadata;
  botMetricsMetadata?: WaAICommonBotMetricsMetadata;
  botModeSelectionMetadata?: WaAICommonBotModeSelectionMetadata;
  botPromotionMessageMetadata?: WaAICommonBotPromotionMessageMetadata;
  botQuotaMetadata?: WaAICommonBotQuotaMetadata;
  botRenderingConfigMetadata?: WaAICommonBotRenderingConfigMetadata;
  botResponseID?: string;
  botThreadInfo?: WaAICommonAIThreadInfo;
  capabilityMetadata?: WaAICommonBotCapabilityMetadata;
  commandMetadata?: WaAICommonBotCommandMetadata;
  conversationStarterPromptID?: string;
  imagineMetadata?: WaAICommonBotImagineMetadata;
  inThreadSurveyMetadata?: WaAICommonInThreadSurveyMetadata;
  internalMetadata?: Array<number>;
  invokerJID?: string;
  memoryMetadata?: WaAICommonBotMemoryMetadata;
  memuMetadata?: WaAICommonBotMemuMetadata;
  messageDisclaimerText?: string;
  modelMetadata?: WaAICommonBotModelMetadata;
  personaID?: string;
  pluginMetadata?: WaAICommonBotPluginMetadata;
  progressIndicatorMetadata?: WaAICommonBotProgressIndicatorMetadata;
  pttPromptMetadata?: WaAICommonBotPttPromptMetadata;
  regenerateMetadata?: WaAICommonAIRegenerateMetadata;
  reminderMetadata?: WaAICommonBotReminderMetadata;
  renderingMetadata?: WaAICommonBotRenderingMetadata;
  resolvedToolCallMetadata?: WaAICommonBotResolvedToolCallMetadata;
  responseStoppedByUser?: boolean;
  richResponseSourcesMetadata?: WaAICommonBotSourcesMetadata;
  sessionMetadata?: WaAICommonBotSessionMetadata;
  sessionTransparencyMetadata?: WaAICommonSessionTransparencyMetadata;
  subscriptionUpsellMetadata?: WaAICommonAISubscriptionUpsellMetadata;
  suggestedPromptMetadata?: WaAICommonBotSuggestedPromptMetadata;
  timezone?: string;
  unifiedResponseMutation?: WaAICommonBotUnifiedResponseMutation;
  verificationMetadata?: WaAICommonBotSignatureVerificationMetadata;
}

export type WaAICommonBotMetricsEntryPoint = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 12 | 13 | 14 | 15 | 16 | 17 | 18 | 19 | 20 | 21 | 22 | 23 | 24 | 25 | 26 | 27 | 28 | 29 | 30 | 31 | 32 | 33 | 34 | 35 | 36 | 37 | 38 | 39 | 40 | 41 | 45 | 46 | 47 | 54 | 55 | 56 | 57 | 58 | 59;

export interface WaAICommonBotMetricsMetadata {
  destinationEntryPoint?: WaAICommonBotMetricsEntryPoint;
  destinationID?: string;
  threadOrigin?: WaAICommonBotMetricsThreadEntryPoint;
}

export type WaAICommonBotMetricsThreadEntryPoint = 1 | 2 | 3 | 4 | 5;

export interface WaAICommonBotModeSelectionMetadata {
  mode?: Array<WaAICommonBotModeSelectionMetadata_BotUserSelectionMode>;
  overrideMode?: Array<number>;
}

export type WaAICommonBotModeSelectionMetadata_BotUserSelectionMode = 0 | 1;

export interface WaAICommonBotModelMetadata {
  modelNameOverride?: string;
  modelType?: WaAICommonBotModelMetadata_ModelType;
  premiumModelStatus?: WaAICommonBotModelMetadata_PremiumModelStatus;
}

export type WaAICommonBotModelMetadata_ModelType = 0 | 1 | 2;

export type WaAICommonBotModelMetadata_PremiumModelStatus = 0 | 1 | 2;

export interface WaAICommonBotPluginMetadata {
  deprecatedField?: WaAICommonBotPluginMetadata_PluginType;
  expectedLinksCount?: number;
  faviconCDNURL?: string;
  parentPluginMessageKey?: WaCommonMessageKey;
  parentPluginType?: WaAICommonBotPluginMetadata_PluginType;
  pluginType?: WaAICommonBotPluginMetadata_PluginType;
  profilePhotoCDNURL?: string;
  provider?: WaAICommonBotPluginMetadata_SearchProvider;
  referenceIndex?: number;
  searchProviderURL?: string;
  searchQuery?: string;
  thumbnailCDNURL?: string;
}

export type WaAICommonBotPluginMetadata_PluginType = 0 | 1 | 2;

export type WaAICommonBotPluginMetadata_SearchProvider = 0 | 1 | 2 | 3;

export interface WaAICommonBotProgressIndicatorMetadata {
  estimatedCompletionTime?: number;
  progressDescription?: string;
  stepsMetadata?: Array<WaAICommonBotProgressIndicatorMetadata_BotPlanningStepMetadata>;
}

export interface WaAICommonBotProgressIndicatorMetadata_BotPlanningStepMetadata {
  isEnhancedSearch?: boolean;
  isReasoning?: boolean;
  sections?: Array<WaAICommonBotProgressIndicatorMetadata_BotPlanningStepMetadata_BotPlanningStepSectionMetadata>;
  sourcesMetadata?: Array<WaAICommonBotProgressIndicatorMetadata_BotPlanningStepMetadata_BotPlanningSearchSourcesMetadata>;
  status?: WaAICommonBotProgressIndicatorMetadata_BotPlanningStepMetadata_PlanningStepStatus;
  statusBody?: string;
  statusTitle?: string;
}

export interface WaAICommonBotProgressIndicatorMetadata_BotPlanningStepMetadata_BotPlanningSearchSourceMetadata {
  favIconURL?: string;
  provider?: WaAICommonBotProgressIndicatorMetadata_BotPlanningStepMetadata_BotSearchSourceProvider;
  sourceURL?: string;
  title?: string;
}

export interface WaAICommonBotProgressIndicatorMetadata_BotPlanningStepMetadata_BotPlanningSearchSourcesMetadata {
  provider?: WaAICommonBotProgressIndicatorMetadata_BotPlanningStepMetadata_BotPlanningSearchSourcesMetadata_BotPlanningSearchSourceProvider;
  sourceTitle?: string;
  sourceURL?: string;
}

export type WaAICommonBotProgressIndicatorMetadata_BotPlanningStepMetadata_BotPlanningSearchSourcesMetadata_BotPlanningSearchSourceProvider = 0 | 1 | 2 | 3;

export interface WaAICommonBotProgressIndicatorMetadata_BotPlanningStepMetadata_BotPlanningStepSectionMetadata {
  sectionBody?: string;
  sectionTitle?: string;
  sourcesMetadata?: Array<WaAICommonBotProgressIndicatorMetadata_BotPlanningStepMetadata_BotPlanningSearchSourceMetadata>;
}

export type WaAICommonBotProgressIndicatorMetadata_BotPlanningStepMetadata_BotSearchSourceProvider = 0 | 1 | 2 | 3;

export type WaAICommonBotProgressIndicatorMetadata_BotPlanningStepMetadata_PlanningStepStatus = 0 | 1 | 2 | 3;

export interface WaAICommonBotPromotionMessageMetadata {
  buttonTitle?: string;
  promotionType?: WaAICommonBotPromotionMessageMetadata_BotPromotionType;
}

export type WaAICommonBotPromotionMessageMetadata_BotPromotionType = 0 | 1 | 2;

export interface WaAICommonBotPromptSuggestion {
  prompt?: string;
  promptID?: string;
}

export interface WaAICommonBotPromptSuggestions {
  suggestions?: Array<WaAICommonBotPromptSuggestion>;
}

export interface WaAICommonBotPttPromptMetadata {
  transcript?: string;
}

export interface WaAICommonBotQuotaMetadata {
  botFeatureQuotaMetadata?: Array<WaAICommonBotQuotaMetadata_BotFeatureQuotaMetadata>;
}

export interface WaAICommonBotQuotaMetadata_BotFeatureQuotaMetadata {
  expirationTimestamp?: number;
  featureType?: WaAICommonBotQuotaMetadata_BotFeatureQuotaMetadata_BotFeatureType;
  remainingQuota?: number;
}

export type WaAICommonBotQuotaMetadata_BotFeatureQuotaMetadata_BotFeatureType = 0 | 1;

export interface WaAICommonBotReminderMetadata {
  action?: WaAICommonBotReminderMetadata_ReminderAction;
  frequency?: WaAICommonBotReminderMetadata_ReminderFrequency;
  name?: string;
  nextTriggerTimestamp?: number;
  requestMessageKey?: WaCommonMessageKey;
}

export type WaAICommonBotReminderMetadata_ReminderAction = 1 | 2 | 3 | 4;

export type WaAICommonBotReminderMetadata_ReminderFrequency = 1 | 2 | 3 | 4 | 5;

export interface WaAICommonBotRenderingConfigMetadata {
  bloksVersioningID?: string;
  pixelDensity?: number;
}

export interface WaAICommonBotRenderingMetadata {
  keywords?: Array<WaAICommonBotRenderingMetadata_Keyword>;
}

export interface WaAICommonBotRenderingMetadata_Keyword {
  associatedPrompts?: Array<string>;
  value?: string;
}

export interface WaAICommonBotResolvedToolCallMetadata {
  resolutionDataSerialized?: string;
  toolCallID?: string;
}

export interface WaAICommonBotSessionMetadata {
  sessionID?: string;
  sessionSource?: WaAICommonBotSessionSource;
}

export type WaAICommonBotSessionSource = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7;

export interface WaAICommonBotSignatureVerificationMetadata {
  proofs?: Array<WaAICommonBotSignatureVerificationUseCaseProof>;
}

export interface WaAICommonBotSignatureVerificationUseCaseProof {
  certificateChain?: Array<Array<number>>;
  certificateChainSki?: Array<WaAICommonBotSignatureVerificationUseCaseProof_CertificateSKI>;
  signature?: Array<number>;
  useCase?: WaAICommonBotSignatureVerificationUseCaseProof_BotSignatureUseCase;
  version?: number;
}

export type WaAICommonBotSignatureVerificationUseCaseProof_BotSignatureUseCase = 0 | 1 | 2 | 3 | 4 | 5;

export interface WaAICommonBotSignatureVerificationUseCaseProof_CertificateSKI {
  ski?: Array<number>;
  useCase?: WaAICommonBotSignatureVerificationUseCaseProof_BotSignatureUseCase;
}

export interface WaAICommonBotSourcesMetadata {
  sources?: Array<WaAICommonBotSourcesMetadata_BotSourceItem>;
}

export interface WaAICommonBotSourcesMetadata_BotSourceItem {
  citationNumber?: number;
  faviconCDNURL?: string;
  provider?: WaAICommonBotSourcesMetadata_BotSourceItem_SourceProvider;
  sourceProviderURL?: string;
  sourceQuery?: string;
  sourceTitle?: string;
  thumbnailCDNURL?: string;
}

export type WaAICommonBotSourcesMetadata_BotSourceItem_SourceProvider = 0 | 1 | 2 | 3 | 4;

export interface WaAICommonBotSuggestedPromptMetadata {
  promptSuggestions?: WaAICommonBotPromptSuggestions;
  selectedPromptID?: string;
  selectedPromptIndex?: number;
  suggestedPrompts?: Array<string>;
}

export interface WaAICommonBotUnifiedResponseMutation {
  mediaDetailsMetadataList?: Array<WaAICommonBotUnifiedResponseMutation_MediaDetailsMetadata>;
  sbsMetadata?: WaAICommonBotUnifiedResponseMutation_SideBySideMetadata;
}

export interface WaAICommonBotUnifiedResponseMutation_MediaDetailsMetadata {
  ID?: string;
  highResMedia?: WaAICommonBotMediaMetadata;
  previewMedia?: WaAICommonBotMediaMetadata;
}

export interface WaAICommonBotUnifiedResponseMutation_SideBySideMetadata {
  primaryResponseID?: string;
  surveyCtaHasRendered?: boolean;
}

export interface WaAICommonForwardedAIBotMessageInfo {
  botJID?: string;
  botName?: string;
  creatorName?: string;
}

export interface WaAICommonHatchMetadataSync {
  data?: Array<number>;
  requestID?: string;
  timestampMS?: number;
}

export interface WaAICommonInThreadSurveyMetadata {
  feedbackToastText?: string;
  invitationBodyText?: string;
  invitationCtaText?: string;
  invitationCtaURL?: string;
  invitationHeaderText?: string;
  privacyStatementFull?: string;
  privacyStatementParts?: Array<WaAICommonInThreadSurveyMetadata_InThreadSurveyPrivacyStatementPart>;
  questions?: Array<WaAICommonInThreadSurveyMetadata_InThreadSurveyQuestion>;
  requestID?: string;
  simonSessionID?: string;
  simonSurveyID?: string;
  startQuestionIndex?: number;
  surveyContinueButtonText?: string;
  surveySubmitButtonText?: string;
  surveyTitle?: string;
  tessaEvent?: string;
  tessaRootID?: string;
  tessaSessionID?: string;
}

export interface WaAICommonInThreadSurveyMetadata_InThreadSurveyOption {
  numericValue?: number;
  stringValue?: string;
  textTranslated?: string;
}

export interface WaAICommonInThreadSurveyMetadata_InThreadSurveyPrivacyStatementPart {
  URL?: string;
  text?: string;
}

export interface WaAICommonInThreadSurveyMetadata_InThreadSurveyQuestion {
  questionID?: string;
  questionOptions?: Array<WaAICommonInThreadSurveyMetadata_InThreadSurveyOption>;
  questionText?: string;
}

export interface WaAICommonSessionTransparencyMetadata {
  disclaimerText?: string;
  hcaID?: string;
  sessionTransparencyType?: WaAICommonSessionTransparencyType;
}

export type WaAICommonSessionTransparencyType = 0 | 1;

export interface WaAICommonDeprecatedAIRichResponseCodeMetadata {
  codeBlocks?: Array<WaAICommonDeprecatedAIRichResponseCodeMetadata_AIRichResponseCodeBlock>;
  codeLanguage?: string;
}

export interface WaAICommonDeprecatedAIRichResponseCodeMetadata_AIRichResponseCodeBlock {
  codeContent?: string;
  highlightType?: WaAICommonDeprecatedAIRichResponseCodeMetadata_AIRichResponseCodeHighlightType;
}

export type WaAICommonDeprecatedAIRichResponseCodeMetadata_AIRichResponseCodeHighlightType = 0 | 1 | 2 | 3 | 4 | 5;

export interface WaAICommonDeprecatedAIRichResponseContentItemsMetadata {
  contentType?: WaAICommonDeprecatedAIRichResponseContentItemsMetadata_ContentType;
  itemsMetadata?: Array<WaAICommonDeprecatedAIRichResponseContentItemsMetadata_AIRichResponseContentItemMetadata>;
}

export interface WaAICommonDeprecatedAIRichResponseContentItemsMetadata_AIRichResponseContentItemMetadata {
  /** Types that are valid to be assigned to AIRichResponseContentItem: *AIRichResponseContentItemsMetadata_AIRichResponseContentItemMetadata_ReelItem */
  airichResponseContentItem?: unknown;
}

export type WaAICommonDeprecatedAIRichResponseContentItemsMetadata_ContentType = 0 | 1;

export interface WaAICommonDeprecatedAIRichResponseDynamicMetadata {
  URL?: string;
  loopCount?: number;
  type?: WaAICommonDeprecatedAIRichResponseDynamicMetadata_AIRichResponseDynamicMetadataType;
  version?: number;
}

export type WaAICommonDeprecatedAIRichResponseDynamicMetadata_AIRichResponseDynamicMetadataType = 0 | 1 | 2;

export interface WaAICommonDeprecatedAIRichResponseGridImageMetadata {
  gridImageURL?: WaAICommonDeprecatedAIRichResponseImageURL;
  imageURLs?: Array<WaAICommonDeprecatedAIRichResponseImageURL>;
}

export interface WaAICommonDeprecatedAIRichResponseImageURL {
  imageHighResURL?: string;
  imagePreviewURL?: string;
  sourceURL?: string;
}

export interface WaAICommonDeprecatedAIRichResponseInlineImageMetadata {
  alignment?: WaAICommonDeprecatedAIRichResponseInlineImageMetadata_AIRichResponseImageAlignment;
  imageText?: string;
  imageURL?: WaAICommonDeprecatedAIRichResponseImageURL;
  tapLinkURL?: string;
}

export type WaAICommonDeprecatedAIRichResponseInlineImageMetadata_AIRichResponseImageAlignment = 0 | 1 | 2;

export interface WaAICommonDeprecatedAIRichResponseLatexMetadata {
  expressions?: Array<WaAICommonDeprecatedAIRichResponseLatexMetadata_AIRichResponseLatexExpression>;
  text?: string;
}

export interface WaAICommonDeprecatedAIRichResponseLatexMetadata_AIRichResponseLatexExpression {
  URL?: string;
  fontHeight?: number;
  height?: number;
  imageBottomPadding?: number;
  imageLeadingPadding?: number;
  imageTopPadding?: number;
  imageTrailingPadding?: number;
  latexExpression?: string;
  width?: number;
}

export interface WaAICommonDeprecatedAIRichResponseMapMetadata {
  annotations?: Array<WaAICommonDeprecatedAIRichResponseMapMetadata_AIRichResponseMapAnnotation>;
  centerLatitude?: number;
  centerLongitude?: number;
  latitudeDelta?: number;
  longitudeDelta?: number;
  showInfoList?: boolean;
}

export interface WaAICommonDeprecatedAIRichResponseMapMetadata_AIRichResponseMapAnnotation {
  annotationNumber?: number;
  body?: string;
  latitude?: number;
  longitude?: number;
  title?: string;
}

export type WaAICommonDeprecatedAIRichResponseMessageType = 0 | 1;

export interface WaAICommonDeprecatedAIRichResponseSubMessage {
  codeMetadata?: WaAICommonDeprecatedAIRichResponseCodeMetadata;
  contentItemsMetadata?: WaAICommonDeprecatedAIRichResponseContentItemsMetadata;
  dynamicMetadata?: WaAICommonDeprecatedAIRichResponseDynamicMetadata;
  gridImageMetadata?: WaAICommonDeprecatedAIRichResponseGridImageMetadata;
  imageMetadata?: WaAICommonDeprecatedAIRichResponseInlineImageMetadata;
  latexMetadata?: WaAICommonDeprecatedAIRichResponseLatexMetadata;
  mapMetadata?: WaAICommonDeprecatedAIRichResponseMapMetadata;
  messageText?: string;
  messageType?: WaAICommonDeprecatedAIRichResponseSubMessageType;
  tableMetadata?: WaAICommonDeprecatedAIRichResponseTableMetadata;
}

export type WaAICommonDeprecatedAIRichResponseSubMessageType = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9;

export interface WaAICommonDeprecatedAIRichResponseTableMetadata {
  rows?: Array<WaAICommonDeprecatedAIRichResponseTableMetadata_AIRichResponseTableRow>;
  title?: string;
}

export interface WaAICommonDeprecatedAIRichResponseTableMetadata_AIRichResponseTableRow {
  isHeading?: boolean;
  items?: Array<string>;
}

export type WaAdvADVEncryptionType = 0 | 1;

export interface WaAeaNonE2EEAttestation {
  accountType?: WaAeaNonE2EEAttestation_AccountType;
}

export type WaAeaNonE2EEAttestation_AccountType = 0 | 1 | 2;

export interface WaCommonACP2Setting {
  enabled?: boolean;
  initiatedByMe?: boolean;
  settingTimestamp?: number;
  trigger?: WaCommonLimitSharing_Trigger;
}

export interface WaCommonLimitSharing {
  initiatedByMe?: boolean;
  limitSharingSettingTimestamp?: number;
  sharingLimited?: boolean;
  trigger?: WaCommonLimitSharing_Trigger;
}

export type WaCommonLimitSharing_Trigger = 0 | 1 | 2 | 3;

export interface WaCommonMessageKey {
  ID?: string;
  fromMe?: boolean;
  participant?: string;
  remoteJID?: string;
}

export interface WaCompanionRegDeviceProps_HistorySyncConfig {
  completeOnDemandReady?: boolean;
  fullSyncDaysLimit?: number;
  fullSyncSizeMbLimit?: number;
  initialSyncMaxMessagesPerChat?: number;
  inlineInitialPayloadInE2EeMsg?: boolean;
  onDemandReady?: boolean;
  recentSyncDaysLimit?: number;
  storageQuotaMb?: number;
  supportAddOnHistorySyncMigration?: boolean;
  supportBizHostedMsg?: boolean;
  supportBotUserAgentChatHistory?: boolean;
  supportCagReactionsAndPolls?: boolean;
  supportCallLogHistory?: boolean;
  supportFbidBotChatHistory?: boolean;
  supportGroupHistory?: boolean;
  supportGuestChat?: boolean;
  supportHatchHistory?: boolean;
  supportHostedGroupMsg?: boolean;
  supportInlineContacts?: boolean;
  supportManusHistory?: boolean;
  supportMessageAssociation?: boolean;
  supportRecentSyncChunkMessageCountTuning?: boolean;
  supportedBotChannelFbids?: Array<string>;
  thumbnailSyncDaysLimit?: number;
}

export interface WaE2EAIQueryFanout {
  message?: WaE2EMessage;
  messageKey?: WaCommonMessageKey;
  timestamp?: number;
}

export interface WaE2EAIRichResponseMessage {
  contextInfo?: WaE2EContextInfo;
  messageType?: WaAICommonDeprecatedAIRichResponseMessageType;
  originalRecipientMetadata?: WaAICommonAIRichResponseUnifiedResponse;
  submessages?: Array<WaAICommonDeprecatedAIRichResponseSubMessage>;
  unifiedResponse?: WaAICommonAIRichResponseUnifiedResponse;
}

export interface WaE2EActionLink {
  URL?: string;
  buttonTitle?: string;
}

export interface WaE2EAlbumMessage {
  contextInfo?: WaE2EContextInfo;
  expectedImageCount?: number;
  expectedVideoCount?: number;
}

export interface WaE2EAppStateFatalExceptionNotification {
  collectionNames?: Array<string>;
  timestamp?: number;
}

export interface WaE2EAppStateSyncKey {
  keyData?: WaE2EAppStateSyncKeyData;
  keyID?: WaE2EAppStateSyncKeyId;
}

export interface WaE2EAppStateSyncKeyData {
  fingerprint?: WaE2EAppStateSyncKeyFingerprint;
  keyData?: Array<number>;
  timestamp?: number;
}

export interface WaE2EAppStateSyncKeyFingerprint {
  currentIndex?: number;
  deviceIndexes?: Array<number>;
  rawID?: number;
}

export interface WaE2EAppStateSyncKeyId {
  keyID?: Array<number>;
}

export interface WaE2EAppStateSyncKeyRequest {
  keyIDs?: Array<WaE2EAppStateSyncKeyId>;
}

export interface WaE2EAppStateSyncKeyShare {
  keys?: Array<WaE2EAppStateSyncKey>;
}

export interface WaE2EAudioMessage {
  PTT?: boolean;
  URL?: string;
  accessibilityLabel?: string;
  backgroundArgb?: number;
  contextInfo?: WaE2EContextInfo;
  directPath?: string;
  fileEncSHA256?: Array<number>;
  fileLength?: number;
  fileSHA256?: Array<number>;
  mediaKey?: Array<number>;
  mediaKeyTimestamp?: number;
  mimetype?: string;
  seconds?: number;
  streamingSidecar?: Array<number>;
  viewOnce?: boolean;
  waveform?: Array<number>;
}

export interface WaE2EBCallMessage {
  caption?: string;
  masterKey?: Array<number>;
  mediaType?: WaE2EBCallMessage_MediaType;
  sessionID?: string;
}

export type WaE2EBCallMessage_MediaType = 0 | 1 | 2;

export interface WaE2EBotHistoryShareSyncMetadata {
  botJID?: string;
  historyShareCutoffTimestamp?: number;
  historyShareMessages?: Array<WaE2EHistoryShareMessageEntry>;
}

export interface WaE2EButtonsMessage {
  buttons?: Array<WaE2EButtonsMessage_Button>;
  contentText?: string;
  contextInfo?: WaE2EContextInfo;
  footerText?: string;
  /** Types that are valid to be assigned to Header: *ButtonsMessage_Text *ButtonsMessage_DocumentMessage *ButtonsMessage_ImageMessage *ButtonsMessage_VideoMessage *ButtonsMessage_LocationMessage */
  header?: unknown;
  headerType?: WaE2EButtonsMessage_HeaderType;
}

export interface WaE2EButtonsMessage_Button {
  buttonID?: string;
  buttonText?: WaE2EButtonsMessage_Button_ButtonText;
  nativeFlowInfo?: WaE2EButtonsMessage_Button_NativeFlowInfo;
  type?: WaE2EButtonsMessage_Button_Type;
}

export interface WaE2EButtonsMessage_Button_ButtonText {
  displayText?: string;
}

export interface WaE2EButtonsMessage_Button_NativeFlowInfo {
  name?: string;
  paramsJSON?: string;
}

export type WaE2EButtonsMessage_Button_Type = 0 | 1 | 2;

export type WaE2EButtonsMessage_HeaderType = 0 | 1 | 2 | 3 | 4 | 5 | 6;

export interface WaE2EButtonsResponseMessage {
  contextInfo?: WaE2EContextInfo;
  /** Types that are valid to be assigned to Response: *ButtonsResponseMessage_SelectedDisplayText */
  response?: unknown;
  selectedButtonID?: string;
  type?: WaE2EButtonsResponseMessage_Type;
}

export type WaE2EButtonsResponseMessage_Type = 0 | 1;

export interface WaE2ECall {
  callEntryPoint?: number;
  callKey?: Array<number>;
  callReason?: string;
  contextInfo?: WaE2EContextInfo;
  conversionData?: Array<number>;
  conversionDelaySeconds?: number;
  conversionSource?: string;
  ctwaPayload?: Array<number>;
  ctwaSignals?: string;
  deeplinkPayload?: string;
  messageContextInfo?: WaE2EMessageContextInfo;
  nativeFlowCallButtonPayload?: string;
}

export interface WaE2ECallLogMessage {
  callOutcome?: WaE2ECallLogMessage_CallOutcome;
  callType?: WaE2ECallLogMessage_CallType;
  durationSecs?: number;
  isVideo?: boolean;
  participants?: Array<WaE2ECallLogMessage_CallParticipant>;
}

export type WaE2ECallLogMessage_CallOutcome = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7;

export interface WaE2ECallLogMessage_CallParticipant {
  JID?: string;
  callOutcome?: WaE2ECallLogMessage_CallOutcome;
}

export type WaE2ECallLogMessage_CallType = 0 | 1 | 2;

export interface WaE2ECancelPaymentRequestMessage {
  key?: WaCommonMessageKey;
}

export interface WaE2EChat {
  ID?: string;
  displayName?: string;
}

export interface WaE2EChatThemeSetting {
  clearTheme?: boolean;
  colorSchemeID?: string;
  settingTimestampMS?: number;
  /** Types that are valid to be assigned to Wallpaper: *ChatThemeSetting_DefaultWallpaper *ChatThemeSetting_SolidColor *ChatThemeSetting_StockImage *ChatThemeSetting_CustomImage *ChatThemeSetting_AnimatedW */
  wallpaper?: unknown;
}

export interface WaE2ECloudAPIThreadControlNotification {
  consumerLid?: string;
  consumerPhoneNumber?: string;
  notificationContent?: WaE2ECloudAPIThreadControlNotification_CloudAPIThreadControlNotificationContent;
  senderNotificationTimestampMS?: number;
  shouldSuppressNotification?: boolean;
  status?: WaE2ECloudAPIThreadControlNotification_CloudAPIThreadControl;
}

export type WaE2ECloudAPIThreadControlNotification_CloudAPIThreadControl = 0 | 1 | 2 | 3;

export interface WaE2ECloudAPIThreadControlNotification_CloudAPIThreadControlNotificationContent {
  extraJSON?: string;
  handoffNotificationText?: string;
}

export interface WaE2ECoexConnectionDescriptor {
  product?: string;
  providerID?: number;
}

export interface WaE2ECommentMessage {
  message?: WaE2EMessage;
  targetMessageKey?: WaCommonMessageKey;
}

export interface WaE2EConditionalRevealMessage {
  conditionalRevealMessageType?: WaE2EConditionalRevealMessage_ConditionalRevealMessageType;
  encIV?: Array<number>;
  encPayload?: Array<number>;
  revealKeyID?: string;
}

export type WaE2EConditionalRevealMessage_ConditionalRevealMessageType = 0 | 1;

export interface WaE2EContactMessage {
  contextInfo?: WaE2EContextInfo;
  displayName?: string;
  isSelfContact?: boolean;
  vcard?: string;
}

export interface WaE2EContactsArrayMessage {
  contacts?: Array<WaE2EContactMessage>;
  contextInfo?: WaE2EContextInfo;
  displayName?: string;
}

export interface WaE2EContextInfo {
  actionLink?: WaE2EActionLink;
  afterReadDuration?: number;
  aiProvenance?: WaAICommonAIProvenance;
  alwaysShowAdAttribution?: boolean;
  botMessageSharingInfo?: WaAICommonBotMessageSharingInfo;
  businessInteractionPills?: WaE2EContextInfo_BusinessInteractionPills;
  businessMessageForwardInfo?: WaE2EContextInfo_BusinessMessageForwardInfo;
  conversionData?: Array<number>;
  conversionDelaySeconds?: number;
  conversionSource?: string;
  crossAppSource?: WaE2EContextInfo_CrossAppSource;
  ctwaPayload?: Array<number>;
  ctwaSignals?: string;
  dataSharingContext?: WaE2EContextInfo_DataSharingContext;
  disappearingMode?: WaE2EDisappearingMode;
  entryPointConversionApp?: string;
  entryPointConversionDelaySeconds?: number;
  entryPointConversionExternalMedium?: string;
  entryPointConversionExternalSource?: string;
  entryPointConversionSource?: string;
  ephemeralSettingTimestamp?: number;
  ephemeralSharedSecret?: Array<number>;
  experienceIDs?: Array<number>;
  expiration?: number;
  externalAdReply?: WaE2EContextInfo_ExternalAdReplyInfo;
  featureEligibilities?: WaE2EContextInfo_FeatureEligibilities;
  forwardOrigin?: WaE2EContextInfo_ForwardOrigin;
  forwardedAiBotMessageInfo?: WaAICommonForwardedAIBotMessageInfo;
  forwardedNewsletterMessageInfo?: WaE2EContextInfo_ForwardedNewsletterMessageInfo;
  forwardingScore?: number;
  groupMentions?: Array<WaE2EGroupMention>;
  groupSubject?: string;
  instagramThreadLink?: WaE2EContextInfo_InstagramThreadLink;
  isForwarded?: boolean;
  isGroupStatus?: boolean;
  isQuestion?: boolean;
  isSampled?: boolean;
  isSpoiler?: boolean;
  mediaDomainInfo?: WaE2EMediaDomainInfo;
  memberLabel?: WaE2EMemberLabel;
  mentionedJID?: Array<string>;
  nonJIDMentions?: number;
  pairedMediaType?: WaE2EContextInfo_PairedMediaType;
  parentGroupJID?: string;
  partiallySelectedContent?: WaE2EContextInfo_PartiallySelectedContent;
  participant?: string;
  partnerDeepLinkToken?: string;
  placeholderKey?: WaCommonMessageKey;
  posterStatusID?: string;
  questionReplyQuotedMessage?: WaE2EContextInfo_QuestionReplyQuotedMessage;
  quotedAd?: WaE2EContextInfo_AdReplyInfo;
  quotedMessage?: WaE2EMessage;
  quotedType?: WaE2EContextInfo_QuotedType;
  rankingVersion?: number;
  remoteJID?: string;
  smbClientCampaignID?: string;
  smbServerCampaignID?: string;
  stanzaID?: string;
  statusAttributionType?: WaE2EContextInfo_StatusAttributionType;
  statusAttributions?: Array<WaStatusAttributionsStatusAttribution>;
  statusAudienceMetadata?: WaE2EContextInfo_StatusAudienceMetadata;
  statusSourceType?: WaE2EContextInfo_StatusSourceType;
  trustBannerAction?: number;
  trustBannerType?: string;
  urlTrackingMap?: WaE2EUrlTrackingMap;
  utm?: WaE2EContextInfo_UTMInfo;
}

export interface WaE2EContextInfo_AdReplyInfo {
  JPEGThumbnail?: Array<number>;
  advertiserName?: string;
  caption?: string;
  mediaType?: WaE2EContextInfo_AdReplyInfo_MediaType;
}

export type WaE2EContextInfo_AdReplyInfo_MediaType = 0 | 1 | 2;

export interface WaE2EContextInfo_BusinessInteractionPills {
  businessJID?: string;
  entryPoint?: WaE2EContextInfo_BusinessInteractionPills_EntryPoint;
  pills?: Array<WaE2EContextInfo_BusinessInteractionPills_Pill>;
  signatureEnvelope?: WaAICommonBotSignatureVerificationMetadata;
  signedPayload?: Array<number>;
  unauthenticatedBusinessMetadata?: WaE2EContextInfo_BusinessInteractionPills_UnauthenticatedBusinessMetadata;
}

export type WaE2EContextInfo_BusinessInteractionPills_EntryPoint = 0 | 1 | 2 | 3 | 4 | 5;

export interface WaE2EContextInfo_BusinessInteractionPills_Pill {
  actionURL?: string;
  pillType?: WaE2EContextInfo_BusinessInteractionPills_PillType;
}

export type WaE2EContextInfo_BusinessInteractionPills_PillType = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 12;

export interface WaE2EContextInfo_BusinessInteractionPills_UnauthenticatedBusinessMetadata {
  businessCategory?: string;
  businessIsOpen?: boolean;
  businessIsOpenSnapshotMS?: number;
  businessName?: string;
}

export interface WaE2EContextInfo_BusinessMessageForwardInfo {
  businessOwnerJID?: string;
}

export type WaE2EContextInfo_CrossAppSource = 0 | 1 | 2;

export interface WaE2EContextInfo_DataSharingContext {
  dataSharingFlags?: number;
  encryptedSignalTokenConsented?: string;
  parameters?: Array<WaE2EContextInfo_DataSharingContext_Parameters>;
  showMmDisclosure?: boolean;
}

export interface WaE2EContextInfo_DataSharingContext_Parameters {
  contents?: WaE2EContextInfo_DataSharingContext_Parameters;
  floatData?: number;
  intData?: number;
  key?: string;
  stringData?: string;
}

export interface WaE2EContextInfo_ExternalAdReplyInfo {
  adContextPreviewDismissed?: boolean;
  adPreviewURL?: string;
  adType?: WaE2EContextInfo_ExternalAdReplyInfo_AdType;
  agmHeaderInteractionStrategy?: number;
  agmSubtitleStrategy?: number;
  agmThumbnailStrategy?: number;
  agmTitleStrategy?: number;
  automatedGreetingMessageCtaType?: string;
  automatedGreetingMessageShown?: boolean;
  body?: string;
  clickToWhatsappCall?: boolean;
  containsAutoReply?: boolean;
  containsCtwaFlowsAutoLabel?: boolean;
  containsCtwaFlowsAutoReply?: boolean;
  containsCtwaPromo?: boolean;
  ctaPayload?: string;
  ctwaClid?: string;
  ctwaPromoAdEntryID?: string;
  ctwaPromoAdgroupID?: string;
  ctwaPromoOfferID?: string;
  ctwaPromoResponseExpiresAtSeconds?: number;
  ctwaPromoResponseID?: string;
  ctwaPromoSchemaVersion?: number;
  disableNudge?: boolean;
  greetingMessageBody?: string;
  mediaType?: WaE2EContextInfo_ExternalAdReplyInfo_MediaType;
  mediaURL?: string;
  originalImageURL?: string;
  productID?: string;
  ref?: string;
  renderLargerThumbnail?: boolean;
  showAdAttribution?: boolean;
  sourceApp?: string;
  sourceID?: string;
  sourceType?: string;
  sourceURL?: string;
  thumbnail?: Array<number>;
  thumbnailURL?: string;
  title?: string;
  wtwaAdFormat?: boolean;
  wtwaWebsiteURL?: string;
}

export type WaE2EContextInfo_ExternalAdReplyInfo_AdType = 0 | 1;

export type WaE2EContextInfo_ExternalAdReplyInfo_MediaType = 0 | 1 | 2;

export interface WaE2EContextInfo_FeatureEligibilities {
  canBeReshared?: boolean;
  canReceiveMultiReact?: boolean;
  canRequestFeedback?: boolean;
  cannotBeRanked?: boolean;
  cannotBeReactedTo?: boolean;
}

export type WaE2EContextInfo_ForwardOrigin = 0 | 1 | 2 | 3 | 4 | 5;

export interface WaE2EContextInfo_ForwardedNewsletterMessageInfo {
  accessibilityText?: string;
  contentType?: WaE2EContextInfo_ForwardedNewsletterMessageInfo_ContentType;
  newsletterJID?: string;
  newsletterName?: string;
  profileName?: string;
  serverMessageID?: number;
}

export type WaE2EContextInfo_ForwardedNewsletterMessageInfo_ContentType = 1 | 2 | 3;

export interface WaE2EContextInfo_InstagramThreadLink {
  URL?: string;
}

export type WaE2EContextInfo_PairedMediaType = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 12;

export interface WaE2EContextInfo_PartiallySelectedContent {
  text?: string;
}

export interface WaE2EContextInfo_QuestionReplyQuotedMessage {
  quotedQuestion?: WaE2EMessage;
  quotedResponse?: WaE2EMessage;
  serverQuestionID?: number;
}

export type WaE2EContextInfo_QuotedType = 0 | 1;

export type WaE2EContextInfo_StatusAttributionType = 0 | 1 | 2 | 3 | 4;

export interface WaE2EContextInfo_StatusAudienceMetadata {
  audienceType?: WaE2EContextInfo_StatusAudienceMetadata_AudienceType;
  listEmoji?: string;
  listName?: string;
}

export type WaE2EContextInfo_StatusAudienceMetadata_AudienceType = 0 | 1;

export type WaE2EContextInfo_StatusSourceType = 0 | 1 | 2 | 3 | 4 | 5;

export interface WaE2EContextInfo_UTMInfo {
  utmCampaign?: string;
  utmSource?: string;
}

export interface WaE2EDeclinePaymentRequestMessage {
  key?: WaCommonMessageKey;
}

export interface WaE2EDeviceListMetadata {
  receiverAccountType?: WaAdvADVEncryptionType;
  recipientKeyHash?: Array<number>;
  recipientKeyIndexes?: Array<number>;
  recipientTimestamp?: number;
  senderAccountType?: WaAdvADVEncryptionType;
  senderKeyHash?: Array<number>;
  senderKeyIndexes?: Array<number>;
  senderTimestamp?: number;
}

export interface WaE2EDeviceSentMessage {
  destinationJID?: string;
  message?: WaE2EMessage;
  phash?: string;
}

export interface WaE2EDisappearingMode {
  initiatedByMe?: boolean;
  initiator?: WaE2EDisappearingMode_Initiator;
  initiatorDeviceJID?: string;
  trigger?: WaE2EDisappearingMode_Trigger;
}

export type WaE2EDisappearingMode_Initiator = 0 | 1 | 2 | 3;

export type WaE2EDisappearingMode_Trigger = 0 | 1 | 2 | 3 | 4 | 5;

export interface WaE2EDocumentMessage {
  JPEGThumbnail?: Array<number>;
  URL?: string;
  accessibilityLabel?: string;
  caption?: string;
  contactVcard?: boolean;
  contextInfo?: WaE2EContextInfo;
  directPath?: string;
  fileEncSHA256?: Array<number>;
  fileLength?: number;
  fileName?: string;
  fileSHA256?: Array<number>;
  mediaKey?: Array<number>;
  mediaKeyTimestamp?: number;
  mimetype?: string;
  pageCount?: number;
  thumbnailDirectPath?: string;
  thumbnailEncSHA256?: Array<number>;
  thumbnailHeight?: number;
  thumbnailSHA256?: Array<number>;
  thumbnailWidth?: number;
  title?: string;
}

export interface WaE2EEmbeddedContent {
  /** Types that are valid to be assigned to Content: *EmbeddedContent_EmbeddedMessage *EmbeddedContent_EmbeddedMusic */
  content?: unknown;
}

export interface WaE2EEmbeddedMusic {
  artistAttribution?: string;
  artworkDirectPath?: string;
  artworkEncSHA256?: Array<number>;
  artworkMediaKey?: Array<number>;
  artworkSHA256?: Array<number>;
  author?: string;
  countryBlocklist?: Array<number>;
  derivedContentStartTimeInMS?: number;
  isExplicit?: boolean;
  musicContentMediaID?: string;
  musicSongStartTimeInMS?: number;
  overlapDurationInMS?: number;
  songID?: string;
  title?: string;
}

export interface WaE2EEncCommentMessage {
  encIV?: Array<number>;
  encPayload?: Array<number>;
  targetMessageKey?: WaCommonMessageKey;
}

export interface WaE2EEncEventResponseMessage {
  encIV?: Array<number>;
  encPayload?: Array<number>;
  eventCreationMessageKey?: WaCommonMessageKey;
}

export interface WaE2EEncReactionMessage {
  encIV?: Array<number>;
  encPayload?: Array<number>;
  targetMessageKey?: WaCommonMessageKey;
}

export interface WaE2EEventInviteMessage {
  JPEGThumbnail?: Array<number>;
  callLink?: string;
  caption?: string;
  contextInfo?: WaE2EContextInfo;
  coverImageHandle?: string;
  endTime?: number;
  eventID?: string;
  eventTitle?: string;
  isCanceled?: boolean;
  lastUpdatedTSUsec?: number;
  locationName?: string;
  startTime?: number;
  status?: WaE2EEventInviteMessage_EventStatus;
}

export type WaE2EEventInviteMessage_EventStatus = 0 | 1 | 2 | 3 | 4 | 5 | 6;

export interface WaE2EEventMessage {
  contextInfo?: WaE2EContextInfo;
  description?: string;
  endTime?: number;
  extraGuestsAllowed?: boolean;
  hasReminder?: boolean;
  isCanceled?: boolean;
  isScheduleCall?: boolean;
  joinLink?: string;
  location?: WaE2ELocationMessage;
  name?: string;
  reminderOffsetSec?: number;
  startTime?: number;
}

export interface WaE2EExtendedTextMessage {
  JPEGThumbnail?: Array<number>;
  backgroundArgb?: number;
  contextInfo?: WaE2EContextInfo;
  description?: string;
  doNotPlayInline?: boolean;
  endCardTiles?: Array<WaE2EVideoEndCard>;
  faviconMmsMetadata?: WaE2EMMSThumbnailMetadata;
  font?: WaE2EExtendedTextMessage_FontType;
  inviteLinkGroupType?: WaE2EExtendedTextMessage_InviteLinkGroupType;
  inviteLinkGroupTypeV2?: WaE2EExtendedTextMessage_InviteLinkGroupType;
  inviteLinkParentGroupSubjectV2?: string;
  inviteLinkParentGroupThumbnailV2?: Array<number>;
  linkPreviewMetadata?: WaE2ELinkPreviewMetadata;
  matchedText?: string;
  mediaKey?: Array<number>;
  mediaKeyTimestamp?: number;
  musicMetadata?: WaE2EEmbeddedMusic;
  paymentExtendedMetadata?: WaE2EPaymentExtendedMetadata;
  paymentLinkMetadata?: WaE2EPaymentLinkMetadata;
  previewType?: WaE2EExtendedTextMessage_PreviewType;
  text?: string;
  textArgb?: number;
  thumbnailDirectPath?: string;
  thumbnailEncSHA256?: Array<number>;
  thumbnailHeight?: number;
  thumbnailSHA256?: Array<number>;
  thumbnailWidth?: number;
  title?: string;
  videoContentURL?: string;
  videoHeight?: number;
  videoWidth?: number;
  viewOnce?: boolean;
}

export type WaE2EExtendedTextMessage_FontType = 0 | 1 | 2 | 6 | 7 | 8 | 9 | 10;

export type WaE2EExtendedTextMessage_InviteLinkGroupType = 0 | 1 | 2 | 3;

export type WaE2EExtendedTextMessage_PreviewType = 0 | 1 | 4 | 5 | 6 | 7;

export interface WaE2EFullHistorySyncOnDemandConfig {
  historyDurationDays?: number;
  historyFromTimestamp?: number;
}

export interface WaE2EFullHistorySyncOnDemandRequestMetadata {
  businessProduct?: string;
  connection?: WaE2ECoexConnectionDescriptor;
  opaqueClientData?: Array<number>;
  requestID?: string;
}

export interface WaE2EFutureProofMessage {
  message?: WaE2EMessage;
}

export interface WaE2EGroupInviteMessage {
  JPEGThumbnail?: Array<number>;
  caption?: string;
  contextInfo?: WaE2EContextInfo;
  groupJID?: string;
  groupName?: string;
  groupType?: WaE2EGroupInviteMessage_GroupType;
  inviteCode?: string;
  inviteExpiration?: number;
}

export type WaE2EGroupInviteMessage_GroupType = 0 | 1;

export interface WaE2EGroupMention {
  groupJID?: string;
  groupSubject?: string;
}

export interface WaE2EGroupRootKeyShare {
  keys?: Array<WaE2EGroupRootKeyShareEntry>;
}

export interface WaE2EGroupRootKeyShareEntry {
  createdTimestampMS?: number;
  expiryTimestampMS?: number;
  groupRootKey?: Array<number>;
  keyID?: string;
}

export interface WaE2EHighlyStructuredMessage {
  deterministicLc?: string;
  deterministicLg?: string;
  elementName?: string;
  fallbackLc?: string;
  fallbackLg?: string;
  hydratedHsm?: WaE2ETemplateMessage;
  localizableParams?: Array<WaE2EHighlyStructuredMessage_HSMLocalizableParameter>;
  namespace?: string;
  params?: Array<string>;
}

export interface WaE2EHighlyStructuredMessage_HSMLocalizableParameter {
  default?: string;
  /** Types that are valid to be assigned to ParamOneof: *HighlyStructuredMessage_HSMLocalizableParameter_Currency *HighlyStructuredMessage_HSMLocalizableParameter_DateTime */
  paramOneof?: unknown;
}

export interface WaE2EHistoryShareMessageEntry {
  messageSecretProof?: Array<number>;
  stanzaID?: string;
}

export interface WaE2EHistorySyncMessageAccessStatus {
  completeAccessGranted?: boolean;
}

export interface WaE2EHistorySyncNotification {
  chunkOrder?: number;
  directPath?: string;
  encHandle?: string;
  fileEncSHA256?: Array<number>;
  fileLength?: number;
  fileSHA256?: Array<number>;
  fullHistorySyncOnDemandRequestMetadata?: WaE2EFullHistorySyncOnDemandRequestMetadata;
  initialHistBootstrapInlinePayload?: Array<number>;
  mediaKey?: Array<number>;
  messageAccessStatus?: WaE2EHistorySyncMessageAccessStatus;
  oldestMsgInChunkTimestampSec?: number;
  originalMessageID?: string;
  peerDataRequestSessionID?: string;
  progress?: number;
  syncType?: WaE2EHistorySyncType;
}

export type WaE2EHistorySyncType = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8;

export interface WaE2EHydratedTemplateButton {
  /** Types that are valid to be assigned to HydratedButton: *HydratedTemplateButton_QuickReplyButton *HydratedTemplateButton_UrlButton *HydratedTemplateButton_CallButton */
  hydratedButton?: unknown;
  index?: number;
}

export interface WaE2EImageMessage {
  JPEGThumbnail?: Array<number>;
  URL?: string;
  accessibilityLabel?: string;
  annotations?: Array<WaE2EInteractiveAnnotation>;
  caption?: string;
  contextInfo?: WaE2EContextInfo;
  directPath?: string;
  experimentGroupID?: number;
  fileEncSHA256?: Array<number>;
  fileLength?: number;
  fileSHA256?: Array<number>;
  firstScanLength?: number;
  firstScanSidecar?: Array<number>;
  height?: number;
  imageSourceType?: WaE2EImageMessage_ImageSourceType;
  interactiveAnnotations?: Array<WaE2EInteractiveAnnotation>;
  mediaKey?: Array<number>;
  mediaKeyTimestamp?: number;
  midQualityFileEncSHA256?: Array<number>;
  midQualityFileSHA256?: Array<number>;
  mimetype?: string;
  qrURL?: string;
  scanLengths?: Array<number>;
  scansSidecar?: Array<number>;
  staticURL?: string;
  thumbnailDirectPath?: string;
  thumbnailEncSHA256?: Array<number>;
  thumbnailSHA256?: Array<number>;
  viewOnce?: boolean;
  width?: number;
}

export type WaE2EImageMessage_ImageSourceType = 0 | 1 | 2 | 3;

export interface WaE2EInitialSecurityNotificationSettingSync {
  securityNotificationEnabled?: boolean;
}

export type WaE2EInsightDeliveryState = 0 | 1 | 2 | 3 | 4;

export interface WaE2EInteractiveAnnotation {
  /** Types that are valid to be assigned to Action: *InteractiveAnnotation_Location *InteractiveAnnotation_Newsletter *InteractiveAnnotation_EmbeddedAction *InteractiveAnnotation_TapAction */
  action?: unknown;
  embeddedContent?: WaE2EEmbeddedContent;
  polygonVertices?: Array<WaE2EPoint>;
  shouldSkipConfirmation?: boolean;
  statusLinkType?: WaE2EInteractiveAnnotation_StatusLinkType;
}

export type WaE2EInteractiveAnnotation_StatusLinkType = 1 | 2 | 3;

export interface WaE2EInteractiveMessage {
  bloksWidget?: WaE2EInteractiveMessage_BloksWidget;
  body?: WaE2EInteractiveMessage_Body;
  contextInfo?: WaE2EContextInfo;
  footer?: WaE2EInteractiveMessage_Footer;
  header?: WaE2EInteractiveMessage_Header;
  /** Types that are valid to be assigned to InteractiveMessage: *InteractiveMessage_ShopStorefrontMessage *InteractiveMessage_CollectionMessage_ *InteractiveMessage_NativeFlowMessage_ *InteractiveMessage_C */
  interactiveMessage?: unknown;
  urlTrackingMap?: WaE2EUrlTrackingMap;
}

export interface WaE2EInteractiveMessage_BloksWidget {
  data?: string;
  fallback?: string;
  type?: string;
  uuid?: string;
}

export interface WaE2EInteractiveMessage_Body {
  text?: string;
}

export interface WaE2EInteractiveMessage_Footer {
  hasMediaAttachment?: boolean;
  /** Types that are valid to be assigned to Media: *InteractiveMessage_Footer_AudioMessage */
  media?: unknown;
  text?: string;
}

export interface WaE2EInteractiveMessage_Header {
  bloksWidget?: WaE2EInteractiveMessage_BloksWidget;
  hasMediaAttachment?: boolean;
  /** Types that are valid to be assigned to Media: *InteractiveMessage_Header_DocumentMessage *InteractiveMessage_Header_ImageMessage *InteractiveMessage_Header_JPEGThumbnail *InteractiveMessage_Header_Vid */
  media?: unknown;
  subtitle?: string;
  title?: string;
}

export interface WaE2EInteractiveResponseMessage {
  body?: WaE2EInteractiveResponseMessage_Body;
  contextInfo?: WaE2EContextInfo;
  /** Types that are valid to be assigned to InteractiveResponseMessage: *InteractiveResponseMessage_NativeFlowResponseMessage_ */
  interactiveResponseMessage?: unknown;
}

export interface WaE2EInteractiveResponseMessage_Body {
  format?: WaE2EInteractiveResponseMessage_Body_Format;
  text?: string;
}

export type WaE2EInteractiveResponseMessage_Body_Format = 0 | 1;

export interface WaE2EInvoiceMessage {
  attachmentDirectPath?: string;
  attachmentFileEncSHA256?: Array<number>;
  attachmentFileSHA256?: Array<number>;
  attachmentJPEGThumbnail?: Array<number>;
  attachmentMediaKey?: Array<number>;
  attachmentMediaKeyTimestamp?: number;
  attachmentMimetype?: string;
  attachmentType?: WaE2EInvoiceMessage_AttachmentType;
  note?: string;
  token?: string;
}

export type WaE2EInvoiceMessage_AttachmentType = 0 | 1;

export interface WaE2EKeepInChatMessage {
  keepType?: WaE2EKeepType;
  key?: WaCommonMessageKey;
  timestampMS?: number;
}

export type WaE2EKeepType = 0 | 1 | 2;

export interface WaE2ELIDMigrationMappingSyncMessage {
  encodedMappingPayload?: Array<number>;
}

export interface WaE2ELinkPreviewMetadata {
  fbExperimentID?: number;
  linkInlineVideoMuted?: boolean;
  linkMediaDuration?: number;
  musicMetadata?: WaE2EEmbeddedMusic;
  paymentLinkMetadata?: WaE2EPaymentLinkMetadata;
  socialMediaPostType?: WaE2ELinkPreviewMetadata_SocialMediaPostType;
  urlMetadata?: WaE2EURLMetadata;
  videoContentCaption?: string;
  videoContentURL?: string;
}

export type WaE2ELinkPreviewMetadata_SocialMediaPostType = 0 | 1 | 2 | 3 | 4 | 5;

export interface WaE2EListMessage {
  buttonText?: string;
  contextInfo?: WaE2EContextInfo;
  description?: string;
  footerText?: string;
  listType?: WaE2EListMessage_ListType;
  productListInfo?: WaE2EListMessage_ProductListInfo;
  sections?: Array<WaE2EListMessage_Section>;
  title?: string;
}

export type WaE2EListMessage_ListType = 0 | 1 | 2;

export interface WaE2EListMessage_Product {
  productID?: string;
}

export interface WaE2EListMessage_ProductListHeaderImage {
  JPEGThumbnail?: Array<number>;
  productID?: string;
}

export interface WaE2EListMessage_ProductListInfo {
  businessOwnerJID?: string;
  headerImage?: WaE2EListMessage_ProductListHeaderImage;
  productSections?: Array<WaE2EListMessage_ProductSection>;
}

export interface WaE2EListMessage_ProductSection {
  products?: Array<WaE2EListMessage_Product>;
  title?: string;
}

export interface WaE2EListMessage_Row {
  description?: string;
  rowID?: string;
  title?: string;
}

export interface WaE2EListMessage_Section {
  rows?: Array<WaE2EListMessage_Row>;
  title?: string;
}

export interface WaE2EListResponseMessage {
  contextInfo?: WaE2EContextInfo;
  description?: string;
  listType?: WaE2EListResponseMessage_ListType;
  singleSelectReply?: WaE2EListResponseMessage_SingleSelectReply;
  title?: string;
}

export type WaE2EListResponseMessage_ListType = 0 | 1;

export interface WaE2EListResponseMessage_SingleSelectReply {
  selectedRowID?: string;
}

export interface WaE2ELiveLocationMessage {
  JPEGThumbnail?: Array<number>;
  accuracyInMeters?: number;
  caption?: string;
  contextInfo?: WaE2EContextInfo;
  degreesClockwiseFromMagneticNorth?: number;
  degreesLatitude?: number;
  degreesLongitude?: number;
  sequenceNumber?: number;
  speedInMps?: number;
  timeOffset?: number;
}

export interface WaE2ELocationMessage {
  JPEGThumbnail?: Array<number>;
  URL?: string;
  accuracyInMeters?: number;
  address?: string;
  comment?: string;
  contextInfo?: WaE2EContextInfo;
  degreesClockwiseFromMagneticNorth?: number;
  degreesLatitude?: number;
  degreesLongitude?: number;
  isLive?: boolean;
  name?: string;
  speedInMps?: number;
}

export interface WaE2EMMSThumbnailMetadata {
  mediaKey?: Array<number>;
  mediaKeyTimestamp?: number;
  thumbnailDirectPath?: string;
  thumbnailEncSHA256?: Array<number>;
  thumbnailHeight?: number;
  thumbnailSHA256?: Array<number>;
  thumbnailWidth?: number;
}

export interface WaE2EMarkAsVerifiedAction {
  actionSeq?: number;
  userJIDString?: string;
  verified?: boolean;
  verifiedIdentityKey?: Array<number>;
}

export interface WaE2EMediaDomainInfo {
  e2EeMediaKey?: Array<number>;
  mediaKeyDomain?: WaE2EMediaKeyDomain;
}

export type WaE2EMediaKeyDomain = 0 | 1 | 2;

export interface WaE2EMediaNotifyMessage {
  expressPathURL?: string;
  fileEncSHA256?: Array<number>;
  fileLength?: number;
}

export interface WaE2EMemberLabel {
  label?: string;
  labelTimestamp?: number;
}

export interface WaE2EMessage {
  acp2SettingMessage?: WaE2EFutureProofMessage;
  albumMessage?: WaE2EAlbumMessage;
  associatedChildMessage?: WaE2EFutureProofMessage;
  audioMessage?: WaE2EAudioMessage;
  audioStickerMessage?: WaE2EFutureProofMessage;
  bcallMessage?: WaE2EBCallMessage;
  botForwardedMessage?: WaE2EFutureProofMessage;
  botGroupParticipantMessage?: WaE2EFutureProofMessage;
  botInvokeMessage?: WaE2EFutureProofMessage;
  botPlatformRegistrationSuccessMessage?: WaE2EFutureProofMessage;
  botTaskMessage?: WaE2EFutureProofMessage;
  buttonsMessage?: WaE2EButtonsMessage;
  buttonsResponseMessage?: WaE2EButtonsResponseMessage;
  call?: WaE2ECall;
  callLogMesssage?: WaE2ECallLogMessage;
  cancelPaymentRequestMessage?: WaE2ECancelPaymentRequestMessage;
  chat?: WaE2EChat;
  commentMessage?: WaE2ECommentMessage;
  conditionalRevealMessage?: WaE2EConditionalRevealMessage;
  contactMessage?: WaE2EContactMessage;
  contactsArrayMessage?: WaE2EContactsArrayMessage;
  conversation?: string;
  declinePaymentRequestMessage?: WaE2EDeclinePaymentRequestMessage;
  deviceSentMessage?: WaE2EDeviceSentMessage;
  documentMessage?: WaE2EDocumentMessage;
  documentWithCaptionMessage?: WaE2EFutureProofMessage;
  editedMessage?: WaE2EFutureProofMessage;
  encCommentMessage?: WaE2EEncCommentMessage;
  encEventResponseMessage?: WaE2EEncEventResponseMessage;
  encReactionMessage?: WaE2EEncReactionMessage;
  ephemeralMessage?: WaE2EFutureProofMessage;
  eventCoverImage?: WaE2EFutureProofMessage;
  eventInviteMessage?: WaE2EEventInviteMessage;
  eventMessage?: WaE2EEventMessage;
  extendedTextMessage?: WaE2EExtendedTextMessage;
  fastRatchetKeySenderKeyDistributionMessage?: WaE2ESenderKeyDistributionMessage;
  groupInviteMessage?: WaE2EGroupInviteMessage;
  groupMentionedMessage?: WaE2EFutureProofMessage;
  groupRootKeyShare?: WaE2EGroupRootKeyShare;
  groupStatusMentionMessage?: WaE2EFutureProofMessage;
  groupStatusMessage?: WaE2EFutureProofMessage;
  groupStatusMessageV2?: WaE2EFutureProofMessage;
  highlyStructuredMessage?: WaE2EHighlyStructuredMessage;
  imageMessage?: WaE2EImageMessage;
  instantImageMessage?: WaE2EImageMessage;
  interactiveMessage?: WaE2EInteractiveMessage;
  interactiveResponseMessage?: WaE2EInteractiveResponseMessage;
  invoiceMessage?: WaE2EInvoiceMessage;
  keepInChatMessage?: WaE2EKeepInChatMessage;
  limitSharingMessage?: WaE2EFutureProofMessage;
  listMessage?: WaE2EListMessage;
  listResponseMessage?: WaE2EListResponseMessage;
  liveLocationMessage?: WaE2ELiveLocationMessage;
  locationMessage?: WaE2ELocationMessage;
  lottieStickerMessage?: WaE2EFutureProofMessage;
  messageContextInfo?: WaE2EMessageContextInfo;
  messageHistoryBundle?: WaE2EMessageHistoryBundle;
  messageHistoryNotice?: WaE2EMessageHistoryNotice;
  musicMessage?: WaE2EMusicMessage;
  newsletterAdminInviteMessage?: WaE2ENewsletterAdminInviteMessage;
  newsletterAdminProfileMessage?: WaE2EFutureProofMessage;
  newsletterAdminProfileStatusMessage?: WaE2EFutureProofMessage;
  newsletterFollowerInviteMessageV2?: WaE2ENewsletterFollowerInviteMessage;
  newsletterScheduledMessage?: WaE2EFutureProofMessage;
  orderMessage?: WaE2EOrderMessage;
  paymentInviteMessage?: WaE2EPaymentInviteMessage;
  paymentReminderMessage?: WaE2EPaymentReminderMessage;
  pinInChatMessage?: WaE2EPinInChatMessage;
  placeholderMessage?: WaE2EPlaceholderMessage;
  pollAddOptionMessage?: WaE2EPollAddOptionMessage;
  pollCreationMessage?: WaE2EPollCreationMessage;
  pollCreationMessageV2?: WaE2EPollCreationMessage;
  pollCreationMessageV3?: WaE2EPollCreationMessage;
  pollCreationMessageV4?: WaE2EFutureProofMessage;
  pollCreationMessageV5?: WaE2EPollCreationMessage;
  pollCreationMessageV6?: WaE2EPollCreationMessage;
  pollCreationOptionImageMessage?: WaE2EFutureProofMessage;
  pollResultSnapshotMessage?: WaE2EPollResultSnapshotMessage;
  pollResultSnapshotMessageV3?: WaE2EPollResultSnapshotMessage;
  pollUpdateMessage?: WaE2EPollUpdateMessage;
  productMessage?: WaE2EProductMessage;
  protocolMessage?: WaE2EProtocolMessage;
  ptvMessage?: WaE2EVideoMessage;
  questionMessage?: WaE2EFutureProofMessage;
  questionReplyMessage?: WaE2EFutureProofMessage;
  questionResponseMessage?: WaE2EQuestionResponseMessage;
  reactionMessage?: WaE2EReactionMessage;
  requestLocationMessage?: WaE2ERequestLocationMessage;
  requestLocationUpdateMessage?: WaE2ERequestLocationUpdateMessage;
  requestPaymentMessage?: WaE2ERequestPaymentMessage;
  requestPhoneNumberMessage?: WaE2ERequestPhoneNumberMessage;
  richResponseMessage?: WaE2EAIRichResponseMessage;
  rootSecretDistributeMessage?: WaE2ERootSecretDistributeMessage;
  scheduledCallCreationMessage?: WaE2EScheduledCallCreationMessage;
  scheduledCallEditMessage?: WaE2EScheduledCallEditMessage;
  secretEncryptedMessage?: WaE2ESecretEncryptedMessage;
  sendPaymentMessage?: WaE2ESendPaymentMessage;
  senderKeyDistributionMessage?: WaE2ESenderKeyDistributionMessage;
  splitPaymentMessage?: WaE2ESplitPaymentMessage;
  splitPaymentUpdateMessage?: WaE2ESplitPaymentUpdateMessage;
  spoilerMessage?: WaE2EFutureProofMessage;
  statusAddYours?: WaE2EFutureProofMessage;
  statusLinkPreviewMetadata?: WaE2EStatusLinkPreviewMetadata;
  statusMentionMessage?: WaE2EFutureProofMessage;
  statusNotificationMessage?: WaE2EStatusNotificationMessage;
  statusQuestionAnswerMessage?: WaE2EStatusQuestionAnswerMessage;
  statusQuotedMessage?: WaE2EStatusQuotedMessage;
  statusStickerInteractionMessage?: WaE2EStatusStickerInteractionMessage;
  stickerMessage?: WaE2EStickerMessage;
  stickerPackMessage?: WaE2EStickerPackMessage;
  stickerSyncRmrMessage?: WaE2EStickerSyncRMRMessage;
  templateButtonReplyMessage?: WaE2ETemplateButtonReplyMessage;
  templateMessage?: WaE2ETemplateMessage;
  videoMessage?: WaE2EVideoMessage;
  viewOnceMessage?: WaE2EFutureProofMessage;
  viewOnceMessageV2?: WaE2EFutureProofMessage;
  viewOnceMessageV2Extension?: WaE2EFutureProofMessage;
}

export interface WaE2EMessageAssociation {
  associationType?: WaE2EMessageAssociation_AssociationType;
  messageIndex?: number;
  parentMessageKey?: WaCommonMessageKey;
}

export type WaE2EMessageAssociation_AssociationType = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 12 | 13 | 14 | 15 | 16 | 17 | 18 | 19 | 20 | 21 | 22;

export interface WaE2EMessageContextInfo {
  accountEncryptionAttestation?: WaAeaNonE2EEAttestation;
  acp2Setting?: WaCommonACP2Setting;
  associatedPrimaryIdentityKey?: Array<number>;
  botMessageSecret?: Array<number>;
  botMetadata?: WaAICommonBotMetadata;
  capiCreatedGroup?: boolean;
  deviceListMetadata?: WaE2EDeviceListMetadata;
  deviceListMetadataVersion?: number;
  limitSharing?: WaCommonLimitSharing;
  limitSharingV2?: WaCommonLimitSharing;
  messageAddOnDurationInSecs?: number;
  messageAddOnExpiryType?: WaE2EMessageContextInfo_MessageAddonExpiryType;
  messageAssociation?: WaE2EMessageAssociation;
  messageSecret?: Array<number>;
  paddingBytes?: Array<number>;
  reportingTokenVersion?: number;
  supportPayload?: string;
  teeBotMetadata?: Array<number>;
  teeContextAnchorMessageID?: string;
  threadID?: Array<WaE2EThreadID>;
  weblinkRenderConfig?: WaE2EWebLinkRenderConfig;
}

export type WaE2EMessageContextInfo_MessageAddonExpiryType = 1 | 2;

export interface WaE2EMessageHistoryBundle {
  contextInfo?: WaE2EContextInfo;
  directPath?: string;
  fileEncSHA256?: Array<number>;
  fileSHA256?: Array<number>;
  mediaKey?: Array<number>;
  mediaKeyTimestamp?: number;
  messageHistoryMetadata?: WaE2EMessageHistoryMetadata;
  mimetype?: string;
}

export interface WaE2EMessageHistoryMetadata {
  historyReceivers?: Array<string>;
  includesChatTheme?: boolean;
  messageCount?: number;
  nonHistoryReceivers?: Array<string>;
  oldestMessageTimestampInBundle?: number;
  oldestMessageTimestampInWindow?: number;
}

export interface WaE2EMessageHistoryNotice {
  botHistoryShareSyncMetadata?: WaE2EBotHistoryShareSyncMetadata;
  contextInfo?: WaE2EContextInfo;
  messageHistoryMetadata?: WaE2EMessageHistoryMetadata;
}

export interface WaE2EMoney {
  currencyCode?: string;
  offset?: number;
  value?: number;
}

export interface WaE2EMusicMessage {
  artworkUri?: string;
  contextInfo?: WaE2EContextInfo;
  embeddedMusic?: WaE2EEmbeddedMusic;
  songUri?: string;
  style?: number;
}

export interface WaE2ENewsletterAdminInviteMessage {
  JPEGThumbnail?: Array<number>;
  caption?: string;
  contextInfo?: WaE2EContextInfo;
  inviteExpiration?: number;
  newsletterJID?: string;
  newsletterName?: string;
}

export interface WaE2ENewsletterFollowerInviteMessage {
  JPEGThumbnail?: Array<number>;
  caption?: string;
  contextInfo?: WaE2EContextInfo;
  newsletterJID?: string;
  newsletterName?: string;
}

export interface WaE2EOrderMessage {
  catalogType?: string;
  contextInfo?: WaE2EContextInfo;
  itemCount?: number;
  message?: string;
  messageVersion?: number;
  orderID?: string;
  orderRequestMessageID?: WaCommonMessageKey;
  orderTitle?: string;
  sellerJID?: string;
  status?: WaE2EOrderMessage_OrderStatus;
  surface?: WaE2EOrderMessage_OrderSurface;
  thumbnail?: Array<number>;
  token?: string;
  totalAmount1000?: number;
  totalCurrencyCode?: string;
}

export type WaE2EOrderMessage_OrderStatus = 1 | 2 | 3;

export type WaE2EOrderMessage_OrderSurface = 1;

export interface WaE2EPaymentBackground {
  ID?: string;
  fileLength?: number;
  height?: number;
  mediaData?: WaE2EPaymentBackground_MediaData;
  mimetype?: string;
  placeholderArgb?: number;
  subtextArgb?: number;
  textArgb?: number;
  type?: WaE2EPaymentBackground_Type;
  width?: number;
}

export interface WaE2EPaymentBackground_MediaData {
  directPath?: string;
  fileEncSHA256?: Array<number>;
  fileSHA256?: Array<number>;
  mediaKey?: Array<number>;
  mediaKeyTimestamp?: number;
}

export type WaE2EPaymentBackground_Type = 0 | 1;

export interface WaE2EPaymentExtendedMetadata {
  messageParamsJSON?: string;
  platform?: string;
  type?: number;
}

export interface WaE2EPaymentInviteMessage {
  expiryTimestamp?: number;
  incentiveEligible?: boolean;
  inviteType?: WaE2EPaymentInviteMessage_InviteType;
  referralID?: string;
  serviceType?: WaE2EPaymentInviteMessage_ServiceType;
}

export type WaE2EPaymentInviteMessage_InviteType = 0 | 1;

export type WaE2EPaymentInviteMessage_ServiceType = 0 | 1 | 2 | 3 | 4;

export interface WaE2EPaymentLinkMetadata {
  button?: WaE2EPaymentLinkMetadata_PaymentLinkButton;
  header?: WaE2EPaymentLinkMetadata_PaymentLinkHeader;
  provider?: WaE2EPaymentLinkMetadata_PaymentLinkProvider;
}

export interface WaE2EPaymentLinkMetadata_PaymentLinkButton {
  displayText?: string;
}

export interface WaE2EPaymentLinkMetadata_PaymentLinkHeader {
  headerType?: WaE2EPaymentLinkMetadata_PaymentLinkHeader_PaymentLinkHeaderType;
}

export type WaE2EPaymentLinkMetadata_PaymentLinkHeader_PaymentLinkHeaderType = 0 | 1;

export interface WaE2EPaymentLinkMetadata_PaymentLinkProvider {
  paramsJSON?: string;
}

export interface WaE2EPaymentReminderMessage {
  amount?: WaE2EMoney;
  description?: string;
  frequency?: WaE2EPaymentReminderMessage_ReminderFrequency;
  instanceID?: string;
  payeeJID?: string;
  payeeVpa?: string;
  payerJID?: string;
  reminderID?: string;
  status?: WaE2EPaymentReminderMessage_ReminderStatus;
}

export type WaE2EPaymentReminderMessage_ReminderFrequency = 0 | 1 | 2 | 3 | 4;

export type WaE2EPaymentReminderMessage_ReminderStatus = 0 | 1 | 2 | 3 | 4 | 5;

export interface WaE2EPeerDataOperationRequestMessage {
  bizBroadcastInsightsContactListRequest?: WaE2EPeerDataOperationRequestMessage_BizBroadcastInsightsContactListRequest;
  bizBroadcastInsightsRefreshRequest?: WaE2EPeerDataOperationRequestMessage_BizBroadcastInsightsRefreshRequest;
  companionCanonicalUserNonceFetchRequest?: WaE2EPeerDataOperationRequestMessage_CompanionCanonicalUserNonceFetchRequest;
  fullHistorySyncOnDemandRequest?: WaE2EPeerDataOperationRequestMessage_FullHistorySyncOnDemandRequest;
  galaxyFlowAction?: WaE2EPeerDataOperationRequestMessage_GalaxyFlowAction;
  historySyncChunkRetryRequest?: WaE2EPeerDataOperationRequestMessage_HistorySyncChunkRetryRequest;
  historySyncOnDemandRequest?: WaE2EPeerDataOperationRequestMessage_HistorySyncOnDemandRequest;
  peerDataOperationRequestType?: WaE2EPeerDataOperationRequestType;
  placeholderMessageResendRequest?: Array<WaE2EPeerDataOperationRequestMessage_PlaceholderMessageResendRequest>;
  requestStickerReupload?: Array<WaE2EPeerDataOperationRequestMessage_RequestStickerReupload>;
  requestURLPreview?: Array<WaE2EPeerDataOperationRequestMessage_RequestUrlPreview>;
  syncdCollectionFatalRecoveryRequest?: WaE2EPeerDataOperationRequestMessage_SyncDCollectionFatalRecoveryRequest;
}

export interface WaE2EPeerDataOperationRequestMessage_BizBroadcastInsightsContactListRequest {
  campaignID?: string;
}

export interface WaE2EPeerDataOperationRequestMessage_BizBroadcastInsightsRefreshRequest {
  campaignID?: string;
}

export interface WaE2EPeerDataOperationRequestMessage_CompanionCanonicalUserNonceFetchRequest {
  registrationTraceID?: string;
}

export interface WaE2EPeerDataOperationRequestMessage_FullHistorySyncOnDemandRequest {
  fullHistorySyncOnDemandConfig?: WaE2EFullHistorySyncOnDemandConfig;
  historySyncConfig?: WaCompanionRegDeviceProps_HistorySyncConfig;
  requestMetadata?: WaE2EFullHistorySyncOnDemandRequestMetadata;
}

export interface WaE2EPeerDataOperationRequestMessage_GalaxyFlowAction {
  agmID?: string;
  flowID?: string;
  galaxyFlowDownloadRequestID?: string;
  stanzaID?: string;
  type?: WaE2EPeerDataOperationRequestMessage_GalaxyFlowAction_GalaxyFlowActionType;
}

export type WaE2EPeerDataOperationRequestMessage_GalaxyFlowAction_GalaxyFlowActionType = 1 | 2;

export interface WaE2EPeerDataOperationRequestMessage_HistorySyncChunkRetryRequest {
  chunkNotificationID?: string;
  chunkOrder?: number;
  regenerateChunk?: boolean;
  syncType?: WaE2EHistorySyncType;
}

export interface WaE2EPeerDataOperationRequestMessage_HistorySyncOnDemandRequest {
  accountLid?: string;
  chatJID?: string;
  oldestMsgFromMe?: boolean;
  oldestMsgID?: string;
  oldestMsgTimestampMS?: number;
  onDemandMsgCount?: number;
  supportInlineResponse?: boolean;
}

export interface WaE2EPeerDataOperationRequestMessage_PlaceholderMessageResendRequest {
  messageKey?: WaCommonMessageKey;
}

export interface WaE2EPeerDataOperationRequestMessage_RequestStickerReupload {
  fileSHA256?: string;
}

export interface WaE2EPeerDataOperationRequestMessage_RequestUrlPreview {
  URL?: string;
  includeHqThumbnail?: boolean;
}

export interface WaE2EPeerDataOperationRequestMessage_SyncDCollectionFatalRecoveryRequest {
  collectionName?: string;
  timestamp?: number;
}

export interface WaE2EPeerDataOperationRequestResponseMessage {
  peerDataOperationRequestType?: WaE2EPeerDataOperationRequestType;
  peerDataOperationResult?: Array<WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult>;
  stanzaID?: string;
}

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult {
  bizBroadcastInsightsContactListResponse?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_BizBroadcastInsightsContactListResponse;
  companionCanonicalUserNonceFetchRequestResponse?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_CompanionCanonicalUserNonceFetchResponse;
  companionMetaNonceFetchRequestResponse?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_CompanionMetaNonceFetchResponse;
  contactRefreshResponse?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_ContactRefreshResponse;
  flowResponsesCsvBundle?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_FlowResponsesCsvBundle;
  fullHistorySyncOnDemandRequestResponse?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_FullHistorySyncOnDemandRequestResponse;
  historySyncChunkRetryResponse?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_HistorySyncChunkRetryResponse;
  linkPreviewResponse?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_LinkPreviewResponse;
  mediaUploadResult?: WaMmsRetryMediaRetryNotification_ResultType;
  placeholderMessageResendResponse?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_PlaceholderMessageResendResponse;
  stickerMessage?: WaE2EStickerMessage;
  syncdSnapshotFatalRecoveryResponse?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_SyncDSnapshotFatalRecoveryResponse;
  waffleNonceFetchRequestResponse?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_WaffleNonceFetchResponse;
}

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_BizBroadcastInsightsContactListResponse {
  campaignID?: string;
  contacts?: Array<WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_BizBroadcastInsightsContactState>;
  timestampMS?: number;
}

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_BizBroadcastInsightsContactState {
  contactJID?: string;
  state?: WaE2EInsightDeliveryState;
}

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_CompanionCanonicalUserNonceFetchResponse {
  forceRefresh?: boolean;
  nonce?: string;
  waFbid?: string;
}

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_CompanionMetaNonceFetchResponse {
  nonce?: string;
}

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_ContactRefreshResponse {
  collectionVersion?: number;
  coveredRequestIDs?: Array<string>;
  primaryDurationMS?: number;
  uniqueContactCount?: number;
}

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_FlowResponsesCsvBundle {
  directPath?: string;
  fileEncSHA256?: Array<number>;
  fileLength?: number;
  fileName?: string;
  fileSHA256?: Array<number>;
  flowID?: string;
  galaxyFlowDownloadRequestID?: string;
  mediaKey?: Array<number>;
  mediaKeyTimestamp?: number;
  mimetype?: string;
}

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_FullHistorySyncOnDemandRequestResponse {
  requestMetadata?: WaE2EFullHistorySyncOnDemandRequestMetadata;
  responseCode?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_FullHistorySyncOnDemandResponseCode;
}

export type WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_FullHistorySyncOnDemandResponseCode = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7;

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_HistorySyncChunkRetryResponse {
  canRecover?: boolean;
  chunkOrder?: number;
  requestID?: string;
  responseCode?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_HistorySyncChunkRetryResponseCode;
  syncType?: WaE2EHistorySyncType;
}

export type WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_HistorySyncChunkRetryResponseCode = 1 | 2 | 3 | 4 | 5 | 6;

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_LinkPreviewResponse {
  URL?: string;
  description?: string;
  hqThumbnail?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_LinkPreviewResponse_LinkPreviewHighQualityThumbnail;
  matchText?: string;
  previewMetadata?: WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_LinkPreviewResponse_PaymentLinkPreviewMetadata;
  previewType?: string;
  thumbData?: Array<number>;
  title?: string;
}

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_LinkPreviewResponse_LinkPreviewHighQualityThumbnail {
  directPath?: string;
  encThumbHash?: string;
  mediaKey?: Array<number>;
  mediaKeyTimestampMS?: number;
  thumbHash?: string;
  thumbHeight?: number;
  thumbWidth?: number;
}

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_LinkPreviewResponse_PaymentLinkPreviewMetadata {
  amount?: string;
  currency?: string;
  isBusinessVerified?: boolean;
  offset?: string;
  providerName?: string;
}

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_PlaceholderMessageResendResponse {
  webMessageInfoBytes?: Array<number>;
}

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_SyncDSnapshotFatalRecoveryResponse {
  collectionSnapshot?: Array<number>;
  isCompressed?: boolean;
}

export interface WaE2EPeerDataOperationRequestResponseMessage_PeerDataOperationResult_WaffleNonceFetchResponse {
  nonce?: string;
  waEntFbid?: string;
}

export type WaE2EPeerDataOperationRequestType = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 12 | 13 | 14;

export interface WaE2EPinInChatMessage {
  key?: WaCommonMessageKey;
  senderTimestampMS?: number;
  type?: WaE2EPinInChatMessage_Type;
}

export type WaE2EPinInChatMessage_Type = 0 | 1 | 2;

export interface WaE2EPlaceholderMessage {
  type?: WaE2EPlaceholderMessage_PlaceholderType;
}

export type WaE2EPlaceholderMessage_PlaceholderType = 0;

export interface WaE2EPoint {
  x?: number;
  xDeprecated?: number;
  y?: number;
  yDeprecated?: number;
}

export interface WaE2EPollAddOptionMessage {
  addOption?: WaE2EPollCreationMessage_Option;
  metadata?: WaE2EPollUpdateMessageMetadata;
  pollCreationMessageKey?: WaCommonMessageKey;
}

export type WaE2EPollContentType = 0 | 1 | 2;

export interface WaE2EPollCreationMessage {
  allowAddOption?: boolean;
  contextInfo?: WaE2EContextInfo;
  correctAnswer?: WaE2EPollCreationMessage_Option;
  encKey?: Array<number>;
  endTime?: number;
  hideParticipantName?: boolean;
  name?: string;
  options?: Array<WaE2EPollCreationMessage_Option>;
  pollContentType?: WaE2EPollContentType;
  pollType?: WaE2EPollType;
  selectableOptionsCount?: number;
}

export interface WaE2EPollCreationMessage_Option {
  optionHash?: string;
  optionName?: string;
}

export interface WaE2EPollEncValue {
  encIV?: Array<number>;
  encPayload?: Array<number>;
}

export interface WaE2EPollResultSnapshotMessage {
  contextInfo?: WaE2EContextInfo;
  name?: string;
  pollType?: WaE2EPollType;
  pollVotes?: Array<WaE2EPollResultSnapshotMessage_PollVote>;
}

export interface WaE2EPollResultSnapshotMessage_PollVote {
  optionName?: string;
  optionVoteCount?: number;
}

export type WaE2EPollType = 0 | 1;

export interface WaE2EPollUpdateMessage {
  metadata?: WaE2EPollUpdateMessageMetadata;
  pollCreationMessageKey?: WaCommonMessageKey;
  senderTimestampMS?: number;
  vote?: WaE2EPollEncValue;
}

export interface WaE2EPollUpdateMessageMetadata {
  lastEditStanzaID?: string;
  pollNameHash?: Array<number>;
}

export interface WaE2EProcessedVideo {
  bitrate?: number;
  capabilities?: Array<string>;
  directPath?: string;
  fileLength?: number;
  fileSHA256?: Array<number>;
  height?: number;
  quality?: WaE2EProcessedVideo_VideoQuality;
  width?: number;
}

export type WaE2EProcessedVideo_VideoQuality = 0 | 1 | 2 | 3;

export interface WaE2EProductMessage {
  body?: string;
  businessOwnerJID?: string;
  catalog?: WaE2EProductMessage_CatalogSnapshot;
  contextInfo?: WaE2EContextInfo;
  footer?: string;
  product?: WaE2EProductMessage_ProductSnapshot;
}

export interface WaE2EProductMessage_CatalogSnapshot {
  catalogImage?: WaE2EImageMessage;
  description?: string;
  title?: string;
}

export interface WaE2EProductMessage_ProductSnapshot {
  URL?: string;
  currencyCode?: string;
  description?: string;
  firstImageID?: string;
  priceAmount1000?: number;
  productID?: string;
  productImage?: WaE2EImageMessage;
  productImageCount?: number;
  retailerID?: string;
  salePriceAmount1000?: number;
  signedURL?: string;
  title?: string;
}

export interface WaE2EProtocolMessage {
  acp2Setting?: WaCommonACP2Setting;
  additionalPromptIDs?: Array<string>;
  afterReadDuration?: number;
  aiMediaCollectionMessage?: WaAICommonAIMediaCollectionMessage;
  aiMetadataOperation?: WaAICommonAIMetadataOperation;
  aiPsiMetadata?: Array<number>;
  aiQueryFanout?: WaE2EAIQueryFanout;
  appStateFatalExceptionNotification?: WaE2EAppStateFatalExceptionNotification;
  appStateSyncKeyRequest?: WaE2EAppStateSyncKeyRequest;
  appStateSyncKeyShare?: WaE2EAppStateSyncKeyShare;
  botFeedbackMessage?: WaAICommonBotFeedbackMessage;
  chatThemeSetting?: WaE2EChatThemeSetting;
  cloudApiThreadControlNotification?: WaE2ECloudAPIThreadControlNotification;
  coexStateSync?: WaServerSyncCoexStateSync;
  disappearingMode?: WaE2EDisappearingMode;
  editedMessage?: WaE2EMessage;
  ephemeralExpiration?: number;
  ephemeralSettingTimestamp?: number;
  historySyncNotification?: WaE2EHistorySyncNotification;
  initialSecurityNotificationSettingSync?: WaE2EInitialSecurityNotificationSettingSync;
  invokerJID?: string;
  key?: WaCommonMessageKey;
  lidMigrationMappingSyncMessage?: WaE2ELIDMigrationMappingSyncMessage;
  limitSharing?: WaCommonLimitSharing;
  markAsVerifiedAction?: WaE2EMarkAsVerifiedAction;
  mediaNotifyMessage?: WaE2EMediaNotifyMessage;
  memberLabel?: WaE2EMemberLabel;
  peerDataOperationRequestMessage?: WaE2EPeerDataOperationRequestMessage;
  peerDataOperationRequestResponseMessage?: WaE2EPeerDataOperationRequestResponseMessage;
  requestWelcomeMessageMetadata?: WaE2ERequestWelcomeMessageMetadata;
  sharedDeviceContactHashKeyRequest?: WaE2ESharedDeviceContactHashKeyRequest;
  sharedDeviceContactHashKeyShare?: WaE2ESharedDeviceContactHashKeyShare;
  timestampMS?: number;
  type?: WaE2EProtocolMessage_Type;
}

export type WaE2EProtocolMessage_Type = 0 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 14 | 16 | 17 | 18 | 19 | 20 | 21 | 22 | 23 | 24 | 25 | 26 | 27 | 28 | 29 | 30 | 31 | 32 | 34 | 35 | 36 | 37 | 39 | 40 | 41;

export interface WaE2EQuestionResponseMessage {
  key?: WaCommonMessageKey;
  text?: string;
}

export interface WaE2EReactionMessage {
  groupingKey?: string;
  key?: WaCommonMessageKey;
  senderTimestampMS?: number;
  text?: string;
}

export interface WaE2ERequestLocationMessage {
  contextInfo?: WaE2EContextInfo;
}

export interface WaE2ERequestLocationUpdateMessage {
  key?: WaCommonMessageKey;
  senderTimestampMS?: number;
  updateType?: WaE2ERequestLocationUpdateMessage_UpdateType;
}

export type WaE2ERequestLocationUpdateMessage_UpdateType = 0 | 1;

export interface WaE2ERequestPaymentMessage {
  amount?: WaE2EMoney;
  amount1000?: number;
  background?: WaE2EPaymentBackground;
  currencyCodeIso4217?: string;
  expiryTimestamp?: number;
  noteMessage?: WaE2EMessage;
  requestFrom?: string;
}

export interface WaE2ERequestPhoneNumberMessage {
  contextInfo?: WaE2EContextInfo;
}

export interface WaE2ERequestWelcomeMessageMetadata {
  botAgentMetadata?: WaAICommonBotAgentMetadata;
  localChatState?: WaE2ERequestWelcomeMessageMetadata_LocalChatState;
  welcomeTrigger?: WaE2ERequestWelcomeMessageMetadata_WelcomeTrigger;
}

export type WaE2ERequestWelcomeMessageMetadata_LocalChatState = 0 | 1;

export type WaE2ERequestWelcomeMessageMetadata_WelcomeTrigger = 0 | 1;

export interface WaE2ERootSecretDistributeMessage {
  chatJID?: string;
}

export interface WaE2EScheduledCallCreationMessage {
  callType?: WaE2EScheduledCallCreationMessage_CallType;
  scheduledTimestampMS?: number;
  title?: string;
}

export type WaE2EScheduledCallCreationMessage_CallType = 0 | 1 | 2;

export interface WaE2EScheduledCallEditMessage {
  editType?: WaE2EScheduledCallEditMessage_EditType;
  key?: WaCommonMessageKey;
}

export type WaE2EScheduledCallEditMessage_EditType = 0 | 1;

export interface WaE2ESecretEncryptedMessage {
  encIV?: Array<number>;
  encPayload?: Array<number>;
  remoteKeyID?: string;
  secretEncType?: WaE2ESecretEncryptedMessage_SecretEncType;
  targetMessageKey?: WaCommonMessageKey;
}

export type WaE2ESecretEncryptedMessage_SecretEncType = 0 | 1 | 2 | 3 | 4 | 5;

export interface WaE2ESendPaymentMessage {
  background?: WaE2EPaymentBackground;
  noteMessage?: WaE2EMessage;
  requestMessageKey?: WaCommonMessageKey;
  transactionData?: string;
}

export interface WaE2ESenderKeyDistributionMessage {
  axolotlSenderKeyDistributionMessage?: Array<number>;
  groupID?: string;
}

export interface WaE2ESharedDeviceContactHashKey {
  epoch?: number;
  keyData?: Array<number>;
  kind?: WaE2ESharedDeviceContactHashKey_Kind;
}

export interface WaE2ESharedDeviceContactHashKeyRequest {
  knownEpoch?: number;
}

export interface WaE2ESharedDeviceContactHashKeyShare {
  keys?: Array<WaE2ESharedDeviceContactHashKey>;
}

export type WaE2ESharedDeviceContactHashKey_Kind = 0 | 1 | 2;

export interface WaE2ESplitPaymentMessage {
  contextInfo?: WaE2EContextInfo;
  createdAtMS?: number;
  description?: string;
  participants?: Array<WaE2ESplitPaymentParticipant>;
  requesterJID?: string;
  splitID?: string;
  totalAmount?: WaE2EMoney;
}

export interface WaE2ESplitPaymentParticipant {
  JID?: string;
  amount?: WaE2EMoney;
  status?: WaE2ESplitPaymentParticipant_SplitPaymentStatus;
}

export type WaE2ESplitPaymentParticipant_SplitPaymentStatus = 0 | 1;

export interface WaE2ESplitPaymentUpdateMessage {
  participantJID?: string;
  splitID?: string;
}

export interface WaE2EStatusLinkPreviewMetadata {
  style?: WaE2EStatusLinkPreviewMetadata_Style;
}

export type WaE2EStatusLinkPreviewMetadata_Style = 0 | 1 | 2 | 3;

export interface WaE2EStatusNotificationMessage {
  originalMessageKey?: WaCommonMessageKey;
  responseMessageKey?: WaCommonMessageKey;
  type?: WaE2EStatusNotificationMessage_StatusNotificationType;
}

export type WaE2EStatusNotificationMessage_StatusNotificationType = 0 | 1 | 2 | 3 | 4;

export interface WaE2EStatusQuestionAnswerMessage {
  key?: WaCommonMessageKey;
  text?: string;
}

export interface WaE2EStatusQuotedMessage {
  originalStatusID?: WaCommonMessageKey;
  text?: string;
  thumbnail?: Array<number>;
  type?: WaE2EStatusQuotedMessage_StatusQuotedMessageType;
}

export type WaE2EStatusQuotedMessage_StatusQuotedMessageType = 1;

export interface WaE2EStatusStickerInteractionMessage {
  key?: WaCommonMessageKey;
  stickerKey?: string;
  type?: WaE2EStatusStickerInteractionMessage_StatusStickerType;
}

export type WaE2EStatusStickerInteractionMessage_StatusStickerType = 0 | 1;

export interface WaE2EStickerMessage {
  URL?: string;
  accessibilityLabel?: string;
  /** Types that are valid to be assigned to Audio: *StickerMessage_AudioMessage */
  audio?: unknown;
  contextInfo?: WaE2EContextInfo;
  directPath?: string;
  emojis?: string;
  fileEncSHA256?: Array<number>;
  fileLength?: number;
  fileSHA256?: Array<number>;
  firstFrameLength?: number;
  firstFrameSidecar?: Array<number>;
  height?: number;
  isAiSticker?: boolean;
  isAnimated?: boolean;
  isAvatar?: boolean;
  isLottie?: boolean;
  mediaKey?: Array<number>;
  mediaKeyTimestamp?: number;
  mimetype?: string;
  pngThumbnail?: Array<number>;
  premium?: number;
  stickerSentTS?: number;
  width?: number;
}

export interface WaE2EStickerPackMessage {
  caption?: string;
  contextInfo?: WaE2EContextInfo;
  directPath?: string;
  fileEncSHA256?: Array<number>;
  fileLength?: number;
  fileSHA256?: Array<number>;
  imageDataHash?: string;
  mediaKey?: Array<number>;
  mediaKeyTimestamp?: number;
  name?: string;
  packDescription?: string;
  publisher?: string;
  stickerPackID?: string;
  stickerPackOrigin?: WaE2EStickerPackMessage_StickerPackOrigin;
  stickerPackSize?: number;
  stickers?: Array<WaE2EStickerPackMessage_Sticker>;
  thumbnailDirectPath?: string;
  thumbnailEncSHA256?: Array<number>;
  thumbnailHeight?: number;
  thumbnailSHA256?: Array<number>;
  thumbnailWidth?: number;
  trayIconFileName?: string;
}

export interface WaE2EStickerPackMessage_Sticker {
  accessibilityLabel?: string;
  emojis?: Array<string>;
  fileName?: string;
  isAnimated?: boolean;
  isLottie?: boolean;
  mimetype?: string;
  premium?: number;
}

export type WaE2EStickerPackMessage_StickerPackOrigin = 0 | 1 | 2;

export interface WaE2EStickerSyncRMRMessage {
  filehash?: Array<string>;
  requestTimestamp?: number;
  rmrSource?: string;
}

export interface WaE2ETemplateButtonReplyMessage {
  contextInfo?: WaE2EContextInfo;
  selectedCarouselCardIndex?: number;
  selectedDisplayText?: string;
  selectedID?: string;
  selectedIndex?: number;
}

export interface WaE2ETemplateMessage {
  contextInfo?: WaE2EContextInfo;
  /** Types that are valid to be assigned to Format: *TemplateMessage_FourRowTemplate_ *TemplateMessage_HydratedFourRowTemplate_ *TemplateMessage_InteractiveMessageTemplate */
  format?: unknown;
  hydratedTemplate?: WaE2ETemplateMessage_HydratedFourRowTemplate;
  templateID?: string;
}

export interface WaE2ETemplateMessage_HydratedFourRowTemplate {
  hydratedButtons?: Array<WaE2EHydratedTemplateButton>;
  hydratedContentText?: string;
  hydratedFooterText?: string;
  maskLinkedDevices?: boolean;
  templateID?: string;
  /** Types that are valid to be assigned to Title: *TemplateMessage_HydratedFourRowTemplate_DocumentMessage *TemplateMessage_HydratedFourRowTemplate_HydratedTitleText *TemplateMessage_HydratedFourRowTempla */
  title?: unknown;
}

export interface WaE2EThreadID {
  threadKey?: WaCommonMessageKey;
  threadType?: WaE2EThreadID_ThreadType;
}

export type WaE2EThreadID_ThreadType = 0 | 1 | 2;

export interface WaE2EURLMetadata {
  fbExperimentID?: number;
}

export interface WaE2EUrlTrackingMap {
  urlTrackingMapElements?: Array<WaE2EUrlTrackingMap_UrlTrackingMapElement>;
}

export interface WaE2EUrlTrackingMap_UrlTrackingMapElement {
  cardIndex?: number;
  consentedUsersURL?: string;
  originalURL?: string;
  unconsentedUsersURL?: string;
}

export interface WaE2EVideoEndCard {
  caption?: string;
  profilePictureURL?: string;
  thumbnailImageURL?: string;
  username?: string;
}

export interface WaE2EVideoMessage {
  JPEGThumbnail?: Array<number>;
  URL?: string;
  accessibilityLabel?: string;
  annotations?: Array<WaE2EInteractiveAnnotation>;
  caption?: string;
  contextInfo?: WaE2EContextInfo;
  dashManifestURL?: string;
  directPath?: string;
  externalShareFullVideoDurationInSeconds?: number;
  fileEncSHA256?: Array<number>;
  fileLength?: number;
  fileSHA256?: Array<number>;
  gifAttribution?: WaE2EVideoMessage_Attribution;
  gifPlayback?: boolean;
  height?: number;
  interactiveAnnotations?: Array<WaE2EInteractiveAnnotation>;
  mediaKey?: Array<number>;
  mediaKeyTimestamp?: number;
  metadataURL?: string;
  mimetype?: string;
  motionPhotoPresentationOffsetMS?: number;
  processedVideos?: Array<WaE2EProcessedVideo>;
  seconds?: number;
  smartThumbnailTS?: number;
  staticURL?: string;
  streamingSidecar?: Array<number>;
  thumbnailDirectPath?: string;
  thumbnailEncSHA256?: Array<number>;
  thumbnailSHA256?: Array<number>;
  videoSourceType?: WaE2EVideoMessage_VideoSourceType;
  viewOnce?: boolean;
  width?: number;
}

export type WaE2EVideoMessage_Attribution = 0 | 1 | 2 | 3;

export type WaE2EVideoMessage_VideoSourceType = 0 | 1;

export type WaE2EWebLinkRenderConfig = 0 | 1;

export type WaMmsRetryMediaRetryNotification_ResultType = 0 | 1 | 2 | 3;

export interface WaServerSyncCoexStateSync {
  collectionMutations?: Array<WaServerSyncCoexStateSync_CollectionMutations>;
}

export interface WaServerSyncCoexStateSync_CollectionMutations {
  collection?: string;
  mutations?: Array<WaServerSyncCoexStateSync_Mutation>;
}

export interface WaServerSyncCoexStateSync_Mutation {
  dirtyVersion?: number;
  index?: WaServerSyncSyncdIndex;
  operation?: WaServerSyncSyncdMutation_SyncdOperation;
  value?: WaServerSyncSyncdValue;
}

export interface WaServerSyncSyncdIndex {
  blob?: Array<number>;
}

export type WaServerSyncSyncdMutation_SyncdOperation = 0 | 1;

export interface WaServerSyncSyncdValue {
  blob?: Array<number>;
}

export interface WaStatusAttributionsStatusAttribution {
  actionURL?: string;
  /** Types that are valid to be assigned to AttributionData: *StatusAttribution_StatusReshare_ *StatusAttribution_ExternalShare_ *StatusAttribution_Music_ *StatusAttribution_GroupStatus_ *StatusAttribution */
  attributionData?: unknown;
  type?: WaStatusAttributionsStatusAttribution_Type;
}

export type WaStatusAttributionsStatusAttribution_Type = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10;

export interface WaVnameCertLocalizedName {
  lc?: string;
  lg?: string;
  verifiedName?: string;
}

export interface WaVnameCertVerifiedNameCertificate {
  details?: Array<number>;
  serverSignature?: Array<number>;
  signature?: Array<number>;
}

export interface WaVnameCertVerifiedNameCertificate_Details {
  issueTime?: number;
  issuer?: string;
  localizedNames?: Array<WaVnameCertLocalizedName>;
  serial?: number;
  verifiedName?: string;
}

export type WhatsmeowParticipantChange = "add" | "remove" | "promote" | "demote";
