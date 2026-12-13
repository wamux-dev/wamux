# MCP (Model Context Protocol)

O binário `wamux-mcp` é um servidor MCP: expõe um subconjunto da API HTTP
do WaMux como *tools* para clientes MCP (Claude Desktop, Cursor e outros
agentes). Ele fala somente com a API HTTP — nunca com o banco — então roda
na sua máquina, com as suas credenciais, apontando para o seu WaMux.

Dois transportes, mesmo protocolo:

- **stdio** (padrão): o cliente lança o binário como subprocesso.
- **HTTP stateless**: `wamux-mcp -http :8080` (ou `WAMUX_MCP_HTTP=:8080`)
  serve `POST /mcp` — um JSON-RPC por requisição, sem sessões nem SSE,
  para agentes remotos. Com `WAMUX_MCP_HTTP_TOKEN` definido, exige
  `Authorization: Bearer <token>`; sem ele, qualquer um que alcance a
  porta usa as credenciais configuradas — ligue só em loopback/rede
  privada. `GET /healthz` responde `ok`.

## Configuração

Variáveis de ambiente do processo MCP:

| Variável | Padrão | Efeito |
|---|---|---|
| `WAMUX_API_URL` | `http://localhost:8080` | Base da API WaMux |
| `WAMUX_GLOBAL_API_KEY` | _(vazio)_ | Credencial admin (tools de listagem/detalhe de instâncias) |
| `WAMUX_INSTANCE_TOKEN` | _(vazio)_ | Token de instância padrão para as tools de envio/leitura (sobrescrevível por chamada via `instanceToken`) |

Exemplo de configuração (Claude Desktop):

```json
{
  "mcpServers": {
    "wamux": {
      "command": "/caminho/wamux-mcp",
      "env": {
        "WAMUX_API_URL": "http://localhost:8080",
        "WAMUX_GLOBAL_API_KEY": "sua-chave-global",
        "WAMUX_INSTANCE_TOKEN": "token-da-instancia"
      }
    }
  }
}
```

O binário vem da imagem Docker (`/app/wamux-mcp`), de `make build-cli`
(`build/wamux-mcp`) ou de `go build ./cmd/wamux-mcp`.

## Tools

| Tool | O que faz | Credencial |
|---|---|---|
| `list_instances` | Lista as instâncias | admin |
| `get_instance` | Detalhes de uma instância (`instanceId`) | admin |
| `send_text` | Envia texto (`number`, `text`) | instância |
| `send_media` | Envia mídia por URL (`number`, `url`, `type`, `caption?`) | instância |
| `check_numbers` | Quais números têm WhatsApp (`numbers[]`) | instância |
| `list_contacts` | Contatos da instância | instância |
| `chat_history` | Histórico persistido de um chat (`chat`, `limit?`) | instância |
| `list_templates` | Templates aprovados da WABA (instâncias Cloud) | instância |
| `send_template` | Envia template (`number`, `name`, `language`, `components?` repassado verbatim) | instância |
| `send_poll` | Envia enquete (`number`, `question`, `options[]`, `maxAnswer?`) | instância |
| `list_groups` | Grupos da instância (WhatsApp Web) | instância |
| `get_group_info` | Info e participantes de um grupo (`groupJid`) | instância |
| `list_chats` | Conversas com mensagens persistidas (`limit?`) | instância |

Erros da API voltam como resultado com `isError: true` e o corpo do erro —
o modelo lê a mensagem, não um código opaco.

## Notas de segurança

- Os tokens vivem no ambiente do processo MCP (sua máquina), nunca no servidor.
- Dê ao agente somente o token da instância com que ele deve operar; as
  tools administrativas exigem a chave global separadamente.
- Nada é enviado sem a chamada explícita da tool: o servidor MCP é
  reativo (stdio ou HTTP), não faz polling.
- No transporte HTTP, proteja a porta: sem `WAMUX_MCP_HTTP_TOKEN` o acesso
  é livre para quem alcança o servidor.
