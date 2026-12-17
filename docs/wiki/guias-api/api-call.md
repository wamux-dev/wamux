# API de Chamadas

Chamadas reais de voz/vídeo 1:1 sobre o canal WhatsApp Web, com ponte de
mídia PCM/H.264 via WebSocket (motor VoIP puro-Go meowcaller sobre o fork
hypermeow). Chamadas recebidas também chegam pelos eventos de webhook
`CallOffer`/`CallAccept`/`CallTerminate` existentes.

## 📋 Índice

- [Iniciar Chamada](#iniciar-chamada)
- [Aceitar Chamada](#aceitar-chamada)
- [Encerrar Chamada](#encerrar-chamada)
- [Chamadas Ativas](#chamadas-ativas)
- [Ponte de Mídia (WebSocket)](#ponte-de-mídia-websocket)
- [Rejeitar Chamada](#rejeitar-chamada)

---

## Iniciar Chamada

**Endpoint**: `POST /call/start`

```json
{ "number": "5511999999999", "video": false }
```

Resposta (200): `{ "message": "success", "data": { "callId": "...", "peer": "...", "state": "calling", "video": false, "incoming": false, "startedAt": "..." } }`.
Estados: `calling`, `ringing`, `connecting`, `active`, `ended`.

## Aceitar Chamada

Atende uma chamada recebida que está tocando (`POST /call/accept`,
body `{ "callId": "..." }`, obtido de `GET /call/active` ou do evento
`CallOffer`). Anexar a ponte de mídia a uma chamada tocando também a
atende automaticamente.

## Encerrar Chamada

`POST /call/end` com `{ "callId": "..." }` encerra qualquer chamada ativa
(aceita ou em andamento).

## Chamadas Ativas

`GET /call/active` lista as chamadas registradas da instância.

## Ponte de Mídia (WebSocket)

`GET /call/media/{callId}` (autenticação `apikey` por header ou ticket de
`POST /ws/ticket` via `?ticket=`) transmite a mídia da chamada em frames
binários; o primeiro byte é o tipo:

| Tipo | Direção | Carga |
|------|---------|-------|
| `0x01` | cliente → WaMux | áudio PCM s16le mono 16 kHz (o que o peer ouve) |
| `0x01` | WaMux → cliente | áudio do peer, mesmo formato |
| `0x02` | cliente → WaMux | unidade de acesso H.264 Annex-B (vídeo enviado) |
| `0x02` | WaMux → cliente | unidade de acesso H.264 Annex-B (vídeo do peer) |
| `0x03` | WaMux → cliente | PLI/FIR: pedido de keyframe (IDR) ao encoder de vídeo, sem payload |
| `0x04` | WaMux → cliente | orientação do display em quarter turns (1 byte, 0–3) |
| `0x05` | WaMux → cliente | vídeo de grupo por participante: `uint16 BE` tamanho do id + id do participante (UTF-8) + 1 byte de orientação (`0..3`, `0xFF` desconhecida) + unidade de acesso H.264 Annex-B |

Exemplo mínimo (Python): abra o WebSocket com o header `apikey`, envie
frames PCM de 60 ms (960 amostras) e reproduza os frames `0x01`
recebidos. Desconectar encerra apenas a ponte — a chamada continua
(exceto se anexada a uma chamada tocando, que ela atende).

---

## Rejeitar Chamada

Rejeita uma chamada recebida no WhatsApp.

**Endpoint**: `POST /call/reject`

**Headers**:
```
Content-Type: application/json
apikey: SUA-CHAVE-API
```

**Body**:
```json
{
  "callCreator": "5511999999999@s.whatsapp.net",
  "callId": "ABC123XYZ"
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `callCreator` | string (JID) | ✅ Sim | JID de quem está ligando |
| `callId` | string | ✅ Sim | ID da chamada |

**Nota**: Os dados da chamada (`callCreator` e `callId`) são recebidos via webhook quando uma chamada chega. Você deve capturar esses dados do evento `call` para usar este endpoint.

**Resposta de Sucesso (200)**:
```json
{
  "message": "success"
}
```

**Resposta de Erro (400)**:
```json
{
  "error": "invalid request body"
}
```

**Resposta de Erro (500)**:
```json
{
  "error": "instance not found"
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/call/reject \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "callCreator": "5511999999999@s.whatsapp.net",
    "callId": "ABC123XYZ"
  }'
```

---

## Fluxo Completo de Rejeição Automática

### 1. Receber Evento de Chamada via Webhook

Quando alguém liga para sua instância, você recebe um webhook:

```json
{
  "event": "CallOffer",
  "instanceId": "8f2c1b9e-1c4d-4f7a-9a51-2b6f0e7d3c11",
  "instanceName": "minha-instancia",
  "data": {
    "From": "5511999999999@s.whatsapp.net",
    "Timestamp": "2026-11-15T14:30:00Z",
    "CallCreator": "5511999999999@s.whatsapp.net",
    "CallCreatorAlt": "",
    "CallID": "ABC123XYZ",
    "GroupJID": "",
    "RemotePlatform": "android",
    "RemoteVersion": "2.26.1.1"
  }
}
```

### 2. Rejeitar Automaticamente

No seu servidor que recebe webhooks, quando chegar um evento de chamada:
1. Capture `data.CallID` e `data.CallCreator` do evento `CallOffer`
2. Faça uma requisição POST para `/call/reject`
3. Use os dados capturados como `callId` e `callCreator`

Dessa forma, chamadas são rejeitadas automaticamente assim que chegam.

### 3. Rejeição Seletiva

Para rejeitar apenas chamadas de números não autorizados:
1. Mantenha uma lista de números permitidos
2. Ao receber evento de chamada, verifique se o número está na lista
3. Se não estiver, rejeite a chamada usando o endpoint `/call/reject`
4. Se estiver autorizado, não faça nada (deixe tocar)

---

## Casos de Uso

### 1. Rejeitar Todas as Chamadas

Útil para contas de atendimento que só respondem via mensagens:
1. Configure seu webhook para receber eventos de chamada
2. Quando receber o evento `CallOffer`, rejeite imediatamente
3. Envie uma mensagem de texto explicando que não atende chamadas

### 2. Horário Comercial

Rejeitar chamadas fora do horário de trabalho:
1. Ao receber evento de chamada, verifique o horário atual
2. Se estiver fora do horário comercial (ex: Segunda a Sexta, 9h-18h), rejeite
3. Envie mensagem informando o horário de atendimento

### 3. Rejeitar Chamadas de Vídeo

Aceitar apenas chamadas de áudio:
1. O evento não tem um campo `isVideo`: o tipo vem no nó bruto da oferta,
   `data.Data`, que traz um filho `video` em chamadas de vídeo
2. Se houver o filho `video`, rejeite a chamada
3. Envie mensagem pedindo para ligar com chamada de voz

---

## Chamadas em grupo (WhatsApp Web)

A engine meowcaller suporta chamadas em grupo; o WaMux expõe o controle e a
ponte de mídia:

| Rota | Descrição |
|------|-----------|
| `POST /call/group/start` | `{ "groupId": "120363...@g.us", "video": false }` ou ad-hoc `{ "targets": ["5511...","5522..."], "video": false }` (2+ alvos) |
| `GET /call/group/state?callId=...` | Roster atual: `transactionId`, `participants[{jid,pn,state,handRaised}]` |
| `POST /call/group/add` | `{ "callId": "...", "target": "5511..." }` convida um participante |
| `POST /call/group/ring` | toca um participante já presente no roster |
| `POST /call/group/admit` / `/call/group/deny` | admite/nega alguém da sala de espera (call links) |
| `POST /call/group/hand` | `{ "callId": "...", "raised": true }` levanta/baixa a mão |

A ponte `/call/media/{callId}` recebe o **áudio já mixado pelo servidor** no
frame `0x01`; o vídeo de cada participante chega em frames `0x05` (formato na
tabela acima). O manager inicia chamadas de grupo, exibe o roster, levanta/baixa
a mão e renderiza uma **grade de vídeo por participante** (um decoder WebCodecs
por participante, até 9 tiles) a partir dos frames `0x05`.

## Gravação de chamadas

Com `CALL_RECORDING_ENABLED=true`, `POST /call/recording/start` e
`POST /call/recording/stop` (body `{ "callId": "..." }`) gravam o áudio mixado
das duas pontas (WAV mono 16 kHz PCM16, soma do PCM do peer com o áudio enviado
pela ponte) e os access units de vídeo do peer (Annex-B H.264 bruto) em
`CALL_RECORDING_DIR` (padrão `<dataDir>/call-recordings/<instanceId>/`). A
resposta traz os nomes-base dos arquivos (`audioFile`, `videoFile`), bytes,
duração e timestamps. A gravação é encerrada automaticamente quando a chamada
termina. A página **Chamadas** do manager expõe Gravar/Parar gravação para
chamadas ativas. Cada gravação finalizada é persistida na tabela
`call_recordings` (metadados: id, instância, chamada, início/fim, duração,
bytes, arquivos) e pode ser listada por `GET /call/recordings` (mais recentes
primeiro). O arquivo é baixado por `GET /call/recordings/{id}/download` (WAV
mixado por padrão; `?kind=video` para o H.264 bruto), sempre escopado à
instância autenticada. Consentimento e retenção são responsabilidade do
operador.

## Chamadas pelo Manager

A página **Chamadas** do manager lista as chamadas ativas da instância
selecionada (atualização a cada 2s) e permite iniciar chamadas, atender,
rejeitar e encerrar. Para chamadas em curso/conectando, **Entrar com áudio**
abre a ponte de mídia no navegador: o microfone é capturado e reamostrado
para PCM 16 kHz e o áudio da outra parte toca nos alto-falantes — funciona
em contexto seguro (HTTPS ou localhost). Em chamadas de vídeo, o vídeo da
outra parte é renderizado via WebCodecs e a câmera do navegador é enviada
como H.264 (640×360 ou 360×640, ~700 kbps), com pedidos de keyframe (PLI →
`0x03`) e orientação (`0x04`). Anexar a ponte a uma chamada tocando também
a atende.

## Limitações e Observações

### Limitações do WhatsApp

1. **Somente chamadas 1:1**: não há chamadas em grupo pela API (o evento
   de uma chamada de grupo recebida vem com `isGroup=true`, mas
   atender/mídia de grupo não é suportado).

2. **Timing**: atender/rejeitar deve ser rápido. Se demorar muito, a
   chamada cai antes (timeout do chamador ~90s).

3. **Mídia é responsabilidade sua**: a ponte WebSocket entrega PCM
   (áudio) e unidades H.264 (vídeo) crus — captura, reprodução,
   jitter buffer e cancelamento de eco ficam no seu cliente. Sem
   ponte anexada, a chamada conecta mas fica em silêncio.

4. **Instância ligando para instância**: funciona — duas instâncias
   WaMux em lados opostos da mesma chamada estabelecem mídia nos dois
   sentidos (verificado em teste par-a-par, incluindo áudio medido nas
   duas pontes). Como a engine é embutida no WaMux (fork local do
   meowcaller, ver `third_party/meowcaller/WAMUX_FORK.md`), chamadas
   entre instâncias usam o mesmo caminho de sinalização das chamadas
   para telefones.

### Boas Práticas

1. **Sempre responda ao webhook rapidamente**: Rejeite a chamada em menos de 2 segundos para evitar timeout.

2. **Envie mensagem explicativa**: Após rejeitar, informe o usuário o motivo via mensagem de texto.

3. **Log de chamadas rejeitadas**: Mantenha registro para análise, salvando data/hora, número, ID da chamada e motivo da rejeição.

4. **Tratamento de erros**: Sempre trate possíveis erros na rejeição para evitar que seu webhook trave ao falhar em rejeitar uma chamada.

---

## Códigos de Erro Comuns

| Código | Erro | Solução |
|--------|------|---------|
| 400 | `invalid request body` | Verifique formato do JSON |
| 500 | `instance not found` | Instância não conectada |
| 500 | `error reject call` | Chamada não existe ou já expirou |

---

## Estrutura do Evento de Chamada

Quando você recebe um webhook de chamada, a estrutura é:

```json
{
  "event": "CallOffer",
  "instanceId": "8f2c1b9e-1c4d-4f7a-9a51-2b6f0e7d3c11",
  "instanceName": "minha-instancia",
  "data": {
    "From": "5511999999999@s.whatsapp.net",
    "Timestamp": "2026-11-15T14:30:00Z",
    "CallCreator": "5511999999999@s.whatsapp.net",
    "CallCreatorAlt": "",
    "CallID": "ABC123XYZ",
    "GroupJID": "",
    "RemotePlatform": "android",
    "RemoteVersion": "2.26.1.1"
  }
}
```

O evento é `CallOffer` (categoria `CALL` no `subscribe`). Depois vêm
`CallAccept`, `CallTerminate`, `CallOfferNotice` e `CallRelayLatency`, com os
mesmos campos básicos.

**Campos**:
- `CallID`: ID único da chamada (use como `callId` em `/call/reject`)
- `CallCreator`: JID de quem está ligando (use como `callCreator`)
- `From`: JID de onde a chamada veio
- `Timestamp`: Quando a chamada foi iniciada
- `GroupJID`: Preenchido quando é uma chamada em grupo
- `RemotePlatform`, `RemoteVersion`: aparelho de quem liga

---

## Configuração de Webhooks

Para receber eventos de chamada, configure o webhook:

```env
WEBHOOK_URL=https://seu-servidor.com/webhook
```

Certifique-se de que seu servidor:
1. Aceita requisições POST
2. Responde rapidamente (< 5 segundos)
3. Retorna status 200 para confirmar recebimento

---

## Próximos Passos

- [Sistema de Eventos](../recursos-avancados/events-system.md) - Configurar webhooks
- [API de Mensagens](./api-messages.md) - Enviar mensagem após rejeitar
- [API de Usuários](./api-user.md) - Gerenciar contatos
- [Visão Geral da API](./api-overview.md)

---

**Documentação da API de Chamadas do WaMux**
