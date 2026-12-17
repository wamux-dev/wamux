# Integração Chatwoot

O WaMux pode espelhar as conversas 1:1 de uma instância WhatsApp (canal
Baileys ou Cloud) dentro de um helpdesk [Chatwoot](https://www.chatwoot.com): mensagens do
cliente viram mensagens da conversa no Chatwoot, e respostas de agentes
voltam para o WhatsApp. É o mesmo papel do Typebot, mas para atendimento
humano em vez de um fluxo de bot.

## Configurar

`POST /chatwoot` (com o token da instância):

```json
{
  "baseUrl": "https://app.chatwoot.com",
  "accountId": 1,
  "inboxId": 5,
  "token": "TOKEN-DE-USUARIO-CHATWOOT",
  "webhookSecret": "um-segredo-comprido"
}
```

- `token`: token de usuário do Chatwoot (Perfil → Access Token). Fica
  criptografado no banco e nunca é devolvido pela API (a resposta só diz
  `tokenConfigured: true`).
- `webhookSecret`: segredo do webhook criado no Chatwoot (mesma tela onde
  a URL é cadastrada).
- `enabled`: padrão `true`. Remova com `DELETE /chatwoot/:id`;
  `GET /chatwoot` lê a configuração (sem segredos); `PUT /chatwoot/:id`
  atualiza campos enviados (token/segredo vazios mantêm os atuais).
- Opções extras: `signMessages` + `signDelimiter` (assina respostas de agentes
  com `*Nome do atendente*` antes do texto), `conversationPending` (conversa
  nova já nasce pendente), `reopenConversation` (reabre conversa `resolved`
  antes da próxima mensagem) e `ignoreJids` (números/JIDs separados por
  vírgula/espaço que não são espelhados).
- `markAsReadOnPhoneReply`: padrão `true`. Quando você responde pelo
  WhatsApp no celular (ou outro dispositivo conectado) numa conversa 1:1
  já mapeada, o WaMux marca a conversa correspondente como lida/vista pelo
  agente no Chatwoot, limpando o contador de não lidas. Envie `false` no
  `POST /chatwoot` ou `PUT /chatwoot/:id` para desligar. Mensagens de
  celular continuam não sendo espelhadas no Chatwoot (só a leitura é
  atualizada).

- Destinos em rede privada (Chatwoot self-hosted no mesmo Docker)
  exigem `INTEGRATIONS_ALLOW_PRIVATE=true`, igual ao Typebot.

## Webhook do Chatwoot → WhatsApp

Cadastre no Chatwoot (Integrações → Webhooks, evento `message_created`):

```
POST https://seu-wamux/chatwoot/webhook/{instanceId}
```

O endpoint **não** usa apikey: ele exige a assinatura HMAC do Chatwoot
(`X-Chatwoot-Signature: sha256=...` sobre `{timestamp}.{body}` com o
`webhookSecret`). Sem segredo configurado, responde `503`; assinatura
inválida, `401`.

Só mensagens de agentes (`message_type: "outgoing"`, não-privadas) são
encaminhadas ao WhatsApp — notas privadas e o eco das mensagens que o
WaMux mesmo empurrou ao Chatwoot são ignorados, sem loop.

## Como as conversas são ligadas

Na primeira mensagem de um contato, o WaMux cria o contato no Chatwoot
(identificador = número do WhatsApp; para chats `@lid`, o usuário do
LID), cria a conversa na inbox configurada e guarda o mapeamento
(`GET /chatwoot/sessions`). Mensagens seguintes reusam a mesma conversa.
Mídia recebida vai como anexo; anexos de agente voltam como envio de
mídia.

## Manager

As configurações da instância (URL, conta, inbox, token, segredo do
webhook, opções extras de assinatura/pendência/reabertura/JIDs ignorados,
URL pública do webhook para copiar e sessões vinculadas) ficam
em **Instâncias → Chatwoot** na seção de configurações da instância.
Os segredos são write-only: os campos começam vazios e deixam em branco
para manter o valor salvo.

## Limites desta versão

- Apenas conversas **1:1**: grupos, canais e status são ignorados.
- Mensagens **enviadas pelo próprio número** (painel do WhatsApp) não
  são espelhadas (`fromMe` não é espelhado) — o agente atende só pelo
  Chatwoot. Elas são usadas apenas para marcar a conversa como lida quando
  `markAsReadOnPhoneReply` está habilitado.
- Sem sincronização de ticks/leituras de volta ao WhatsApp.
