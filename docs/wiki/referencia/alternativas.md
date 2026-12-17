# Alternativas e ecossistema

O WaMux é um dos vários gateways HTTP open source para WhatsApp. Este
comparativo reúne os principais projetos self-hosted comparáveis — o que cada
um usa por baixo, como é licenciado e onde o WaMux se encaixa. Os dados de
projetos externos foram conferidos em novembro/dezembro de 2026 (artigo
comparativo da WACrew com dados de nov/2026 e os repositórios no GitHub);
`—` significa "não verificado nesta análise", não necessariamente "não tem".

## Servidores REST self-hosted

### Identidade: engine, linguagem, licença e maturidade

| Projeto | Engine | Linguagem | Licença | Banco | Maturidade |
|---|---|---|---|---|---|
| **WaMux** (este projeto) | hypermeow (fork whatsmeow, protocolo Web) + meowcaller (chamadas) + canal Cloud oficial (Meta) | Go | Apache-2.0 + condições de marca herdadas, sem ativação nem telemetria | PostgreSQL (SQLite só para dev) | 1.5.0; fork muito modificado do Evolution Go 0.7.2 |
| [Evolution API](https://github.com/evolution-foundation/evolution-api) | Baileys **ou** Cloud oficial (Meta) | TypeScript | Apache-2.0 **com condições extras** (logo e crédito na UI) | PostgreSQL ou MySQL (Prisma) | ~10.100 stars (nov/2026)¹ |
| [Evolution in Purple](https://github.com/purple-dice/evolution-in-purple) | Baileys ou Cloud oficial (herdados) | TypeScript | Apache-2.0 + condições (herdada) | PostgreSQL ou MySQL (herdado) | Fork pessoal do Evolution API (3 stars) |
| [Evolution Go](https://github.com/evolution-foundation/evolution-go) | whatsmeow | Go | Apache-2.0 + ativação por licença (gate/heartbeat) | PostgreSQL | Base original do WaMux (0.7.2) |
| [WAHA](https://github.com/devlikeapro/waha) | WEBJS/WPP (browser), NOWEB (Baileys), GOWS (whatsmeow via gRPC) | TypeScript (+ Go no GOWS) | Apache-2.0 (core) | SQLite, MongoDB ou PostgreSQL² | ~7.800 stars; recursos Plus no core desde 2026.6¹ |
| [WuzAPI](https://github.com/asternic/wuzapi) | whatsmeow | Go | MIT | SQLite por padrão, PostgreSQL opcional | ~1.100 stars, 507 forks |
| [WPPConnect Server](https://github.com/wppconnect-team/wppconnect-server) | Browser (wa-js) | TypeScript | Apache-2.0 | — | ~1.060 stars¹ |
| [WPPConnect Server Go](https://github.com/wppconnect-team/wppconnect-server-go) | whatsmeow (fork WPPConnect) | Go | Apache-2.0 | SQLite pure-Go (sem CGO) | Novo (5 stars); compatível em rotas com o WPPConnect Server |
| [ApiMe](https://github.com/open-apime/apime) | whatsmeow | Go | MIT | PostgreSQL ou SQLite (Redis opcional) | v1.6.12 (dez/2026); repo no GitHub retornou 404 na consulta |
| [WhatsGoAPI](https://github.com/moothz/whatsgoapi) | whatsmeow (fork vendorizado) | Go | Não indicada (sem LICENSE) | PostgreSQL + MinIO | Novo/pequeno (2 stars), extraído do projeto ravena-ai |
| [ZapMeow](https://github.com/capsulbrasil/zapmeow) | whatsmeow | Go | Não indicada (sem LICENSE) | SQLite (arquivo local) + Redis | Pequeno (64 stars, 18 forks) |

### Recursos

| Projeto | Cloud oficial (Meta) | UI gerencial | Histórico persistido | Eventos | Integrações prontas | Observabilidade |
|---|---|---|---|---|---|---|
| **WaMux** | Sim, opt-in (coexistence, BSUID, templates, grupos/calling/flows opcionais) | Sim, embarcada (PT/EN) | Sim, com busca (`/chat/history`) | Webhook HMAC, RabbitMQ, NATS, **Kafka**, WebSocket | Typebot, MCP (tools via stdio/HTTP), transcrição OpenAI-compatível | Prometheus `/metrics`, `/server/health` |
| Evolution API | Sim | Sim (UI com logo/crédito obrigatórios) | — | Webhook, RabbitMQ, Kafka¹ | Typebot, Chatwoot, n8n, Dify, OpenAI | — |
| Evolution in Purple | Sim (herdado) | Sim (herdado; + exemplos Prometheus/Grafana) | — (herdado) | Idem Evolution API (herdado) | Typebot, Chatwoot, Dify, OpenAI (herdados) | Prometheus (exemplos no repo) |
| Evolution Go | Não na base 0.7.2 | Sim (manager herdado pelo WaMux) | — | — | — | — |
| WAHA | Não consta (engines são do WhatsApp Web) | Sim (dashboard + Swagger) | — | Webhook | — | — |
| WuzAPI | Não | Sim (dashboard + cliente web) | Sim (com trim configurável) | Webhook HMAC (global/por usuário), RabbitMQ | — | Endpoint de health |
| WPPConnect Server | Não | — | — | Webhook | — | — |
| WPPConnect Server Go | Não | Opcional (módulo expandido) | Persistência SQLite (sessões) | Webhook (HMAC opcional), log durável de eventos | Exemplo n8n no repo | Health/readiness, métricas (módulo expandido) |
| ApiMe | Não consta | Sim (dashboard embutido) | Persistência Postgres/SQLite | Webhook HMAC (+ fila interna/Redis) | SDK oficial TypeScript (@open-apime/sdk) | Health check; Sentry opcional |
| WhatsGoAPI | Não | Não (scripts CLI + Swagger UI) | Sim (Postgres; sessões e dados) | Webhook por instância (opcional) | — | — |
| ZapMeow | Não | Não (Swagger UI) | Sync de histórico configurável | Webhook (WEBHOOK_URL), Redis | — | — |

¹ Dado de fonte externa datada (nov/2026) ou não verificado nesta análise.
² Backends de storage via SessionManagerPlus, conforme a documentação do projeto.

## As bibliotecas sob os servidores

| Biblioteca | Abordagem | Linguagem | Licença | Quem usa |
|---|---|---|---|---|
| [Baileys](https://github.com/WhiskeySockets/Baileys) | WebSocket, sem browser | TypeScript | MIT | Evolution API, WAHA (NOWEB) |
| [whatsmeow](https://github.com/tulir/whatsmeow) | WebSocket, sem browser | Go | MPL-2.0 | WaMux, Evolution Go, WuzAPI, WAHA (GOWS), WPPConnect Server Go (fork) |
| [whatsapp-web.js](https://github.com/wwebjs/whatsapp-web.js) | Browser (Puppeteer) | JavaScript | Apache-2.0 | WAHA (WEBJS) |
| [WPPConnect](https://github.com/wppconnect-team/wppconnect) | Browser | TypeScript | Ver repositório | WPPConnect Server, WAHA (WPP) |
| [Venom](https://github.com/vynect/venom) | Browser | TypeScript | Apache-2.0 | Projetos mais antigos/legados |
| [wa-rs](https://github.com/homun-app/wa-rs) | WebSocket, sem browser | Rust | MIT | Biblioteca — não é servidor REST (fork de whatsapp-rust; upstream ativo em oxidezap/whatsapp-rust) |

## Engine é a decisão principal

A escolha que mais importa é a de baixo nível:

- **Browser** (WAHA WEBJS/WPP, WPPConnect Server, whatsapp-web.js, Venom):
  roda o WhatsApp Web de verdade, então o comportamento é o do cliente web.
  Cada sessão custa um browser inteiro (memória/CPU), e mudanças na Web quebram
  a automação.
- **Protocolo WebSocket** (Baileys, whatsmeow): fala direto com os servidores
  do WhatsApp, sem browser por sessão — bem mais leve. Em compensação, mudanças
  de protocolo quebram a conexão até a biblioteca ser atualizada.

## Como escolher

- **Ecossistema e integrações prontas** (Chatwoot, n8n, Dify, OpenAI):
  Evolution API.
- **Escolha de engine por sessão** (browser ou protocolo, inclusive whatsmeow
  via GOWS) com dashboard: WAHA.
- **Binário Go simples, SQLite por padrão, baixo consumo**: WuzAPI (MIT) ou
  WPPConnect Server Go (compatibilidade com as rotas do WPPConnect Server).
- **Go multi-instância com dashboard e SDK oficial em TypeScript**: ApiMe.
- **Wrapper REST mínimo sobre whatsmeow** (multi-instância, SQLite, sem manager): ZapMeow.
- **Biblioteca para apps Rust** (não é um servidor): wa-rs.
- **WaMux**: Go/whatsmeow com manager completo, canal oficial Cloud API
  (incluindo coexistence) no mesmo gateway, Typebot nos dois canais, pareamento
  por passkey, limites por instância, outbox assíncrono durável, pacing de
  envios, servidor MCP e operação em frota (leases no Postgres),
  sem ativação nem telemetria.

## Onde o WaMux se encaixa

**Performance e footprint.** O custo por sessão é determinado pela classe do
engine, não pelo wrapper: engines de browser (WAHA WEBJS/WPP, WPPConnect
Server, whatsapp-web.js) rodam um Chromium por sessão — a pesquisa de scaling
de 2026 cita 300–500 MB por instância browser contra 50–100 MB em Baileys
(WebSocket), e os tetos documentados do WAHA são ~50 sessões WEBJS ou
~500 NOWEB por servidor. WaMux, WuzAPI, Evolution Go, ApiMe, WhatsGoAPI e
ZapMeow ficam na classe de protocolo (whatsmeow): a wiki do WaMux cita
50–100 MB conservadores por instância conectada, e os benchmarks locais
mostram que o pipeline HTTP é ~0,1% de um envio real — o round-trip do
WhatsApp domina. Em mídia grande, o WuzAPI publica medições próprias de
preparação file-backed com alocação quase constante (~70 KB de heap para
1–100 MiB); o WaMux faz streaming para disco acima de 64 MiB, mas sem a mesma
disciplina de preparação — é um ponto onde ele está à frente.

**Envio síncrono vs. outbox.** O caminho padrão do WaMux é síncrono (a
requisição espera o ACK do WhatsApp), e há um outbox assíncrono durável
(`202` + fila + workers com retry/backoff, `POST /send/async/*`) equivalente
ao do ApiMe: o benchmark comparativo em `benchmarks/` deste repo modela isso
com RTT de 20 ms — a requisição cai de ~20 ms para ~23 ns no enqueue, mas a
vazão por cliente **não muda**, porque o lock de envio do whatsmeow serializa
por cliente. O outbox é um recurso de latência/durabilidade (sobrevive a
crash, retenta), não de throughput.

**UI.** O manager do WaMux é um SPA React embarcado e completo (instâncias,
pareamento, tela de mensagens ao vivo, feed de eventos, API tester, PT/EN).
Evolution API tem o Evolution Manager; WAHA tem dashboard voltado a sessões
+ Swagger; WuzAPI tem dashboard e um cliente web em Svelte; ApiMe tem
dashboard renderizado no servidor Go; ZapMeow e WhatsGoAPI expõem só
Swagger/scripts.

**Operação.** WaMux e Evolution API são plataformas (Postgres, filas,
histórico, métricas); WuzAPI, WPPConnect Server Go e ZapMeow são serviços
de sessão única mais simples. Para múltiplos servidores compartilhando o
mesmo banco, o WaMux usa leases de ownership no Postgres — modelos com
Redis/filas (ApiMe) ou sessões sticky por servidor (WAHA) também resolvem,
cada um com seus trade-offs.

**Licença e governança.** WaMux é Apache-2.0 com as condições de marca
herdadas da Evolution Go (manter logo/crédito e aviso de uso; ver `LICENSE`),
mas **sem ativação, heartbeat de licença nem telemetria**. Evolution Go exige
ativação por licença; Evolution API soma condições de marca ao Apache-2.0 (e a
série 2.4 RC introduz gate de licença); ZapMeow e WhatsGoAPI não incluem
arquivo de licença (todos os direitos reservados por padrão).

**Maturidade.** Evolution API e WAHA lideram em comunidade e integrações
prontas (n8n, Dify, OpenAI-chatbot na Evolution). O WaMux é o
mais jovem dos três "completos" (1.5.0, fork do Evolution Go 0.7.2 muito
modificado): seu diferencial é combinar a classe de performance do
whatsmeow com canal oficial Cloud completo — coexistence, identidade
BSUID, Embedded Signup, programas opt-in de grupos/calling/flows — e
pareamento por passkey, num único gateway sem gate de licença. Transmissões de eventos: webhook HMAC,
RabbitMQ, NATS, Kafka (SASL/TLS), SQS e WebSocket.

## Limitações relativas do WaMux

- **Ecossistema de integrações**: Typebot e Chatwoot (ambos com
  página no manager) são as integrações de atendimento nativas, além de
  MCP e transcrição; Dify, Flowise e n8n como produto continuam
  território da Evolution API/WAHA. O SDK oficial TypeScript
  (`@wamux/sdk`) cobre o núcleo (instâncias, envio, chats, mensagens,
  usuários); endpoints de cauda longa seguem pela API/OpenAPI.
- **Chamadas de voz/vídeo**: chamadas 1:1 reais com ponte de mídia
  (PCM/H.264 via WebSocket) sobre o fork hypermeow + biblioteca meowcaller
  — o custo foi trocar a engine whatsmeow oficial pela fork. Sem chamadas
  em grupo; o programa opt-in de calling da Cloud API continua separado.
- **Sem engine de browser**: se o protocolo mudar, o WaMux espera o
  whatsmeow atualizar — WAHA/WPPConnect podem trocar para o engine browser
  na mesma instalação.
- **Pipeline de mídia file-backed desde 1.4.1, com ressalvas residuais**:
  entrada grande ou sem tamanho declarado já baixa direto para disco via
  `DownloadToFile` e o envio usa spool/`StoreReader`/`SendMediaStream`. Ainda
  restam pontos que alocam proporcionalmente ao arquivo: o encode base64 do
  evento de webhook (limitado a 5 MiB por padrão), o read-back de
  `/message/downloadmedia` (até 2 GiB), a string base64 do corpo JSON de
  `/send/media`, e `WAMUX_MEDIA_TMPDIR` ainda não controla todo o spool. O
  WuzAPI faz o pipeline inteiro file-backed com alocação ~constante por
  operação (ver a nota de performance acima); no WaMux isso ainda está sendo
  fechado e medido.
- **Deploy Postgres-centrado**: instalações mínimas são mais simples com
  binários SQLite (WuzAPI, WPPConnect Server Go, ZapMeow); no WaMux o
  SQLite é fallback de desenvolvimento. Sem usuários/RBAC (chave global +
  tokens por instância) e sem pool de proxies por instância.

## Ressalva comum

Nenhum engine não oficial é a API oficial: usar WhatsApp Web via automação ou
bibliotecas de protocolo pode violar os termos do WhatsApp e resultar em
banimento do número — o aviso está no README do WuzAPI e nas nossas
[Fork Notes](../../../FORK_NOTES.md). Para uso comercial em escala, o caminho
suportado é a API oficial (WhatsApp Business Platform/Cloud API).

## Fontes

- [WACrew — Open-source WhatsApp APIs, WAHA, Evolution API, WuzAPI and the libraries under them](https://wacrew.com.br/en/open-source-whatsapp-api) (dados de nov/2026)
- Repositórios no GitHub: [evolution-api](https://github.com/evolution-foundation/evolution-api),
  [evolution-go](https://github.com/evolution-foundation/evolution-go),
  [waha](https://github.com/devlikeapro/waha),
  [wuzapi](https://github.com/asternic/wuzapi),
  [wppconnect-server](https://github.com/wppconnect-team/wppconnect-server),
  [wppconnect-server-go](https://github.com/wppconnect-team/wppconnect-server-go)
  [evolution-in-purple](https://github.com/purple-dice/evolution-in-purple),
  [wa-rs](https://github.com/homun-app/wa-rs),
  [apime](https://github.com/open-apime/apime) (via pkg.go.dev v1.6.12),
  [whatsgoapi](https://github.com/moothz/whatsgoapi)
  [zapmeow](https://github.com/capsulbrasil/zapmeow)
- Local: [`FORK_NOTES.md`](../../../FORK_NOTES.md) (linhagem e diferenças vs. Evolution Go)
