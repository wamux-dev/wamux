# Envio Assíncrono (Outbox)

Os endpoints síncronos (`/send/text`, `/send/media`, …) esperam o ACK do
WhatsApp antes de responder. Para filas de campanha e integrações que
preferem aceitar rápido e confirmar depois, o WaMux tem um **outbox
durável**: o envio é persistido como job, a API responde `202` na hora, e
um pool de workers entrega em segundo plano, com retry e backoff.

## Endpoints

| Método | Rota | Descrição |
|---|---|---|
| `POST` | `/send/async/text` | Enfileira um texto (mesmo corpo de `/send/text`) |
| `POST` | `/send/async/media` | Enfileira uma mídia por URL (mesmo corpo JSON de `/send/media`; multipart fica no síncrono) |
| `GET` | `/send/async/{jobId}` | Status do job: `queued`, `sending`, `sent` ou `failed` |

Resposta `202` ao enfileirar:

```json
{
  "message": "success",
  "data": { "jobId": "…", "status": "queued", "kind": "text", "attempts": 0 }
}
```

Ao concluir, `data.messageId` traz o ID da mensagem no WhatsApp; em falha
permanente, `data.status` é `failed` e `data.error` traz o último erro.

## Idempotência

Envie `Idempotency-Key: <chave>` ao enfileirar: repetir a chamada com a
mesma chave (mesma instância) devolve o job existente (`200`) em vez de
criar outro — a mesma semântica dos envios síncronos.

## Entrega e garantias

- Workers (padrão 2) fazem polling no Postgres; jobs presos em `sending`
  (worker morto no meio do envio) voltam para a fila após 5 min.
- Falhas transitórias repetem com backoff exponencial (2 s → 60 s) até
  5 tentativas; depois, `failed`.
- Jobs de uma instância só são entregues pelo servidor que detém o lease
  de ownership dela (deploy multi-servidor seguro).
- A entrega é **at-least-once**: um crash entre o aceite do WhatsApp e a
  marcação `sent` pode reenviar. Para reconciliar, consulte o status e o
  `messageId` antes de repetir manualmente.

## Configuração

| Variável | Padrão | Efeito |
|---|---|---|
| `WAMUX_OUTBOX_WORKERS` | `2` | Workers simultâneos de entrega |
| `WAMUX_OUTBOX_POLL_MS` | `1000` | Intervalo de polling da fila |

O pacing por instância e os limites do send guard valem igual no caminho
assíncrono (o worker passa pelo mesmo `SendMessage` síncrono).
