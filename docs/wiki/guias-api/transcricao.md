# Transcrição de Áudio

O WaMux transcreve áudios (notas de voz são Opus/Ogg) para texto usando um
endpoint compatível com a OpenAI — padrão `api.openai.com`, mas qualquer
provedor compatível serve via `OPENAI_BASE_URL`.

## Configuração

```env
OPENAI_API_KEY=sk-...
OPENAI_BASE_URL=https://api.openai.com/v1   # opcional
OPENAI_TRANSCRIBE_MODEL=gpt-transcribe     # opcional (padrão)
```

Sem `OPENAI_API_KEY`, o endpoint responde `503`. A chave é do deployment
(global), não por instância.

## Endpoint

`POST /send/transcribe` (autenticado como instância, header `apikey`),
com uma das duas fontes de áudio:

```json
{ "url": "https://exemplo.com/audio.ogg" }
```

```json
{ "base64": "<base64 do áudio>", "filename": "audio.ogg", "language": "pt" }
```

Resposta:

```json
{
  "message": "success",
  "data": { "text": "olá mundo" }
}
```

Detalhes:

- URLs são baixadas pelo cliente de mídia com proteção SSRF e limite de
  64 MiB; base64 tem o mesmo teto depois de decodificado.
- `language` é opcional (códigos ISO, ex.: `pt`, `en`); sem ela o provedor
  detecta o idioma.
- Falha do provedor vira `502` com o status e um trecho do corpo de erro;
  áudio vazio ou inválido é erro do provedor, não do WaMux.
- O endpoint não depende do canal da instância (Web ou Cloud): é uma
  utilidade sobre mídia já recebida/obtida pela sua aplicação.

## Quando usar

Transcrever notas de voz recebidas mantém o texto fora do WhatsApp: você
busca a mídia pelo webhook/histórico, chama `/send/transcribe` e indexa ou
responde sobre o texto. Para transcrição em massa, considere custo por
minuto do provedor — o WaMux só faz a ponte.
