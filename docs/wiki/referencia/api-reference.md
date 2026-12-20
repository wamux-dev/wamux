# Referência da API

Referência rápida de todos os endpoints do WaMux. A especificação completa, com
corpos e respostas, está no Swagger (`/swagger/index.html` com o servidor no ar,
ou `docs/swagger.json`).

## Autenticação

Cada rota indica a chave que pede:

- **global** — `GLOBAL_API_KEY` no header `apikey`
- **instância** — o token da instância no header `apikey`
- **pública** — nenhuma

```
apikey: SUA-CHAVE-API
```

## Base URL

```
http://localhost:8081
```

As rotas marcadas **WA Web** só existem para instâncias WhatsApp Web
(`WHATSAPP-BAILEYS`); numa instância Cloud API (`WHATSAPP-BUSINESS`) respondem
`422 unsupported_on_channel`. As marcadas **Cloud** só existem no Cloud API.
Veja [Rotas numa instância Cloud](../guias-api/api-cloud.md#routes-on-a-cloud-instance).

---

## Servidor (pública / global)

- `GET /` — Informações básicas (pública)
- `GET /server/ok` — Verificação simples (pública)
- `GET /server/health` — Prontidão em JSON, só contagens (pública); 503 quando um check crítico falha (banco, disco abaixo de `MIN_FREE_DISK_*`, erro de config)
- `GET /server/ready` — Alias explícito de prontidão (mesmo JSON/503 de `/server/health`)
- `GET /metrics` — Métricas Prometheus (global por padrão; veja `METRICS_AUTH`)
- `GET /server/stats` — Métricas de mensagens e sistema do painel (global)
- `GET /server/audit` — Trilha de auditoria (global)

### Acesso (RBAC, global)

Além da `GLOBAL_API_KEY`, o servidor aceita **tokens RBAC** (`wmx_...`) emitidos
pela página **Acesso** do manager ou pelas rotas abaixo (todas exigem admin):

- `POST /rbac/login` — login público por `email` + `password` (bcrypt) que emite um token RBAC de 24h
- `GET/POST /rbac/users` — listar/criar usuários (`name`, `email`, `role`, `password` opcional ≥ 8 chars)
- `PUT/DELETE /rbac/users/{id}` — atualizar/excluir usuário (revoga tokens)
- `GET/POST /rbac/tokens` — listar/criar tokens (`userId`, `name`, `instanceIds[]`, `expiresAt`); o segredo é retornado **uma única vez**
- `DELETE /rbac/tokens/{id}` — revogar token

Papéis: `admin` (rotas admin + instância, como a chave global), `operator`
(somente rotas de instância, leitura/escrita) e `viewer` (somente leitura —
GET/HEAD/OPTIONS). Um token com `instanceIds` não vazio só acessa essas
instâncias; para rotas de instância, envie `X-Instance-Id` (ou `?instanceId=`)
quando o escopo não tiver exatamente uma instância.

## Instâncias

**Gerenciamento (global):**
- `POST /instance/create` — Criar instância
- `GET /instance/all` — Listar instâncias
- `GET /instance/inventory` — Inventário resumido das instâncias
- `GET /instance/info/:instanceId` — Detalhes
- `PUT /instance/name/:instanceId` — Renomear
- `DELETE /instance/delete/:instanceId` — Remover
- `GET /instance/overview/:instanceId` — Resumo para o painel (foto, contatos)
- `GET /instance/limits/:instanceId` — Limites da conta (novos chats, bloqueio temporário)
- `POST /instance/forcereconnect/:instanceId` — Forçar reconexão
- `GET /instance/logs/:instanceId` — Logs da instância
- `GET|POST|DELETE /instance/proxy/:instanceId` — Proxy da instância
- `POST /instance/proxy/:instanceId/test` — Testar o proxy
- `POST /instance/proxy/:instanceId/reconnect` — Reconectar pelo proxy
- `GET|POST /instance/proxy-pool` — Listar/adicionar proxies do pool (admin)
- `PUT|DELETE /instance/proxy-pool/:id` — Editar/remover proxy do pool (admin)
- `POST /instance/proxy-pool/release/:instanceId` — Liberar o slot do pool de uma instância

**Operações (instância):**
- `POST /instance/connect` — Conectar e escolher eventos
- `PUT /instance/settings` — Atualizar webhook, eventos e produtores sem conectar/reiniciar
- `GET /instance/status` — Status, saúde e capacidades do canal
- `GET /instance/qr` — QR Code (WA Web)
- `POST /instance/pair` — Pareamento por código (WA Web)
- `POST /instance/disconnect` — Desconectar
- `POST /instance/reconnect` — Reconectar
- `DELETE /instance/logout` — Logout (WA Web)
- `GET|PUT /instance/:instanceId/advanced-settings` — Configurações avançadas
- `GET|POST|DELETE /instance/hmac` — Chave HMAC de assinatura dos webhooks
- `GET|POST|DELETE /instance/s3` — Armazenamento S3 próprio da instância
- `POST /instance/s3/test` — Testar o S3

[API de Instâncias](../guias-api/api-instances.md)

## Envio (instância)

- `POST /send/text` — Texto
- `POST /send/link` — Link com preview
- `POST /send/media` — Imagem, vídeo, áudio ou documento (JSON com URL ou multipart)
- `POST /send/poll`, `POST /send/poll/vote` — Criar enquete (`hideVoters`/`endTime`) e votar
- `GET /group/participants/tags`, `PUT /group/participants/tags/my` — Member tags de participantes do grupo
- `GET|PUT /group/settings/security/member-share-history-mode` — Quem pode compartilhar histórico do grupo com novos membros
- `POST /send/album` — Álbum de mídias (WA Web)
- `POST /send/sticker` — Sticker
- `POST /send/location` — Localização
- `POST /send/contact` — Contato
- `POST /send/poll` — Enquete (WA Web)
- `POST /send/event` — Evento de calendário (WA Web)
- `POST /send/button` — Botões
- `POST /send/list` — Lista de opções
- `POST /send/carousel` — Carrossel de cartões
- `POST /send/product` — Produto do catálogo
- `POST /send/product-list` — Vários produtos (Cloud)
- `POST /send/catalog` — Catálogo (Cloud)
- `POST /send/contact-request` (alias `/send/request-contact-info`) — Pedir contato (Cloud)
- `POST /send/location-request` — Pedir a localização (Cloud)
- `POST /send/call-button` — Botão que liga para a empresa (Cloud)
- `POST /send/address` — Pedir endereço, só Índia (Cloud)
- `POST /send/template` — Template aprovado (Cloud; `marketingMessages` usa a Marketing Messages API)
- `POST /send/status/text` — Status em texto (WA Web)
- `POST /send/status/media` — Status com mídia (WA Web)
- `GET /send/operations` e `GET /send/operations/:operationId` — Envios com `Idempotency-Key` (quando habilitado; estados `pending`, `sent`, `failed` e `ambiguous`)

[API de Mensagens](../guias-api/api-messages.md) ·
[Mensagens Interativas](../guias-api/api-interactive.md)

## Mensagens (instância)

- `POST /message/react` — Reagir (`"remove"` tira a reação)
- `POST /message/markread` — Marcar como lida
- `POST /message/markplayed` — Marcar áudio como reproduzido (WA Web)
- `POST /message/edit` — Editar (WA Web)
- `POST /message/delete` — Apagar para todos (WA Web)
- `POST /message/presence` — Digitando/gravando (WA Web)
- `POST /message/subscribe` — Receber a presença de um contato (WA Web)
- `POST /message/downloadmedia` — Baixar a mídia de uma mensagem (WA Web)
- `POST /message/status` — Status de entrega/leitura (WA Web)
- `GET /polls/:pollMessageId/results` — Votos de uma enquete
- `GET /download/:messageId` — Download por link assinado (pública; o link vem de `/chat/media/:messageId/link`)

## Chats (instância)

**Histórico salvo** (requer `DATABASE_SAVE_MESSAGES`; também no Cloud):
- `GET /chat/history` — Mensagens de uma conversa
- `GET /chat/history/search` — Busca em uma conversa
- `GET /chat/history/context` — Janela de mensagens ao redor de um resultado de busca (`direction=older|newer` para páginas adjacentes)
- `GET /chat/history/capabilities` — O que o histórico suporta
- `GET /chat/chats` — Conversas (nome resolvido em `name`)
- `POST /chat/read` — Marcar até onde a conversa foi lida (não envia nada ao WhatsApp)
- `GET /chat/contacts` — Contatos e grupos conhecidos
- `GET /chat/senders` — Autor → nome de exibição (grupos/status)
- `GET /chat/contact-info` — Nome, número e conversa direta de um remetente (WA Web)
- `GET /chat/media-gallery` — Galeria paginada por keyset com filtros de data, remetente, tipo e estado da mídia
- `GET /chat/media/:messageId` — Anexo armazenado
- `GET /chat/media/:messageId/preview` — Miniatura do anexo
- `POST /chat/media/:messageId/link` — Link de download assinado
- `POST /chat/media/:messageId/retry` — Recuperar anexo ausente de uma mensagem salva (WA Web)
- `POST /chat/media/recover` — Recuperar em lote as mídias ausentes de uma conversa com uma sincronização de histórico (WA Web)
- `GET /chat/media-recovery/jobs` — Progresso das recuperações em lote recentes (WA Web)
- `POST /chat/media-recovery/audit`, `GET /chat/media-recovery/audit`, `POST /chat/media-recovery/audit/cancel` — Auditoria e recuperação em segundo plano por instância (WA Web)
- `GET /chat/media-recovery/archive` — ZIP com as mídias armazenadas e `manifest.json` da conversa (WA Web)

**Ações** (WA Web):
- `POST /chat/pin`, `/chat/unpin` — Fixar/desfixar
- `POST /chat/archive`, `/chat/unarchive` — Arquivar/desarquivar
- `POST /chat/mute`, `/chat/unmute` — Silenciar/reativar
- `POST /chat/markunread` — Marcar como não lida
- `POST /chat/ephemeral` — Mensagens temporárias da conversa
- `POST /chat/history-sync` — Pedir mais histórico ao celular
- `POST /chat/history-sync/jobs` — Enfileirar sincronização em segundo plano persistida no PostgreSQL; `GET` lista, `GET /:jobId` consulta, `DELETE /:jobId` cancela e `POST /:jobId/resume` retoma
- `POST /chat/lidMapping` — Traduzir LIDs em números

[API de Chats](../guias-api/api-chats.md)

## Usuários (instância)

- `POST /user/info` — Informações (WA Web)
- `POST /user/check` — Número tem WhatsApp? (WA Web)
- `POST /user/avatar` — Foto de perfil (WA Web)
- `POST /user/avatars` — Fotos de perfil em lote (WA Web, até 100 por chamada)
- `POST /user/lid` — Resolver um LID para o número (WA Web)
- `GET /user/contacts` — Contatos (WA Web)
- `POST /user/savecontact` (alias `POST /user/contacts`) — Salvar contato (WA Web)
- `GET|POST /user/privacy` — Privacidade (WA Web)
- `POST /user/block`, `/user/unblock`, `GET /user/blocklist` — Bloqueios (no Cloud, só quem falou com a empresa nas últimas 24 h)
- `POST /user/profilePicture` — Foto de perfil
- `POST /user/profileName` — Nome (WA Web)
- `POST /user/profileStatus` — Recado (no Cloud, o "about" do perfil comercial)

[API de Usuários](../guias-api/api-user.md)

## Grupos (instância, WA Web)

- `GET /group/list`, `GET /group/myall` — Listar grupos
- `POST /group/create` — Criar
- `POST /group/info` — Informações
- `POST /group/participant` — Adicionar/remover/promover participantes
- `POST /group/photo`, `/group/name`, `/group/description` — Foto, nome, descrição
- `POST /group/settings` — Só admins enviam / editam / aprovam entradas
- `POST /group/invitelink` — Link de convite
- `POST /group/join` — Entrar por link
- `POST /group/leave` — Sair
- `POST /group/requestparticipants` — Pedidos de entrada pendentes
- `POST /group/updaterequestparticipants` — Aprovar/recusar pedidos

Grupos no Cloud API ficam em `/cloud/groups` (`CLOUD_GROUPS=true`).
[API de Grupos](../guias-api/api-groups.md)

## Labels, Comunidades, Newsletters, Chamadas (instância, WA Web)

- `POST /label/chat`, `/label/message`, `/label/edit`, `GET /label/list` — Labels
- `POST /unlabel/chat`, `/unlabel/message` — Remover labels
- `POST /community/create`, `/community/add`, `/community/remove` — Comunidades
- `POST /newsletter/create`, `GET /newsletter/list`, `POST /newsletter/info`, `/newsletter/link`, `/newsletter/subscribe`, `/newsletter/follow`, `/newsletter/leave`, `/newsletter/mute`, `/newsletter/unmute`, `/newsletter/messages` — Canais
- `POST /call/start`, `/call/accept`, `/call/end` — Chamadas de voz/vídeo 1:1
- `GET /call/active` — Chamadas ativas
- `GET /call/media/:callId` — Ponte de mídia WebSocket (PCM/H.264)
- `POST /call/reject` — Rejeitar chamada
- `POST /call/group/start`, `GET /call/group/state` — Chamada em grupo e roster
- `POST /call/group/add`, `/call/group/ring`, `/call/group/admit`, `/call/group/deny`, `/call/group/hand` — Controle de participantes da chamada em grupo
- `POST /call/recording/start`, `/call/recording/stop`, `GET /call/recordings` — Gravação 1:1 (WAV/H.264) e metadados persistidos
- `GET /call/recordings/:id/download` — Baixa o WAV mixado (ou H.264 com `?kind=video`) escopado à instância

[Labels](../guias-api/api-labels.md) · [Comunidades](../guias-api/api-community.md) ·
[Newsletters](../guias-api/api-newsletter.md) · [Chamadas](../guias-api/api-call.md)

## Chatwoot (instância)

- `POST /chatwoot`, `GET /chatwoot` — Criar/ler a configuração (segredos nunca retornam)
- `PUT|DELETE /chatwoot/:id` — Editar/remover
- `GET /chatwoot/sessions`, `DELETE /chatwoot/sessions/:id` — Mapeamentos de conversa
- `POST /chatwoot/webhook/:instanceId` — Webhook do Chatwoot (HMAC, sem apikey)

[Guia do Chatwoot](../guias-api/api-chatwoot.md)

## Typebot (instância)

- `GET|POST /typebot` — Listar/criar bots
- `PUT|DELETE /typebot/:id` — Editar/remover bot
- `GET /typebot/sessions` — Sessões
- `PUT /typebot/sessions/:id/status`, `POST /typebot/changeStatus` — Pausar/retomar sessão
- `DELETE /typebot/sessions/:id` — Remover sessão

## AI agents (instância)

- `GET|POST /ai` — Ler/criar a configuração do agente (segredo nunca retorna)
- `PUT|DELETE /ai/:id` — Editar/remover a configuração
- `GET /ai/sessions` — Sessões de conversa (histórico local ou conversation id do Dify)
- `DELETE /ai/sessions/:id` — Limpar uma sessão

Provedores: `openai` (qualquer API compatível com `/chat/completions`), `dify`
(chat app `blocking`) e `webhook` (n8n/HTTP). Veja o
[guia do agente de IA](../recursos-avancados/ai-agent.md).

## Cloud API (instância, Cloud)

Também respondem sob `/instance/cloud/...` (mesmas rotas, prefixo diferente).

- `GET|PUT /cloud/credentials`, `POST /cloud/verify`, `/cloud/register`, `/cloud/deregister` — Credenciais e registro
- `GET /cloud/diagnostics` — Diagnóstico do token, registro e webhook
- `POST /cloud/read` — Marcar lida e mostrar "digitando"
- `GET|POST /cloud/profile`, `POST /cloud/profile/picture` — Perfil comercial
- `POST /cloud/coexistence/sync` — Pedir contatos e histórico do app WhatsApp Business
- `GET /cloud/marketing-messages/status` — Onboarding da Marketing Messages API
- `GET /cloud/contacts/:contactId`, `POST /cloud/contacts/:contactId/reconcile`, `GET /cloud/identity-events` — Identidades (BSUID)
- `GET /cloud/account-events`, `GET /cloud/account-events/:id` — Eventos da conta
- `GET|POST /cloud/templates`, `GET|PUT|DELETE /cloud/templates/:name/:language`, `POST /cloud/templates/sync` — Templates (alias `/template`)
- `/cloud/business/...` — Números, WABA, analytics, catálogos e produtos
- `POST /cloud/embedded/start`, `GET /cloud/embedded/assets`, `POST /cloud/embedded/select` — Embedded Signup
- `/cloud/flows`, `/cloud/calling`, `/cloud/groups` — Programas opcionais (`CLOUD_FLOWS`, `CLOUD_CALLING`, `CLOUD_GROUPS`)

**Global:**
- `GET|POST /cloud/apps`, `PUT|DELETE /cloud/apps/:appId` — Apps Meta (segredo e verify token)
- `GET /cloud/admin/instances/:instanceId/diagnostics` — Diagnóstico de qualquer instância

**Pública (chamada pela Meta):**
- `GET|POST /webhook/cloud`, `GET|POST /webhook/cloud/:appId` — Webhook (POST assinado)
- `GET /cloud/embedded/callback` — Retorno do Embedded Signup

[Guia do Cloud API](../guias-api/api-cloud.md)

## Outros

- `GET /ws` e `POST /ws/ticket` — Eventos por WebSocket ([Sistema de Eventos](../recursos-avancados/events-system.md))
- `GET /passkey-ceremony/:token` e `POST .../response`, `.../confirm` — Pareamento por passkey ([guia](../guias-api/passkey-pairing.md))
- `GET /manager` — Painel web

---

## Recursos Adicionais

- **Swagger UI**: http://localhost:8081/swagger/index.html
- [Visão Geral da API](../guias-api/api-overview.md)
- [Autenticação](../conceitos-core/authentication.md)
- [Sistema de Eventos](../recursos-avancados/events-system.md)
- [Códigos de Erro](error-codes.md)
