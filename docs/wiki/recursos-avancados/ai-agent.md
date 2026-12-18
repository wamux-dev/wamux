# Agente de IA / Bots

Cada instância pode ter um agente que responde automaticamente às mensagens de
texto recebidas. A configuração fica em **Instâncias → Configurações → IA / Bots**
ou na API `/ai` (autenticada com o token da instância).

## Provedores

| Provedor | Para quê | Campos principais |
|---|---|---|
| `openai` | Qualquer API compatível com OpenAI `/chat/completions` (OpenAI, Groq, OpenRouter, Ollama, vLLM, LM Studio) | `baseUrl`, `apiKey` (opcional em servidor local), `model`, `systemPrompt`, `contextMessages`, `temperature`, `maxTokens` |
| `dify` | Chat app / agente do Dify (`response_mode: blocking`) | `baseUrl` (ex.: `https://api.dify.ai/v1`), `apiKey`, `timeoutMs` |
| `webhook` | n8n ou qualquer automação HTTP | `baseUrl`, `apiKey` opcional (Bearer), `timeoutMs` |

Campos comuns: `enabled`, `name`, `provider`, `ignoreGroups` (padrão `true`),
`timeoutMs` (padrão 30000 ms). A chave de API é gravada criptografada e nunca é
devolvida pela API; em updates, enviar `apiKey` vazio mantém a chave salva.

## Payload do provedor webhook / n8n

O WaMux envia um `POST` JSON:

```json
{
  "instanceId": "...",
  "instanceName": "vendas",
  "remoteJid": "5511999999999@s.whatsapp.net",
  "pushName": "Maria",
  "message": "oi",
  "sessionId": "...:5511999999999@s.whatsapp.net"
}
```

A resposta pode ser texto puro ou JSON com um dos campos `reply`, `text`,
`message`, `output`, `answer`, `response`, `result` ou `content` (objetos
aninhados e arrays no formato do n8n também são aceitos).

## Sessões e histórico

- **OpenAI compatível:** as últimas `contextMessages` mensagens (usuário +
  assistente) são guardadas por contato em `ai_sessions.history` e reenviadas a
  cada chamada; o `systemPrompt` entra sempre como mensagem `system`.
- **Dify:** o `conversation_id` devolvido pelo Dify é salvo por contato e
  reenviado nas próximas mensagens.
- **Webhook:** nenhum estado é mantido pelo WaMux; use o `sessionId` no seu
  workflow se precisar de contexto.
- Sessões podem ser listadas em `GET /ai/sessions` e limpas em
  `DELETE /ai/sessions/:id` (ou pelo botão **Limpar** no Manager).

## Limites conhecidos

- Responde apenas mensagens de texto; mídia não é enviada ao provedor.
- Mensagens enviadas pela própria instância (`fromMe`), broadcasts de Status e
  canais/newsletter são ignorados para evitar loops.
- Grupos são ignorados por padrão; desative `ignoreGroups` para responder neles.
- Requisições para rede privada (ex.: Ollama no mesmo Docker) exigem
  `INTEGRATIONS_ALLOW_PRIVATE=true`, como Typebot e Chatwoot.

## Avaliar a troca de modelo do agente

Antes de trocar o modelo de um agente (por exemplo, migrando por depreciação
do provedor), compare o modelo atual com o candidato usando o benchmark em
`benchmarks/ai_agent_eval_test.go`. Ele roda casos sintéticos e realistas de
atendimento no WhatsApp (horário, preços, troca, reclamação, contexto, idioma
e guardas contra inventar informações) contra os dois modelos com o mesmo
prompt, histórico e temperatura, pontua as respostas de forma determinística
e **falha se o candidato pontuar abaixo do modelo atual** no geral ou nos
casos críticos.

```bash
AI_EVAL_API_KEY=sk-... \
AI_EVAL_BASELINE_MODEL=<modelo-anterior> AI_EVAL_CANDIDATE_MODEL=gpt-6-luna \
  go test ./benchmarks/ -run '^TestAIAgentModelEval$' -v
```

Sem `AI_EVAL_API_KEY` (ou `OPENAI_API_KEY`) o teste live é pulado; em CI roda
apenas `TestAIAgentEvalScoring`, que fixa o avaliador offline. Detalhes e
variáveis (`AI_EVAL_REPEATS`, `AI_EVAL_VERBOSE=1` para ver as respostas) estão
em `benchmarks/README.md`.
