# Variáveis de Ambiente

Referência rápida de variáveis de ambiente do WaMux.

Para documentação detalhada, consulte: [Configuração](../fundamentos/configuration.md)

---

## Obrigatórias

Só a conexão com o Postgres (`POSTGRES_AUTH_DB` e `POSTGRES_USERS_DB`), e o `docker-compose.yml` já define as duas.

| Variável | Descrição | Padrão |
|----------|-----------|--------|
| `GLOBAL_API_KEY` | Chave de administrador | Gerada no primeiro boot em `global-api-key`, na pasta acima de `LOG_DIRECTORY` |
| `DATABASE_SAVE_MESSAGES` | Salvar mensagens no banco | `true` |
| `DATABASE_SAVE_HISTORY_SYNC` | Salvar o histórico enviado pelo celular, até `MESSAGE_RETENTION_DAYS` | `true` |
| `TRUSTED_PROXIES` | Quem pode informar o IP do cliente: IPs/CIDRs ou `none` | Endereços privados, então um proxy no mesmo host, rede Docker ou LAN funciona sem configurar |

---

## Servidor

| Variável | Padrão | Descrição |
|----------|--------|-----------|
| `SERVER_PORT` | `8081` | Porta HTTP |
| `CLIENT_NAME` | `wamux` | Nome deste servidor. As instâncias pertencem ao nome com que foram criadas: ao trocá-lo, elas somem do manager e não reconectam até voltar ao nome antigo, sem perder dados. Servidores que compartilham um banco precisam de nomes diferentes. Também é o `NODE_ID` padrão |
| `OS_NAME` | `Linux` | Sistema operacional |
| `HTTP_COMPRESSION` | `true` | Compressão gzip das respostas (JSON e o painel). Defina `false` quando um proxy à frente (nginx/Traefik) já comprime, para não pagar o custo de CPU duas vezes. |

---

## Banco de Dados

| Variável | Descrição |
|----------|-----------|
| `POSTGRES_AUTH_DB` | Connection string banco de autenticação |
| `POSTGRES_USERS_DB` | Connection string banco de usuários |

**Formato:**
```env
POSTGRES_AUTH_DB=postgresql://user:pass@host:5432/wamux_auth?sslmode=disable
POSTGRES_USERS_DB=postgresql://user:pass@host:5432/wamux_users?sslmode=disable
```

---

## Retenção

| Variável | Padrão | Descrição |
|----------|--------|-----------|
| `MESSAGE_RETENTION_DAYS` | `365` | Dias de mensagens persistidas; `0` mantém para sempre |
| `MEDIA_RETENTION_DAYS` | = mensagens | Dias de mídia local; `0` mantém para sempre. Com retenção de mensagens, objetos do MinIO/S3 global são removidos quando nenhuma mensagem ainda referencia a URL |
| `SEND_OPERATION_RETENTION_DAYS` | `30` | Dias de operações idempotentes (`send_operations`) |
| `CHAT_READ_RETENTION_DAYS` | `0` | Dias de posições de leitura (`chat_reads`) |
| `CHAT_STATE_RETENTION_DAYS` | `0` | Dias de estado de chat (`chat_states`) |
| `TYPEBOT_SESSION_RETENTION_DAYS` | `0` | Dias de sessões do Typebot |
| `POLL_VOTE_RETENTION_DAYS` | `0` | Dias de votos de enquete |

O job de limpeza roda a cada 6 horas. `evo_cleanup_deleted_total{table}` no
`/metrics` mostra quantas linhas cada tabela perdeu.

---

## Logs

| Variável | Padrão | Valores | Descrição |
|----------|--------|---------|-----------|
| `DEBUG_ENABLED` | `INFO` | `DEBUG`, `INFO`, `WARN`, `ERROR` (ou `true`/`1` = `DEBUG`) | Nível de log do protocolo (whatsmeow) e do log do processo |
| `LOG_LEVEL` | `INFO` | `DEBUG`, `INFO`, `WARN`, `ERROR` | Nível mínimo dos logs por instância. `WARN` deixa de escrever as linhas informativas de cada evento e reduz em cerca de 25% a CPU de cada mensagem |
| `LOG_OUTPUT` | `file` | `file`, `console`, `both` | Destino dos logs por instância: arquivo em `LOG_DIRECTORY`, stderr (console) ou ambos. `console`/`both` gravam linhas JSON em stderr; `console` desabilita os arquivos lidos pelo visualizador do manager e `GET /instance/logs`. Logs do processo continuam em stderr |
| `WAMUX_MEDIA_CONCURRENCY` | `2` | Inteiro positivo | Teto global de operações pesadas de mídia simultâneas (downloads, uploads, conversões ffmpeg) |
| `WAMUX_MEDIA_TMPDIR` | _(raiz da store ou temp do SO)_ | Caminho | Diretório de todos os arquivos temporários/spool de mídia: downloads de entrada, álbuns, transcrição, conversão de GIF/vídeo e uploads Cloud |
| `WAMUX_SEND_DELAY_MS` | `0` | Inteiro não-negativo (ms) | Atraso base entre envios quando a instância não define `sendDelayMs` (máx. 60s) |
| `WAMUX_SEND_JITTER_MS` | `0` | Inteiro não-negativo (ms) | Jitter uniforme somado ao atraso entre envios quando a instância não define `sendJitterMs` |
| `WAMUX_OUTBOX_WORKERS` | `2` | Inteiro positivo | Workers do outbox de envios assíncronos (`/send/async/*`) |
| `WAMUX_OUTBOX_POLL_MS` | `1000` | Inteiro positivo (ms) | Intervalo de polling dos workers do outbox |
| `OPENAI_API_KEY` | _(vazio)_ | Segredo | Chave para o endpoint `POST /send/transcribe`; vazio desabilita (503) |
| `OPENAI_BASE_URL` | `https://api.openai.com/v1` | URL | Base da API OpenAI-compatível de transcrição |
| `OPENAI_TRANSCRIBE_MODEL` | `gpt-transcribe` | Modelo | Modelo de transcrição do endpoint OpenAI-compatível |
| `LOG_DIRECTORY` | `/app/logs` | - | Diretório de arquivos de log |
| `LOG_MAX_SIZE` | `100` | - | Tamanho máximo por arquivo (MB) |
| `LOG_MAX_BACKUPS` | `5` | - | Arquivos de backup a manter |
| `LOG_MAX_AGE` | `30` | - | Retenção em dias |
| `LOG_COMPRESS` | `true` | `true`/`false` | Compressão de logs antigos |

---

## Observabilidade

| Variável | Padrão | Valores | Descrição |
|----------|--------|---------|-----------|
| `METRICS_AUTH` | `admin` | `admin`, `loopback`, `none` | Autenticação do `/metrics` (ver `docs/operations/metrics-and-avatars.md`) |
| `MIN_FREE_DISK_BYTES` | `0` | Bytes | `/server/ready` e `/server/health` respondem 503 quando o disco de dados tem menos espaço livre que isso; `0` desativa |
| `MIN_FREE_DISK_PERCENT` | `0` | 0–100 | Idem, em percentual do filesystem; `0` desativa |
| `OTEL_TRACING_ENABLED` | `false` | Booleano | Ativa exportação de traces OpenTelemetry (OTLP/gRPC). O header W3C `traceparent` é sempre propagado |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `localhost:4317` | `host:porta` ou `http(s)://host:porta` | Endpoint do coletor OTLP/gRPC (usado quando o tracing está ativo) |
| `PPROF_ENABLED` | `false` | Booleano | Expõe `/debug/pprof` (protegido pela chave admin) |
| `CALL_RECORDING_ENABLED` | `false` | Booleano | Habilita `POST /call/recording/start|stop` (grava áudio WAV mixado + vídeo H.264 da chamada 1:1) |
| `CALL_RECORDING_DIR` | `<dataDir>/call-recordings` | Caminho | Diretório das gravações de chamada (responsabilidade de consentimento/retenção do operador) |

Além das séries por instância e Cloud, o `/metrics` expõe
`http_requests_total{method,route,status}`,
`http_request_duration_seconds{...}`,
`wamux_events_total{broker,result}`,
`wamux_events_delivery_total{broker,result}`,
`wamux_events_dlq_total{broker,reason}`,
`wamux_events_last_delivery_age_seconds{broker}`,
`wamux_calls_active{instance}`, `wamux_calls_total{direction,result}`,
`wamux_call_duration_seconds`, `wamux_call_setup_duration_seconds`,
`wamux_call_bridge_frames_total{kind}`, `wamux_call_bridge_drops_total{kind}`,
`wamux_call_video_keyframes_total`, `wamux_call_media_errors_total{stage}` e
`wamux_call_recordings_total{result}`.

---

## Conexão e Comportamento

| Variável | Padrão | Descrição |
|----------|--------|-----------|
| `CONNECT_ON_STARTUP` | `true` | Reconectar instâncias pareadas ao iniciar (desconexões explícitas via API permanecem paradas) |
| `STARTUP_CONNECT_CONCURRENCY` | `0` | Inteiro não-negativo | Máximo de conexões realmente em andamento no boot (claim + socket). `0` mantém o comportamento anterior sem limite |
| `STARTUP_CONNECT_JITTER_MS` | `0` | Inteiro não-negativo (ms) | Atraso aleatório uniforme de `0..N` ms antes de cada instância pareada conectar no boot; `0` desliga. Aplicado antes da aquisição do lease de ownership |
| `SEND_TIMEOUT_SECONDS` | `60` | Inteiro positivo (s) | Deadline de uma entrega síncrona: espera de reconexão, fila de envio por instância e espera de resposta do `SendMessage`. Timeout/cancelamento e erros ambíguos não fazem retry |
| `SEND_RECONNECT_WAIT_SECONDS` | `45` | Inteiro positivo (s) | Janela compartilhada de espera por um cliente conectado quando a instância está desconectada/reconectando; o ponteiro do client é atualizado após reconectar. Respeita o deadline do envio |
| `AUTH_STORE_UPGRADE_TIMEOUT_SECONDS` | `60` | Inteiro positivo (s) | Deadline do upgrade único do auth store do whatsmeow enquanto o mutex compartilhado está retido; em timeout o mutex é liberado e a próxima chamada tenta novamente |
| `WEBHOOK_FILES` | `true` | Enviar URLs de mídia em webhooks |
| `HISTORY_SYNC_DAYS` | `365` | Janela de histórico pedida ao celular no pareamento (0 desliga o pedido de histórico completo) |
| `HISTORY_SYNC_MAX_MB` | `1024` | Tamanho máximo do histórico pedido ao celular (MB) |
| `HISTORY_STORAGE_QUOTA_MB` | `1024` | Cota de armazenamento declarada ao celular (MB) |
| `RECONNECT_CONFLICT_LIMIT` | `10` | Fechamentos 440 consecutivos antes de bloquear a reconexão automática; `0` = ilimitado. A sessão é mantida para um connect manual |
| `WATCHDOG_MODE` | `report` | `off`, `report` (só registra o que faria) ou `on` (reconstrói o socket travado sem logout) |
| `WATCHDOG_MAX_REBUILDS` | `5` | Reconstruções consecutivas sem socket saudável antes de desistir daquela instância |
| `INSTANCE_IDLE_EVICT_MINUTES` | `0` | Remove o cliente em memória de uma instância desconectada após N minutos; banco, JID e sessão são mantidos. `0` desliga |
| `QRCODE_TERMINAL` | `true` | Desenha o QR Code no log da instância e no terminal (`docker logs`). `false` suprime nos dois |
| `QRCODE_MAX_COUNT` | `5` | Tentativas máximas de QR Code |
| `CHECK_USER_EXISTS` | `true` | Validar destinatário antes de enviar |

---

## Eventos

| Variável | Padrão | Descrição |
|----------|--------|-----------|
| `EVENT_IGNORE_GROUP` | `false` | Ignorar eventos de grupos |
| `EVENT_IGNORE_STATUS` | `false` | Ignorar eventos de status/stories |
| `WEBHOOK_URL` | - | URL para callbacks HTTP |
| `WEBHOOK_INCLUDE_TOKEN` | `true` | Inclui o token da instância no payload de eventos. `false` remove o token de webhooks, RabbitMQ, NATS e WebSocket; `instanceId`/`instanceName` continuam |
| `WEBHOOK_BACKLOG_BACKEND` | `memory` | Backend do backlog de webhooks: `memory` (atual, em RAM) ou `sqlite` (durável em disco; sobrevive a restart/crash e faz replay no boot) |
| `WEBHOOK_BACKLOG_PATH` | `<dataDir>/dbdata/webhook_backlog.db` | Arquivo SQLite do backlog durável (modo `sqlite`) |
| `WEBHOOK_BACKLOG_MAX_ROWS` | `100000` | Teto global de entregas pendentes no backlog durável; excedente cai em DLQ (`queue_full`) |
| `WEBHOOK_BACKLOG_MAX_BYTES` | `1073741824` | Teto global de bytes de payload/spool no backlog durável (1 GiB) |

---

## RabbitMQ (AMQP)

| Variável | Descrição |
|----------|-----------|
| `AMQP_URL` | URL de conexão RabbitMQ |
| `KAFKA_BROKERS` | _(vazio)_ | Lista separada por vírgulas | Brokers Kafka para o transporte de eventos por instância (`kafkaEnable`); vazio desabilita |
| `KAFKA_SASL_MECHANISM` | _(vazio)_ | `PLAIN`, `SCRAM-SHA-256` ou `SCRAM-SHA-512` | Autenticação SASL para clusters Kafka gerenciados |
| `KAFKA_SASL_USERNAME` / `KAFKA_SASL_PASSWORD` | _(vazio)_ | — | Credenciais SASL (obrigatórias com o mecanismo) |
| `KAFKA_TLS_ENABLED` | `false` | bool | TLS nas conexões com os brokers |
| `KAFKA_TLS_INSECURE_SKIP_VERIFY` | `false` | bool | Pular a verificação de CA dos brokers (apenas brokers autoassinados) |
| `WAMUX_SQS_QUEUE_URL` | _(vazio)_ | URL SQS | Fila SQS do transporte de eventos por instância (`sqsEnable`); vazio desabilita |
| `WAMUX_SQS_REGION` / `AWS_REGION` | _(vazio)_ | região AWS | Região da fila (fallback: host da URL) |
| `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` / `AWS_SESSION_TOKEN` | _(vazio)_ | — | Credenciais AWS para assinar as chamadas SQS |
| `AMQP_GLOBAL_ENABLED` | Habilitar filas globais |
| `AMQP_GLOBAL_EVENTS` | Eventos a publicar (separados por vírgula) |
| `AMQP_SPECIFIC_EVENTS` | Eventos específicos por instância |

**Exemplo:**
```env
AMQP_URL=amqp://user:pass@rabbitmq:5672/vhost
AMQP_GLOBAL_ENABLED=true
AMQP_GLOBAL_EVENTS=messages.upsert,messages.update,connection.update
```

---

## NATS

| Variável | Descrição |
|----------|-----------|
| `NATS_URL` | URL de conexão NATS |
| `NATS_GLOBAL_ENABLED` | Habilitar publicação global |
| `NATS_GLOBAL_EVENTS` | Eventos a publicar |

**Exemplo:**
```env
NATS_URL=nats://nats:4222
NATS_GLOBAL_ENABLED=true
NATS_GLOBAL_EVENTS=messages.upsert,connection.update
```

---

## MinIO/S3

| Variável | Descrição |
|----------|-----------|
| `MINIO_ENABLED` | Habilitar armazenamento S3-compatible |
| `MINIO_ENDPOINT` | Endpoint do servidor |
| `MINIO_ACCESS_KEY` | Access Key para autenticação |
| `MINIO_SECRET_KEY` | Secret Key para autenticação |
| `MINIO_BUCKET` | Nome do bucket |
| `MINIO_USE_SSL` | Utilizar HTTPS |
| `MINIO_REGION` | Região do bucket (AWS) |
| `S3_PUBLIC_READ` | Concede leitura pública (`s3:GetObject`) no bucket global. Padrão `false`: as URLs são presignadas e expiram |
| `INTEGRATIONS_ALLOW_PRIVATE` | Permite que webhooks, Typebot, Chatwoot, AI e S3 por instância alcancem endereços privados/loopback/metadata. Padrão `false`; habilite apenas para um n8n/MinIO interno |

**Exemplo:**
```env
MINIO_ENABLED=true
MINIO_ENDPOINT=localhost:9000
MINIO_ACCESS_KEY=minioadmin
MINIO_SECRET_KEY=minioadmin
MINIO_BUCKET=wamux-media
MINIO_USE_SSL=false
MINIO_REGION=us-east-1
```

---

## Proxy HTTP

| Variável | Descrição |
|----------|-----------|
| `PROXY_HOST` | Hostname do proxy |
| `PROXY_PORT` | Porta do proxy |
| `PROXY_USERNAME` | Usuário (opcional) |
| `PROXY_PASSWORD` | Senha (opcional) |
| `PROXY_POOL_FALLBACK` | Comportamento quando todos os proxies habilitados do pool estão cheios: `block` (padrão, recusa com 503) ou `direct` (conecta sem proxy, sem salvar nada) |

**Exemplo:**
```env
PROXY_HOST=proxy.empresa.com
PROXY_PORT=8080
PROXY_USERNAME=usuario
PROXY_PASSWORD=senha
```

---

## Recursos Adicionais

| Variável | Descrição |
|----------|-----------|
| `API_AUDIO_CONVERTER` | URL de serviço de conversão de áudio |
| `API_AUDIO_CONVERTER_KEY` | Chave de autenticação do conversor |

---

## Versão WhatsApp (Avançado)

| Variável | Descrição |
|----------|-----------|
| `WHATSAPP_VERSION_MAJOR` | Versão major do WhatsApp Web |
| `WHATSAPP_VERSION_MINOR` | Versão minor do WhatsApp Web |
| `WHATSAPP_VERSION_PATCH` | Versão patch do WhatsApp Web |

**⚠️ Atenção**: Modificar versão do WhatsApp pode resultar em bloqueio. Deixar vazio para usar versão automática.

---

## Exemplo Completo

```env
# Obrigatórias
GLOBAL_API_KEY=df16caad-d0d2-41b2-bec5-75b90048a0db
DATABASE_SAVE_MESSAGES=true

# Servidor
SERVER_PORT=8081
CLIENT_NAME=wamux
OS_NAME=Linux

# Banco de Dados
POSTGRES_AUTH_DB=postgresql://postgres:senha@postgres:5432/wamux_auth?sslmode=disable
POSTGRES_USERS_DB=postgresql://postgres:senha@postgres:5432/wamux_users?sslmode=disable

# Logs
DEBUG_ENABLED=INFO

# Comportamento
CONNECT_ON_STARTUP=true
WEBHOOK_FILES=true
CHECK_USER_EXISTS=true
EVENT_IGNORE_STATUS=true

# Webhook
WEBHOOK_URL=https://seu-servidor.com/webhook

# RabbitMQ (opcional)
AMQP_URL=amqp://admin:admin@rabbitmq:5672/default
AMQP_GLOBAL_ENABLED=true
AMQP_GLOBAL_EVENTS=messages.upsert,connection.update

# MinIO (opcional)
MINIO_ENABLED=true
MINIO_ENDPOINT=minio:9000
MINIO_ACCESS_KEY=minioadmin
MINIO_SECRET_KEY=minioadmin
MINIO_BUCKET=wamux-media
MINIO_USE_SSL=false
```

---

## Recursos

- **[Configuração Detalhada](../fundamentos/configuration.md)** - Documentação completa de cada variável
- **[.env.example](https://github.com/FelipeEstevanatto/wamux/blob/main/docker/examples/.env.example)** - Arquivo de exemplo com todas as variáveis

---

**Documentação WaMux v1.0**

---

## WhatsApp Cloud API (WABA)

O canal oficial da Meta é opcional e desabilitado por padrão. Os segredos da
Meta são cifrados em repouso com `WEBHOOK_HMAC_ENCRYPTION_KEY` (ou o fallback
legado `GLOBAL_ENCRYPTION_KEY`, ou a chave derivada de `GLOBAL_API_KEY` quando
nenhum dos dois está definido; definir `WEBHOOK_HMAC_ENCRYPTION_KEY` permite
rotacionar a chave admin sem perder os segredos salvos).

| Variável | Padrão | Descrição |
|----------|--------|-----------|
| `CLOUD_API_ENABLED` | `false` | Habilita criação de instâncias e as rotas do Cloud API |
| `CLOUD_API_GRAPH_BASE_URL` | `https://graph.facebook.com` | Base do Graph; use um servidor de teste apenas em desenvolvimento |
| `CLOUD_API_GRAPH_VERSION` | `v27.0` | Versão do Graph; confirme a versão suportada no deploy |
| `CLOUD_API_APP_ID` | vazio | App Meta inicial (seed de `cloud_apps`) |
| `CLOUD_API_APP_SECRET` | vazio | App secret inicial; criptografado no banco |
| `CLOUD_API_VERIFY_TOKEN` | vazio | Verify token inicial; o valor é salvo como hash |
| `CLOUD_API_HTTP_TIMEOUT_SECONDS` | `30` | Timeout de requisições JSON |
| `CLOUD_API_MEDIA_TIMEOUT_SECONDS` | `120` | Timeout de transferência de mídia |
| `CLOUD_API_MAX_WEBHOOK_BYTES` | `4194304` | Limite do corpo do webhook (a Meta documenta 3 MB) |
| `CLOUD_API_MAX_RESPONSE_HEADER_BYTES` | `1048576` | Limite de headers de resposta |
| `CLOUD_API_MAX_MEDIA_BYTES` | `104857600` | Limite de mídia de entrada |
| `CLOUD_API_MEDIA_WORKERS` | `2` | Workers de download de mídia |
| `CLOUD_API_WINDOW_HOURS` | `24` | Janela de atendimento |
| `CLOUD_API_RPS` | `8` | Piso do limitador adaptativo |
| `CLOUD_API_EMBEDDED_CONFIG_ID` | vazio | Configuration ID do Facebook Login for Business para Embedded Signup |
| `CLOUD_API_EMBEDDED_REDIRECT_URI` | vazio | Redirect URI exato do Embedded Signup |
| `CLOUD_GROUPS` | `false` | Flag do programa separado de Groups; não altera o envio core |
| `CLOUD_CALLING` | `false` | Flag do programa separado de Calling; exige infraestrutura WebRTC/SIP |
| `CLOUD_FLOWS` | `false` | Flag do programa separado de Flows |

> Envios `POST /messages` nunca são repetidos automaticamente. Um timeout é
> reportado como resultado incerto; o chamador deve consultar a operação em vez
> de reenviar às cegas.

O webhook público é `GET/POST /webhook/cloud` (ou `/webhook/cloud/:appId` para
múltiplos apps) e exige `X-Hub-Signature-256`. O callback precisa ser HTTPS e
público; `localhost` não é acessível pela Meta.
