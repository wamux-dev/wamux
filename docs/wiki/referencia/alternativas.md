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
| **WaMux** (este projeto) | whatsmeow (protocolo Web) + canal Cloud oficial (Meta) | Go | Apache-2.0, sem ativação nem telemetria | PostgreSQL (SQLite só para dev) | 1.2.0; fork muito modificado do Evolution Go 0.7.2 |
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
| **WaMux** | Sim, opt-in (coexistence, BSUID, templates, grupos/calling/flows opcionais) | Sim, embarcada (PT/EN) | Sim, com busca (`/chat/history`) | Webhook HMAC, RabbitMQ, NATS, WebSocket | Typebot | Prometheus `/metrics`, `/server/health` |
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
  por passkey, limites por instância e operação em frota (leases no Postgres),
  sem ativação nem telemetria.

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
