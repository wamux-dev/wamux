# @wamux/sdk

TypeScript client for the [WaMux](https://github.com/wamux-dev/wamux) WhatsApp API.
Zero runtime dependencies — built on the global `fetch` (Node ≥ 20, Bun, Deno,
browsers). ESM only.

## Install

```bash
npm install @wamux/sdk
```

## Quickstart

WaMux uses one `apikey` header for everything: the **global admin key**
manages instances, a **per-instance token** sends messages and reads chats
(the route group decides which one a route accepts).

```ts
import { WaMux } from '@wamux/sdk';

// Admin client: create and manage instances.
const admin = new WaMux({ baseUrl: 'http://localhost:8081', apiKey: process.env.WAMUX_ADMIN_KEY! });
const instance = await admin.instances.create({ instanceName: 'support' });
const token = instance.token; // per-instance token, shown once at creation

// Instance client: connect (scan the QR or use a pairing code) and send.
const wa = admin.withInstanceToken(token);
await wa.instances.connect({ subscribe: ['messages'] });
const { qrcode, code } = await wa.instances.qrcode(); // render qrcode, or use code to pair by phone

await wa.send.text({ number: '5511999999999', text: 'Hello!' });
await wa.send.media({
  number: '5511999999999',
  type: 'image',
  caption: 'Photo',
  file: new Uint8Array(await fs.readFile('./photo.jpg')),
  filename: 'photo.jpg',
});
```

## Surface

- `server` — `ok()`, `health()`, `stats()` (admin)
- `instances` — `list()`, `get(id)`, `create(payload)`, `remove(id)`,
  `connect(config)` (instance token; only set fields are sent — an explicit
  empty `webhookUrl` clears the stored webhook), `qrcode()`, `pair({phone})`,
  `logout()`
- `send` — `text`, `link`, `media` (file → multipart, `url` → JSON),
  `contact` (single `vcard` or multi `contacts[]` + `displayName`), `poll`,
  `location`
- `chat` — `list({limit})`, `history(jid, {limit, before, beforeId, after, type})`
  (returns the page array with a `hasMore` flag), `contacts()`, `markRead(jid, ts)`
- `message` — `react`, `edit`, `remove` (delete-for-everyone), `downloadMedia(id)`
- `user` — `info`, `check`, `avatar`, `avatars` (batch, up to 100),
  `block`, `unblock`

Responses unwrap the `{message, data}` envelope when present; bare payloads
pass through. Non-2xx answers throw `WaMuxError` with `status`, the API's
stable machine-readable `code` (e.g. `AVATAR_RATE_LIMITED`) and the raw `body`.

Long-tail endpoints (groups, newsletters, labels, Cloud API, integrations)
have no dedicated methods yet — reach them with the typed escape hatch
`client.raw<T>(method, path, body?)`, using the generated `ApiTypes`
namespace (all 631 OpenAPI definitions as TypeScript interfaces/enums,
regenerated from `docs/swagger.json` by `npm run gen:types`; `npm run
check:types` fails when the committed file is stale):

```ts
import type { ApiTypes } from '@wamux/sdk';

const group = await wa.raw<unknown>(
  'POST',
  '/group/create',
  { groupName: 'Equipe', participants: ['5511999999999'] } satisfies ApiTypes.GroupServiceCreateGroupStruct
);
```

The full contract is also in the server's OpenAPI spec at
`/swagger/index.html`, and the manager UI (`wamux-manager/`) is a larger
in-repo TypeScript client for reference.

## Development

```bash
npm install
npm run build   # tsc → dist/
npm test        # build + node --test (mocked fetch, no server needed)
```

The SDK version tracks the server `VERSION` file. Publishing is manual:
`scripts/publish-sdk.sh` at the repo root stamps the version from `VERSION`,
builds, and runs `npm publish`.
