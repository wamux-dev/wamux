# API de Chats

Documentação completa dos endpoints para gerenciar conversas (pin, arquivo, mute).

## 📋 Índice

- [Fixar Conversa](#fixar-conversa)
- [Desfixar Conversa](#desfixar-conversa)
- [Arquivar Conversa](#arquivar-conversa)
- [Desarquivar Conversa](#desarquivar-conversa)
- [Silenciar Conversa](#silenciar-conversa)
- [Dessilenciar Conversa](#dessilenciar-conversa)
- [Sincronizar Histórico](#sincronizar-histórico)

---

## Fixar Conversa

Fixa uma conversa no topo da lista de chats.

**Endpoint**: `POST /chat/pin`

**Headers**:
```
Content-Type: application/json
apikey: SUA-CHAVE-API
```

**Body**:
```json
{
  "chat": "5511999999999@s.whatsapp.net"
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `chat` | string | ✅ Sim | JID do chat (individual ou grupo) |

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "timestamp": "2025-11-11T10:30:00Z"
  }
}
```

**Exemplo cURL**:
```bash
# Fixar chat individual
curl -X POST http://localhost:8081/chat/pin \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "chat": "5511999999999@s.whatsapp.net"
  }'

# Fixar grupo
curl -X POST http://localhost:8081/chat/pin \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "chat": "120363XXXXXXXXXX@g.us"
  }'
```

---

## Desfixar Conversa

Remove a fixação de uma conversa.

**Endpoint**: `POST /chat/unpin`

**Body**:
```json
{
  "chat": "5511999999999@s.whatsapp.net"
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `chat` | string | ✅ Sim | JID do chat |

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "timestamp": "2025-11-11T10:30:00Z"
  }
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/chat/unpin \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "chat": "5511999999999@s.whatsapp.net"
  }'
```

---

## Arquivar Conversa

Move uma conversa para o arquivo.

**Endpoint**: `POST /chat/archive`

**Body**:
```json
{
  "chat": "5511999999999@s.whatsapp.net"
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `chat` | string | ✅ Sim | JID do chat |

**Nota**: Conversas arquivadas não aparecem na lista principal, mas ainda recebem mensagens.

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "timestamp": "2025-11-11T10:30:00Z"
  }
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/chat/archive \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "chat": "5511999999999@s.whatsapp.net"
  }'
```

---

## Desarquivar Conversa

Restaura uma conversa arquivada para a lista principal.

**Endpoint**: `POST /chat/unarchive`

**Body**:
```json
{
  "chat": "5511999999999@s.whatsapp.net"
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `chat` | string | ✅ Sim | JID do chat |

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "timestamp": "2025-11-11T10:30:00Z"
  }
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/chat/unarchive \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "chat": "5511999999999@s.whatsapp.net"
  }'
```

---

## Silenciar Conversa

Silencia notificações de uma conversa por 1 hora.

**Endpoint**: `POST /chat/mute`

**Body**:
```json
{
  "chat": "5511999999999@s.whatsapp.net"
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `chat` | string | ✅ Sim | JID do chat |

**Nota**: O silenciamento é fixo por **1 hora** (hard-coded no código: `1*time.Hour`). Para silenciar permanentemente, use o aplicativo WhatsApp.

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "timestamp": "2025-11-11T10:30:00Z"
  }
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/chat/mute \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "chat": "5511999999999@s.whatsapp.net"
  }'
```

---

## Dessilenciar Conversa

Remove o silenciamento de uma conversa.

**Endpoint**: `POST /chat/unmute`

**Body**:
```json
{
  "chat": "5511999999999@s.whatsapp.net"
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `chat` | string | ✅ Sim | JID do chat |

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "timestamp": "2025-11-11T10:30:00Z"
  }
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/chat/unmute \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "chat": "5511999999999@s.whatsapp.net"
  }'
```

---

### Marcar Conversa como Não Lida

**Endpoint**: `POST /chat/markunread`

Mostra a conversa como não lida nos dispositivos da conta. Corpo: `{"chat": "5511999999999@s.whatsapp.net"}`.

## Sincronizar Histórico

Solicita sincronização de histórico de mensagens antigas (WhatsApp Multi-Device).

**Endpoint**: `POST /chat/history-sync`

> A resposta só confirma que o pedido foi enviado: o celular responde depois, se tiver mensagens para enviar. Com `DATABASE_SAVE_MESSAGES=true` e `DATABASE_SAVE_HISTORY_SYNC=true`, o que chegar é salvo no histórico sem baixar a mídia automaticamente. As referências de mídia recebidas ficam guardadas para recuperação sob demanda, inclusive em linhas antigas que ainda não tinham uma referência, sem alterar o conteúdo ou a mídia já salva.

**Body**:
```json
{
  "messageInfo": {
    "Chat": "5511999999999@s.whatsapp.net",
    "IsFromMe": false,
    "IsGroup": false,
    "ID": "3EB0C5A277F7F9B6C599",
    "Timestamp": "2025-11-11T10:00:00Z"
  },
  "count": 50
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `messageInfo` | object | ✅ Sim | Informações da mensagem de referência |
| `messageInfo.Chat` | string | ✅ Sim | JID do chat |
| `messageInfo.IsFromMe` | bool | ✅ Sim | Se a mensagem foi enviada por você |
| `messageInfo.IsGroup` | bool | ✅ Sim | Se é um grupo |
| `messageInfo.ID` | string | ✅ Sim | ID da mensagem de referência |
| `messageInfo.Timestamp` | string | ✅ Sim | Timestamp da mensagem |
| `count` | int | ✅ Sim | Número de mensagens para sincronizar |

**Nota**: Este endpoint é usado para sincronizar mensagens antigas do histórico do WhatsApp Multi-Device. Requer uma mensagem de referência válida.

### Fila de Sincronização de Histórico

Para pedidos em segundo plano com fila, limite de frequência, status, cancelamento e retomada:

- `POST /chat/history-sync/jobs` — enfileira `{"chat":"...","count":50}` (ou `messageInfo`), retorna `202` com `job_id` e status `queued`.
- `GET /chat/history-sync/jobs` — lista os trabalhos recentes da instância.
- `GET /chat/history-sync/jobs/{jobId}` — consulta um trabalho (`queued`, `running`, `waiting`, `completed`, `timeout`, `failed` ou `cancelled`).
- `DELETE /chat/history-sync/jobs/{jobId}` — cancela um trabalho enfileirado/em andamento.
- `POST /chat/history-sync/jobs/{jobId}/resume` — reenfileira um trabalho cancelado, com falha, timeout ou concluído.

Os trabalhos são persistidos na tabela PostgreSQL `background_jobs` (migração 0053), com lease por nó, retomada automática após reinício/expiração de lease, retry automático com backoff (até 3 tentativas), limite de 25 trabalhos ativos por instância e retenção de 7 dias para finalizados. O servidor processa um trabalho por vez por instância, com intervalo mínimo entre envios ao celular; cada resposta registra `messages` (quantidade devolvida) e tentativas. O painel de configurações da instância mostra o diagnóstico dessa fila.

### Contexto ao redor de uma mensagem

`GET /chat/history/context?chat=...&message_id=...&limit=50` devolve uma janela de mensagens centralizada no acerto da busca (`has_older`/`has_newer`), permitindo que o gerenciador abra um resultado antigo sem buscar todas as páginas intermediárias. Com `direction=older` ou `direction=newer`, retorna a página adjacente ao `message_id` para carregar mais mensagens ao redor do contexto. O gerenciador também mescla novas mensagens recebidas em tempo real nesse contexto.

### Galeria paginada de mídias

`GET /chat/media-gallery?chat=...&limit=60` é uma paginação real por keyset (cursor `before`/`before_id`, `has_more`, `next_cursor`) com filtros opcionais `from`/`until` (data ISO ou timestamp salvo), `sender` (número/JID), `type` (`image|video|audio|document|sticker`) e `state` (`stored|missing|recoverable|needs_history_sync|unavailable`). Cada linha inclui `media_state` calculado. Também é permitida para instâncias Cloud porque lê o histórico salvo.

### Informações do contato

`GET /chat/contact-info?jid=...` resolve um remetente de mensagem/status para `name`, `phone`/`number`, `chat_jid` canônico (conversa direta) e `jid`, usando contatos, PushName e mapeamento LID→número da instância. Exige WhatsApp Web (WA Web); o gerenciador exibe um painel à direita limitado à área da conversa (redimensionando o chat em telas largas para continuar utilizável) e usa fallback local se indisponível.

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "Timestamp": "2025-11-11T10:30:00Z",
    "ID": "abc123",
    "ServerID": 12345
  }
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/chat/history-sync \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "messageInfo": {
      "Chat": "5511999999999@s.whatsapp.net",
      "IsFromMe": false,
      "IsGroup": false,
      "ID": "3EB0C5A277F7F9B6C599",
      "Timestamp": "2025-11-11T10:00:00Z"
    },
    "count": 50
  }'
```

---

## Recuperar Mídia de uma Mensagem

Baixa e guarda novamente o anexo de uma mensagem salva cujo arquivo não está disponível no servidor (por exemplo, itens que vieram de uma sincronização de histórico ou cujo download falhou no recebimento). Também é possível usar o botão **Obter arquivo** no lugar dos placeholders `[image]`, `[video]`, `[audio]` e **Não salvo** do gerenciador.

**Endpoint**: `POST /chat/media/{messageId}/retry`

**Exemplo cURL**:

```bash
curl -X POST http://localhost:8081/chat/media/3EB0C5A277F7F9B6C599/retry \
  -H "apikey: SUA-CHAVE-API"
```

**Resposta de Sucesso (200)**:

```json
{
  "message": "success",
  "data": {
    "status": "recovered",
    "media_url": "/chat/media/3EB0C5A277F7F9B6C599",
    "media_mimetype": "image/jpeg"
  }
}
```

- `data.status: "recovered"` — o arquivo foi baixado, gravado no armazenamento local/S3 e a mensagem já pode ser exibida ou baixada por `GET /chat/media/{messageId}`. `media_url`/`media_mimetype` são preenchidos quando disponíveis para o gerenciador atualizar a bolha sem recarregar a conversa.
- `data.status: "pending"` — o servidor pediu ao celular um retry de mídia ou uma pequena sincronização de histórico; aguarde alguns segundos e repita a chamada (o próprio servidor também acompanha a recuperação em segundo plano). O gerenciador repete automaticamente por alguns instantes.
- `400 media_reference_unavailable` — o WhatsApp não forneceu uma cópia recuperável do anexo (por exemplo, imagens de histórico sem `direct_path`/`mediaKey`); a linha recebe um marcador interno para não ficar em `pending` para sempre.

Mensagens recebidas ao vivo e sincronizações de histórico novas guardam a referência de mídia do WhatsApp (`direct_path`, chave, hashes e tamanho) na linha do histórico. Para linhas antigas sem essa referência, a primeira chamada pede ao celular uma sincronização sob demanda; quando o histórico chega, a referência é preenchida e o download é concluído automaticamente. Se a mensagem for a mais recente (ou única) da conversa, o pedido usa o modo de histórico reverso (`INITIAL_REVERSE_HISTORY`) para incluir as mensagens mais novas, em vez de exigir uma mensagem mais nova como âncora. O download de recuperação respeita o limite de tamanho durante a escrita em disco, o espaço livre e o limite global de downloads de mídia; arquivos grandes de um retry de mídia vão direto para o armazenamento local/S3. Requer a instância conectada no WhatsApp Web; funciona apenas para mensagens `image`, `video`, `audio`, `document` e `sticker`.

### Recuperar Todas as Mídias Ausentes de uma Conversa

Encontra os anexos ausentes mais recentes da conversa e faz **uma única** solicitação de histórico para o celular cobrindo essas mensagens; um observador em segundo plano baixa cada anexo cuja referência chegar nesse lote.

**Endpoint**: `POST /chat/media/recover`

**Exemplo cURL**:

```bash
curl -X POST http://localhost:8081/chat/media/recover \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{"chat":"5511999999999@s.whatsapp.net","limit":50}'
```

**Resposta de Sucesso (200)**:

```json
{
  "message": "success",
  "data": {
    "status": "pending",
    "total": 3,
    "recovered": 0,
    "pending": 2,
    "unavailable": 1
  }
}
```

- `limit` é opcional (padrão 50, máximo 100) e limita quantas linhas ausentes recentes são consideradas.
- `job_id` identifica o trabalho de recuperação; `GET /chat/media-recovery/jobs` devolve o progresso (`pending`, `recovered`, `unavailable`, `errors`).
- `pending > 0` indica que o lote de histórico e/ou os downloads ainda estão em andamento; o gerenciador atualiza a conversa automaticamente por alguns instantes. `unavailable` conta anexos que o WhatsApp não conseguiu fornecer.

### Auditoria e arquivo de mídias da instância

Os trabalhos de recuperação em lote e as execuções de auditoria também são persistidos em `background_jobs` (mesmo lease/retomada/retry/retenção; limite de 50 recuperações ativas por instância). Jobs interrompidos por reinício ou queda de nó são recolocados na fila automaticamente e continuam a partir do estado persistido; o histórico de estado sobrevive a reinícios.

- `POST /chat/media-recovery/audit` — inicia uma auditoria limitada em segundo plano (`{"chat":"opcional","limit":20,"recover":true}`), classificando ausentes como `recoverable`, `needs_history_sync` e `unavailable` e recuperando os chats mais afetados (até 10) quando `recover` não é `false`. Retorna o estado inicial/sumário.
- `GET /chat/media-recovery/audit` — estado da auditoria atual/última (totais, por conversa, conversa atual, erros).
- `POST /chat/media-recovery/audit/cancel` — solicita cancelamento após a conversa atual.
- `GET /chat/media-recovery/jobs` — trabalhos de recuperação em lote recentes e seus contadores.
- `GET /chat/media-recovery/archive?chat=...` — transmite um `.zip` com os anexos armazenados localmente e `manifest.json` listando mídias armazenadas e ausentes (com `media_state`).

O histórico também expõe `media_state` calculado em cada mensagem (`stored`, `recoverable`, `needs_history_sync`, `unavailable`) para a galeria do gerenciador filtrar anexos e indicar os que podem ser recuperados.

---

## Fluxos de Uso Comuns

### Organizar Conversas Prioritárias

```bash
# 1. Fixar conversas importantes
curl -X POST http://localhost:8081/chat/pin \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{"chat": "5511999999999@s.whatsapp.net"}'

# 2. Arquivar conversas antigas
curl -X POST http://localhost:8081/chat/archive \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{"chat": "5511888888888@s.whatsapp.net"}'
```

### Gerenciar Notificações

```bash
# Silenciar grupo temporariamente (1 hora)
curl -X POST http://localhost:8081/chat/mute \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{"chat": "120363XXXXXXXXXX@g.us"}'

# Reativar notificações
curl -X POST http://localhost:8081/chat/unmute \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{"chat": "120363XXXXXXXXXX@g.us"}'
```

### Limpar Lista de Chats

```bash
# Arquivar múltiplas conversas
CHATS=("5511111111111@s.whatsapp.net" "5511222222222@s.whatsapp.net" "5511333333333@s.whatsapp.net")

for chat in "\${CHATS[@]}"; do
  curl -X POST http://localhost:8081/chat/archive \
    -H "Content-Type: application/json" \
    -H "apikey: SUA-CHAVE-API" \
    -d "{"chat": "$chat"}"
done
```

---

## Códigos de Erro Comuns

| Código | Erro | Solução |
|--------|------|---------|
| 400 | `chat is required` | Forneça o campo `chat` |
| 500 | `instance not found` | Instância não conectada |
| 500 | `invalid phone number` | JID inválido (formato incorreto) |

---

## Boas Práticas

### 1. Validar JID
Sempre use JIDs no formato correto:
- Chat individual: `5511999999999@s.whatsapp.net`
- Grupo: `120363XXXXXXXXXX@g.us`

### 2. Gerenciar Estado
Mantenha controle do estado dos chats na sua aplicação:
- Registre quais chats estão fixados, arquivados e silenciados
- Lembre-se: um chat não pode estar fixado e arquivado ao mesmo tempo
- Ao fixar um chat, ele é automaticamente desarquivado pelo WhatsApp

### 3. Silenciamento Temporário
Lembre-se que o mute dura apenas 1 hora. Para silenciamento permanente:
- Use o aplicativo WhatsApp nativo
- Ou implemente lógica para re-silenciar periodicamente

### 4. Limite de Chats Fixados
O WhatsApp permite fixar até **3 chats** no topo. Não há validação na API, mas isso é uma limitação do WhatsApp.

### 5. Sincronização de Histórico
Use com cuidado - sincronizar histórico consome recursos. Recomendações:
- Sincronize no máximo **100 mensagens** por vez
- Aguarde resposta antes de nova sincronização
- Use apenas quando necessário (nova instalação, restauração)

---

## Mensagens Temporárias (WA Web)

**Endpoint**: `POST /chat/ephemeral`

Liga ou desliga as mensagens temporárias de uma conversa. `expiration` é em
segundos: `0` desliga; os apps oficiais usam `86400` (24 h), `604800` (7 dias) e
`7776000` (90 dias).

```json
{
  "chat": "5511999999999@s.whatsapp.net",
  "expiration": 86400
}
```

Depois disso as mensagens enviadas pela API para essa conversa levam o mesmo
temporizador.

---


## Diferenças de Comportamento

### Fixar vs Arquivar
- **Fixar**: Mantém conversa no topo (máx 3)
- **Arquivar**: Remove da lista principal, mas mantém notificações

### Mute vs Archive
- **Mute**: Silencia notificações, mas chat permanece visível
- **Archive**: Oculta chat, mas notificações continuam (a menos que também esteja mutado)

### Para Combinar
```bash
# Arquivar E silenciar (para "esconder" completamente)
curl -X POST http://localhost:8081/chat/archive ...
curl -X POST http://localhost:8081/chat/mute ...

# Fixar (automaticamente desarquiva)
curl -X POST http://localhost:8081/chat/pin ...
```

---

## Próximos Passos

- [API de Labels](./api-labels.md) - Organizar chats com etiquetas
- [API de Mensagens](./api-messages.md) - Gerenciar mensagens
- [API de Grupos](./api-groups.md) - Gerenciar grupos
- [Visão Geral da API](./api-overview.md)

---

**Documentação gerada para WaMux v1.0**
