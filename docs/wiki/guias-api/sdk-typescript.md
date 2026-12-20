# SDK TypeScript

Cliente oficial em TypeScript para a API do WaMux, com tipos e sem
dependências em runtime (usa o `fetch` global; Node ≥ 20, Bun, Deno ou
navegador). O código-fonte fica em `sdk/typescript/` no repositório e o
pacote é publicado como `@wamux/sdk` (versão alinhada ao `VERSION` do
servidor).

```bash
npm install @wamux/sdk
```

## Autenticação: chave global vs token de instância

Tudo usa o header `apikey`, mas o **grupo da rota** decide o que é
aceito:

- **Chave global** (`GLOBAL_API_KEY` do servidor): rotas administrativas
  (`/instance/all`, `/instance/create`, `/server/stats`, ...).
- **Token da instância**: rotas de envio/leitura (`/send/*`, `/chat/*`,
  `/message/*`, `/user/*`, `/instance/connect`, ...). Cada instância tem
  o seu, retornado na criação, e uma chave global **não** autentica
  nessas rotas.

```ts
import { WaMux } from '@wamux/sdk';

const admin = new WaMux({ baseUrl: 'http://localhost:8081', apiKey: 'SUA-CHAVE-GLOBAL' });
const wa = admin.withInstanceToken('TOKEN-DA-INSTANCIA'); // cliente escopado

await wa.send.text({ number: '5511999999999', text: 'Olá!' });
```

## Exemplo completo: criar, conectar e enviar

```ts
const admin = new WaMux({ baseUrl, apiKey });
const created = await admin.instances.create({ instanceName: 'suporte' });
const wa = admin.withInstanceToken(created.token);

await wa.instances.connect({ subscribe: ['messages'] });
const { qrcode, code } = await wa.instances.qrcode(); // exiba o QR ou pareie com `code`

await wa.send.text({ number: '5511999999999', text: 'Oi!' });
await wa.send.media({
  number: '5511999999999',
  type: 'image',
  caption: 'Foto',
  file: new Uint8Array(await fs.readFile('./foto.jpg')),
  filename: 'foto.jpg',
});
const page = await wa.chat.history('5511999999999@s.whatsapp.net', { limit: 50 });
console.log(page.hasMore, page.length);
const avatars = await wa.user.avatars(['5511999999999@s.whatsapp.net'], true);
```

## Superfície do SDK

| Namespace | Métodos |
|---|---|
| `server` | `ok()`, `health()`, `stats()` (admin) |
| `instances` | `list()`, `get(id)`, `create(payload)`, `remove(id)`, `connect(config)`, `qrcode()`, `pair({ phone })`, `logout()` |
| `send` | `text()`, `link()`, `media()` (arquivo → multipart; `url` → JSON), `contact()` (card único ou `contacts[]`), `poll()`, `location()` |
| `chat` | `list({ limit })`, `history(jid, opts)` (página com `hasMore`), `contacts()`, `markRead(jid, ts)` |
| `message` | `react()`, `edit()`, `remove()` (apagar para todos), `downloadMedia(id)` |
| `user` | `info()`, `check()`, `avatar()`, `avatars()` (lote, até 100), `block()`, `unblock()` |

As respostas são desembrulhadas do envelope `{ message, data }` quando o
endpoint o usa; payloads "crus" passam intactos. Endpoints de cauda longa
(grupos, newsletters, labels, comunidades, canal Cloud API, integrações)
ainda não têm métodos dedicados: use o contrato OpenAPI em
`/swagger/index.html` ou os guias por área — o manager
(`wamux-manager/src/services/api/`) é um cliente TypeScript maior, útil
como referência de shapes.

Notas de uso:

- `instances.connect(config)`: só envie campos definidos. Um
  `webhookUrl: ""` explícito **limpa** o webhook salvo.
- `send.media` com `file` (`Blob`/`Uint8Array`) usa multipart (caminho
  para arquivos grandes); com `url` (remota ou base64) usa JSON.
- Erros não-2xx lançam `WaMuxError` com `status`, o `code` estável da
  API quando presente (ex.: `AVATAR_RATE_LIMITED`) e o `body` bruto.

## Tipos gerados e `raw()`

Endpoints fora do núcleo não têm métodos dedicados, mas têm tipos: o
SDK gera `ApiTypes` (683 definições do OpenAPI como interfaces/enums
TypeScript, via `bun run gen:types` a partir de `docs/swagger.json`) e
expõe `client.raw<T>(método, caminho, corpo?)` com o mesmo unwrap de
envelope e `WaMuxError` dos métodos dedicados:

```ts
import type { ApiTypes } from '@wamux/sdk';

const group = await wa.raw<unknown>(
  'POST', '/group/create',
  { groupName: 'Equipe', participants: ['5511999999999'] } satisfies ApiTypes.GroupServiceCreateGroupStruct,
);
```

## Desenvolvimento do SDK

```bash
cd sdk/typescript
bun install --frozen-lockfile
bun run build   # bun x tsc (TypeScript 7) → dist/
bun test        # build + runner do Bun, com fetch mockado (sem servidor)
bun run check:types
```

O toolchain é Bun 1.5 (sem Node); o pacote publicado continua funcionando em
Node ≥ 20, Bun, Deno e browsers. A publicação é manual
(`scripts/publish-sdk.sh` na raiz do repo): carimba a versão a partir do
arquivo `VERSION`, compila e publica com `bun publish`.
