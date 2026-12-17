# API de Mensagens

Documentação completa dos endpoints para enviar e gerenciar mensagens WhatsApp.

## 📋 Índice

### Enviar Mensagens
- [Enviar Texto](#enviar-texto)
- [Enviar Link com Preview](#enviar-link-com-preview)
- [Enviar Mídia](#enviar-mídia)
- [Enviar Enquete (Poll)](#enviar-enquete)
- [Votar em Enquete](#votar-em-enquete)
- [Enviar Sticker](#enviar-sticker)
- [Enviar Localização](#enviar-localização)
- [Enviar Contato](#enviar-contato)
- [Enviar Botões](api-interactive.md#enviar-botões) ➡️ **Ver [API de Mensagens Interativas](api-interactive.md)**
- [Enviar Lista](api-interactive.md#enviar-lista) ➡️ **Ver [API de Mensagens Interativas](api-interactive.md)**
- [Enviar Carrossel](api-interactive.md#enviar-carrossel) ➡️ **Ver [API de Mensagens Interativas](api-interactive.md)**

### Gerenciar Mensagens
- [Reagir a Mensagem](#reagir-a-mensagem)
- [Marcar como Lida](#marcar-como-lida)
- [Editar Mensagem](#editar-mensagem)
- [Deletar Mensagem](#deletar-mensagem)
- [Presença no Chat](#presença-no-chat)
- [Download de Mídia](#download-de-mídia)
- [Status da Mensagem](#status-da-mensagem)

---

## Enviar Mensagens

### Enviar Texto

Envia uma mensagem de texto simples.

**Endpoint**: `POST /send/text`

**Headers**:
```
Content-Type: application/json
apikey: SUA-CHAVE-API
```

**Body**:
```json
{
  "number": "5511999999999",
  "text": "Olá! Como posso ajudar?",
  "id": "msg-custom-123",
  "delay": 1000,
  "mentionedJid": "5511888888888@s.whatsapp.net",
  "mentionAll": false,
  "formatJid": true,
  "quoted": {
    "messageId": "BAE5...",
    "participant": "5511999999999@s.whatsapp.net"
  }
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `number` | string | ✅ Sim | Número do destinatário (formato: DDI + DDD + número) |
| `text` | string | ✅ Sim | Texto da mensagem |
| `id` | string | ❌ Não | ID customizado (se vazio, será gerado automaticamente) |
| `delay` | int32 | ❌ Não | Delay em milissegundos antes de enviar |
| `mentionedJid` | string | ❌ Não | JID do usuário a mencionar |
| `mentionAll` | bool | ❌ Não | Mencionar todos os participantes (apenas grupos) |
| `formatJid` | bool | ❌ Não | Formatar número automaticamente (padrão: true) |
| `quoted` | object | ❌ Não | Mensagem a ser citada |

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "Info": {
      "ID": "3EB0C5A277F7F9B6C599",
      "ServerID": 12345,
      "Timestamp": "2025-11-11T10:30:00Z",
      "Type": "ExtendedTextMessage"
    }
  }
}
```

**Resposta de Erro (400)**:
```json
{
  "error": "phone number is required"
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/send/text \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "text": "Olá! Esta é uma mensagem de teste."
  }'
```

---

### Enviar Link com Preview

Envia uma mensagem com preview de link (título, descrição, imagem).

**Endpoint**: `POST /send/link`

**Body**:
```json
{
  "number": "5511999999999",
  "text": "Confira este artigo: https://example.com/artigo",
  "title": "Título do Link",
  "url": "https://example.com/artigo",
  "description": "Descrição do conteúdo",
  "imgUrl": "https://example.com/imagem.jpg"
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `number` | string | ✅ Sim | Número do destinatário |
| `text` | string | ✅ Sim | Texto com URL |
| `title` | string | ❌ Não | Título do preview (extraído automaticamente se vazio) |
| `url` | string | ❌ Não | URL do link |
| `description` | string | ❌ Não | Descrição (extraída automaticamente se vazia) |
| `imgUrl` | string | ❌ Não | URL da imagem de preview |

**Nota**: Se `title`, `description` ou `imgUrl` não forem fornecidos, o sistema tentará extrair automaticamente os metadados Open Graph da URL.

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "Info": {
      "ID": "3EB0C5A277F7F9B6C599",
      "Type": "ExtendedTextMessage"
    }
  }
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/send/link \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "text": "Veja esta notícia: https://g1.globo.com/tecnologia"
  }'
```

---

### Enviar Mídia

> **Arquivos grandes**: `/send/media` aceita até `MAX_UPLOAD_BYTES` (2 GiB por padrão), por upload ou por URL. Acima de 64 MiB o arquivo passa pelo disco, sem ocupar memória, e precisa ser `document` ou um vídeo (vídeos fora de MP4 ou com codecs incompatíveis são convertidos em disco para MP4 H.264/AAC; podem ser recusados por `convert: false`): imagem e áudio devem ser enviados como `document`. Documentos PDF desse tamanho vão sem miniatura. O servidor precisa de espaço livre de cerca de duas vezes o tamanho do arquivo durante o envio, e mais uma cópia fica guardada se `MEDIA_LOCAL_STORE` estiver ativo. Atrás de um proxy reverso, aumente também o limite dele, como `client_max_body_size` e os timeouts no nginx. Um arquivo acima do limite recebe `413`. O envio por base64 no JSON segue a mesma regra: o texto codificado ocupa memória uma vez (limitado pelo corpo máximo), mas a decodificação vai para disco e, acima de 64 MiB, o envio usa o caminho de streaming (documento ou MP4).

Envia imagem, vídeo, áudio ou documento. Suporta envio via **URL** ou **arquivo local** (multipart/form-data).

**Endpoint**: `POST /send/media`

#### Opção 1: Enviar por URL

**Body (JSON)**:
```json
{
  "number": "5511999999999",
  "url": "https://example.com/imagem.jpg",
  "type": "image",
  "caption": "Confira esta imagem!",
  "filename": "foto.jpg"
}
```

#### Opção 2: Enviar Arquivo (multipart/form-data)

**Body (form-data)**:
```
number: 5511999999999
type: image
caption: Confira esta imagem!
filename: foto.jpg
file: [arquivo binário]
delay: 0
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `number` | string | ✅ Sim | Número do destinatário |
| `type` | string | ✅ Sim | Tipo: `image`, `video`, `gif`, `audio`, `document`, `ptv` |
| `url` | string | ✅ Sim (URL) | URL da mídia (se não enviar arquivo) |
| `file` | binary | ✅ Sim (arquivo) | Arquivo binário (se não enviar URL) |
| `caption` | string | ❌ Não | Legenda da mídia |
| `filename` | string | ❌ Não | Nome do arquivo |
| `convert` | bool | ❌ Não | Padrão `true`. `false` desativa a conversão automática de vídeo/GIF (rejeita vídeos fora de MP4 H.264/AAC). Também aceito no multipart como `convert=false` |

**Tipos de Mídia Aceitos**:

| Tipo | Formatos Aceitos | Observações |
|------|------------------|-------------|
| `image` | JPG, PNG, WebP | WebP convertido para JPEG |
| `video` | MP4, WebM, MOV/MKV e outros vídeos | Vídeos fora de MP4 ou com codecs incompatíveis são convertidos para MP4 H.264/AAC com ffmpeg; MP4 H.264/AAC válido é enviado sem alteração. Com `convert: false`, apenas MP4 H.264/AAC é aceito |
| `gif` | GIF animado (ou MP4) | GIF vira MP4 silencioso em loop (`gifPlayback`); com `convert: false` é rejeitado |
| `audio` | Qualquer | Convertido para Opus (PTT) automaticamente |
| `document` | Qualquer | Qualquer tipo de arquivo |

**Vídeo**: a conversão automática respeita `MAX_UPLOAD_BYTES` também no arquivo convertido, usa o limite de concorrência `WAMUX_MEDIA_CONCURRENCY` e os timeouts do ffmpeg. Arquivos acima de 64 MiB continuam passando pelo disco (spool/streaming), sem carregar o vídeo inteiro em memória; a conversão também é feita por arquivo temporário nesse caminho. `convert: false` desliga a transcodificação e devolve erro claro para vídeos não compatíveis.

**Áudio**: O sistema converte automaticamente qualquer formato de áudio para **Opus** (formato PTT do WhatsApp). Pode usar conversor local (ffmpeg) ou API externa (configurável via `API_AUDIO_CONVERTER`).

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "Info": {
      "ID": "3EB0C5A277F7F9B6C599",
      "Type": "ImageMessage"
    }
  }
}
```

**Resposta de Erro (400)**:
```json
{
  "error": "Invalid file format: 'image/gif'. Only 'image/jpeg', 'image/png' and 'image/webp' are accepted"
}
```

**Exemplo cURL (URL)**:
```bash
curl -X POST http://localhost:8081/send/media \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "url": "https://exemplo.com/produto.jpg",
    "type": "image",
    "caption": "Novo produto disponível!"
  }'
```

**Exemplo cURL (Arquivo)**:
```bash
curl -X POST http://localhost:8081/send/media \
  -H "apikey: SUA-CHAVE-API" \
  -F "number=5511999999999" \
  -F "type=image" \
  -F "caption=Foto enviada" \
  -F "file=@/caminho/para/imagem.jpg"
```

---

#### Várias imagens de uma vez (galeria / álbum) — não suportado

`POST /send/media` envia **uma mídia por requisição** (`MediaStruct` tem `url`,
`type`, `caption` e `filename` no singular, e o multipart lê um único campo
`file`). Não existe um campo do tipo `images: [...]`/`urls: [...]`.

Para enviar 2+ imagens, faça **uma chamada por imagem** — cada uma vira uma
mensagem separada no WhatsApp (o destinatário as vê em sequência). A ordem de
entrega entre requisições não é garantida; para preservá-la, espere o status
`delivered` antes de enviar a próxima.

- **Álbum nativo** (a grade/bubble de várias fotos que o app moderno mostra):
  o protobuf do `whatsmeow` define `AlbumMessage`
  (`proto/waE2E`, campo 83 de `Message`, com `expectedImageCount`/
  `expectedVideoCount`), mas o `whatsmeow` **não expõe helper de alto nível**
  para montá-lo/enviá-lo, e este projeto não o implementa. Fazer isso exigiria
  montar o `AlbumMessage` + as mensagens filhas na ordem que o WhatsApp espera
  (não documentado) — tratado como spike de pesquisa, não como recurso pronto.
- **WABA / Cloud API oficial**: também **não** envia várias imagens numa única
  mensagem — a doc da Meta descreve "uma imagem e uma legenda opcional", e a
  orientação oficial é enviar uma requisição por imagem. Ou seja, a limitação de
  "uma mídia por mensagem" vale para o canal não-oficial e para o oficial.
- **Alternativa suportada** para algo parecido com "uma mensagem, várias
  imagens": `POST /send/carousel` (cards interativos, cada um com um header de
  imagem). Não é uma galeria — é um widget de catálogo/oferta.

---

### Enviar Enquete

Cria uma enquete (poll) com múltiplas opções.

**Endpoint**: `POST /send/poll`

**Body**:
```json
{
  "number": "5511999999999",
  "question": "Qual seu horário preferido?",
  "maxAnswer": 1,
  "options": [
    "Manhã (8h-12h)",
    "Tarde (13h-18h)",
    "Noite (19h-22h)"
  ],
  "hideVoters": false,
  "endTime": 1893456000000
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `number` | string | ✅ Sim | Número do destinatário |
| `question` | string | ✅ Sim | Pergunta da enquete |
| `options` | array | ✅ Sim | Opções (mínimo 2) |
| `maxAnswer` | int | ❌ Não | Número máximo de respostas permitidas |
| `hideVoters` | bool | ❌ Não | Oculta os nomes dos votantes (`hideParticipantName`); padrão `false` |
| `endTime` | int64 | ❌ Não | Data de encerramento da enquete em **Unix milissegundos** (`endTime`); deve ser positiva |

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "Info": {
      "ID": "3EB0C5A277F7F9B6C599",
      "Type": "PollCreationMessage"
    }
  }
}
```

**Resposta de Erro (400)**:
```json
{
  "error": "minimum 2 options are required"
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/send/poll \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "question": "Qual plano você prefere?",
    "maxAnswer": 1,
    "options": ["Básico", "Intermediário", "Premium"]
  }'
```

---

### Votar em Enquete

Registra um ou mais votos em uma enquete existente.

**Endpoint**: `POST /send/poll/vote`

**Body**:
```json
{
  "number": "5511999999999",
  "pollMessageId": "3EB0A1B2C3D4E5F6A7B8C9",
  "votes": ["Sim"]
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `number` | string | ✅ Sim | Número/JID do chat onde a enquete está (destinatário no 1:1 ou JID do grupo) |
| `pollMessageId` | string | ✅ Sim | ID da mensagem da enquete (`Info.ID` retornado em `/send/poll` ou recebido no webhook) |
| `votes` | array | ✅ Sim | Nomes exatos das opções votadas |
| `pollFromMe` | bool | ❌ Não | Se a enquete foi criada por esta instância; padrão `true`. Use `false` para votar em enquete de outro participante |
| `pollSender` | string | ❌ Não | JID de quem criou a enquete quando `pollFromMe=false` (obrigatório em grupos; em 1:1 assume o contato do chat) |
| `id` | string | ❌ Não | ID customizado da mensagem de voto |
| `delay` | int32 | ❌ Não | Delay em milissegundos antes de enviar |
| `formatJid` | bool | ❌ Não | Formatar número automaticamente (padrão: `true`) |

**Observação**: o voto é cifrado com o segredo da enquete; a instância precisa ter o segredo salvo (enquetes enviadas por ela ou recebidas pelo WaMux). Enquetes em canais (`@newsletter`) não aceitam voto.

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/send/poll/vote \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "pollMessageId": "3EB0A1B2C3D4E5F6A7B8C9",
    "votes": ["Sim"]
  }'
```

---

### Enviar Sticker

Envia um sticker (figurinha) via URL.

**Endpoint**: `POST /send/sticker`

**Body**:
```json
{
  "number": "5511999999999",
  "sticker": "https://example.com/sticker.webp"
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `number` | string | ✅ Sim | Número do destinatário |
| `sticker` | string | ✅ Sim | URL da imagem (convertida para WebP automaticamente) |
| `audio` | string | ❌ Não | URL de um áudio curto (Ogg/Opus) para um sticker com som |

**Nota**: O sistema converte automaticamente a imagem para o formato WebP (formato de sticker do WhatsApp).

**Sticker com som**: informar `audio` envia a figurinha com um clipe embutido (envelope `audioStickerMessage`), que toca ao tocar na figurinha. Só instâncias WhatsApp Web; a Cloud API não tem equivalente e rejeita o campo. Ao receber um sticker com som, o histórico guarda o clipe separado da imagem: a linha traz `audio_media_url`/`audio_mimetype`, o clipe é servido em `GET /chat/media/{messageId}?audio=1` e também pode ser baixado via `POST /message/downloadmedia` com `"audio": true`.

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "Info": {
      "ID": "3EB0C5A277F7F9B6C599",
      "Type": "StickerMessage"
    }
  }
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/send/sticker \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "sticker": "https://exemplo.com/figurinha.png"
  }'
```

---

### Enviar Localização

Envia uma localização geográfica.

**Endpoint**: `POST /send/location`

**Body**:
```json
{
  "number": "5511999999999",
  "name": "Escritório Central",
  "address": "Av. Paulista, 1000 - São Paulo, SP",
  "latitude": -23.5505199,
  "longitude": -46.6333094
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `number` | string | ✅ Sim | Número do destinatário |
| `latitude` | float64 | ✅ Sim | Latitude da localização |
| `longitude` | float64 | ✅ Sim | Longitude da localização |
| `name` | string | ✅ Sim | Nome do local |
| `address` | string | ✅ Sim | Endereço do local |

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "Info": {
      "ID": "3EB0C5A277F7F9B6C599",
      "Type": "LocationMessage"
    }
  }
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/send/location \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "name": "Teatro Municipal",
    "address": "Praça Ramos de Azevedo, São Paulo",
    "latitude": -23.5454614,
    "longitude": -46.6369813
  }'
```

---

### Enviar Contato

Envia um cartão de contato (VCard).

**Endpoint**: `POST /send/contact`

**Body**:
```json
{
  "number": "5511999999999",
  "vcard": {
    "fullName": "João Silva",
    "phone": "5511888888888",
    "organization": "Empresa LTDA"
  }
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `number` | string | ✅ Sim | Número do destinatário |
| `vcard.fullName` | string | ✅ Sim* | Nome completo do contato |
| `vcard.phone` | string | ✅ Sim* | Telefone do contato |
| `vcard.organization` | string | ❌ Não | Empresa/organização |
| `contacts` | array | ❌ Não | Vários cartões de uma vez (`[{fullName, phone, organization}]`); alternativo ao `vcard` |
| `displayName` | string | ❌ Não | Nome da mensagem com vários contatos, usado como texto no histórico/prévia do WaMux (padrão: nome do primeiro contato; o WhatsApp pode não exibi-lo como título) |

\* Obrigatório quando `contacts` não é informado. Envie **um** dos dois: `vcard` (um cartão, formato legado) ou `contacts` (vários cartões; com um único item o comportamento é o mesmo do `vcard`). Com dois ou mais itens, a mensagem vai como contatos múltiplos (`ContactsArrayMessage`), exibida como uma lista pelo WhatsApp.

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "Info": {
      "ID": "3EB0C5A277F7F9B6C599",
      "Type": "ContactMessage"
    }
  }
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/send/contact \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "vcard": {
      "fullName": "Maria Santos",
      "phone": "5511777777777",
      "organization": "Vendas LTDA"
    }
  }'
```

**Vários contatos de uma vez**:
```bash
curl -X POST http://localhost:8081/send/contact \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "displayName": "Meus contatos",
    "contacts": [
      {"fullName": "Maria Santos", "phone": "5511777777777"},
      {"fullName": "João Silva", "phone": "5511888888888", "organization": "Empresa LTDA"}
    ]
  }'
```

---

### Enviar Botões

> ⚠️ **ENDPOINT DEPRECIADO**
> 
> Este endpoint **não funciona mais**. O WhatsApp descontinuou o suporte a botões interativos para contas que não são Business API oficial.
> 
> **Alternativas**:
> - Use **Enquetes (Polls)** para coleta de respostas
> - Use **mensagens de texto** com instruções
> - Para soluções avançadas, migre para WhatsApp Business API oficial

~~Envia mensagem com botões interativos. Suporta diferentes tipos de botões.~~

**Endpoint**: ~~`POST /send/button`~~

**Body**:
```json
{
  "number": "5511999999999",
  "title": "Escolha uma opção",
  "description": "Selecione o que deseja fazer",
  "footer": "Powered by WaMux",
  "buttons": [
    {
      "type": "reply",
      "displayText": "Ver Produtos",
      "id": "btn_produtos"
    },
    {
      "type": "url",
      "displayText": "Site Oficial",
      "url": "https://exemplo.com"
    },
    {
      "type": "call",
      "displayText": "Ligar",
      "phoneNumber": "5511999999999"
    }
  ]
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `number` | string | ✅ Sim | Número do destinatário |
| `title` | string | ✅ Sim | Título da mensagem |
| `description` | string | ✅ Sim | Descrição/corpo da mensagem |
| `footer` | string | ✅ Sim | Rodapé da mensagem |
| `buttons` | array | ✅ Sim | Array de botões (máx 3 para tipo reply) |

**Tipos de Botões**:

| Tipo | Campos Necessários | Descrição | Limitações |
|------|-------------------|-----------|------------|
| `reply` | `displayText`, `id` | Botão de resposta rápida | Máx 3, não pode misturar com outros tipos |
| `copy` | `displayText`, `copyCode` | Copiar texto | - |
| `url` | `displayText`, `url` | Abrir URL | - |
| `call` | `displayText`, `phoneNumber` | Ligar para número | - |
| `pix` | `name`, `key`, `keyType`, `currency` | Pagamento PIX (Brasil) | Não pode combinar com outros |

**Botão PIX**:
```json
{
  "type": "pix",
  "name": "Loja Exemplo",
  "key": "exemplo@pix.com",
  "keyType": "email",
  "currency": "BRL"
}
```

Tipos de chave PIX: `phone`, `email`, `cpf`, `cnpj`, `random` (EVP).

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "Info": {
      "ID": "3EB0C5A277F7F9B6C599",
      "Type": "ButtonMessage"
    }
  }
}
```

**Resposta de Erro (400)**:
```json
{
  "error": "at most 3 'reply' buttons are allowed"
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/send/button \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "title": "Atendimento",
    "description": "Como podemos ajudar?",
    "footer": "Suporte 24h",
    "buttons": [
      {"type": "reply", "displayText": "Falar com Vendas", "id": "vendas"},
      {"type": "reply", "displayText": "Suporte Técnico", "id": "suporte"}
    ]
  }'
```

---

### Enviar Lista

> ⚠️ **ENDPOINT DEPRECIADO**
> 
> Este endpoint **não funciona mais**. O WhatsApp descontinuou o suporte a listas interativas para contas que não são Business API oficial.
> 
> **Alternativas**:
> - Use **Enquetes (Polls)** para seleção de opções
> - Use **mensagens de texto** com numeração
> - Para soluções avançadas, migre para WhatsApp Business API oficial

~~Envia mensagem com menu de lista interativo.~~

**Endpoint**: ~~`POST /send/list`~~

**Body**:
```json
{
  "number": "5511999999999",
  "title": "Nossos Serviços",
  "description": "Selecione um serviço",
  "buttonText": "Ver Opções",
  "footerText": "Atendimento 24h",
  "sections": [
    {
      "title": "Planos",
      "rows": [
        {
          "title": "Plano Básico",
          "description": "R$ 29,90/mês",
          "rowId": "plano_basico"
        },
        {
          "title": "Plano Premium",
          "description": "R$ 59,90/mês",
          "rowId": "plano_premium"
        }
      ]
    },
    {
      "title": "Suporte",
      "rows": [
        {
          "title": "Falar com Atendente",
          "description": "Chat ao vivo",
          "rowId": "atendente"
        }
      ]
    }
  ]
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `number` | string | ✅ Sim | Número do destinatário |
| `title` | string | ✅ Sim | Título da mensagem |
| `description` | string | ✅ Sim | Descrição/corpo |
| `buttonText` | string | ✅ Sim | Texto do botão que abre a lista |
| `footerText` | string | ✅ Sim | Rodapé da mensagem |
| `sections` | array | ✅ Sim | Seções da lista |

**Estrutura de Section**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `title` | string | ✅ Sim | Título da seção |
| `rows` | array | ✅ Sim | Linhas da seção |

**Estrutura de Row**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `title` | string | ✅ Sim | Título da opção |
| `description` | string | ❌ Não | Descrição da opção |
| `rowId` | string | ✅ Sim | ID único da opção |

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "Info": {
      "ID": "3EB0C5A277F7F9B6C599",
      "Type": "ListMessage"
    }
  }
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/send/list \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "title": "Menu Principal",
    "description": "Escolha uma categoria",
    "buttonText": "Ver Menu",
    "footerText": "Delivery 24h",
    "sections": [
      {
        "title": "Pratos",
        "rows": [
          {"title": "Pizza", "description": "A partir de R$ 35", "rowId": "pizza"},
          {"title": "Hambúrguer", "description": "A partir de R$ 25", "rowId": "burger"}
        ]
      }
    ]
  }'
```

---

## Gerenciar Mensagens

### Reagir a Mensagem

Adiciona ou remove uma reação (emoji) em uma mensagem.

**Endpoint**: `POST /message/react`

**Body**:
```json
{
  "number": "5511999999999",
  "reaction": "👍",
  "id": "3EB0C5A277F7F9B6C599",
  "fromMe": false,
  "participant": "5511888888888@s.whatsapp.net"
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `number` | string | ✅ Sim | Número do chat (individual ou grupo) |
| `reaction` | string | ✅ Sim | Emoji da reação (ou "remove" para remover) |
| `id` | string | ✅ Sim | ID da mensagem a reagir |
| `fromMe` | bool | ✅ Sim | Se a mensagem foi enviada por você (true/false) |
| `participant` | string | ❌ Não | JID do autor (obrigatório em grupos quando fromMe=false) |

**Nota**: Para remover uma reação, use `"reaction": "remove"`.

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "Info": {
      "ID": "3EB0C5A277F7F9B6C599",
      "Type": "ReactionMessage"
    }
  }
}
```

**Exemplo cURL**:
```bash
# Adicionar reação
curl -X POST http://localhost:8081/message/react \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "reaction": "❤️",
    "id": "3EB0C5A277F7F9B6C599",
    "fromMe": false
  }'

# Remover reação
curl -X POST http://localhost:8081/message/react \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "reaction": "remove",
    "id": "3EB0C5A277F7F9B6C599",
    "fromMe": false
  }'
```

---

### Marcar como Lida

Marca mensagem(ns) como lida(s).

**Endpoint**: `POST /message/markread`

**Body**:
```json
{
  "number": "5511999999999",
  "id": [
    "3EB0C5A277F7F9B6C599",
    "3EB0C5A277F7F9B6C600"
  ]
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `number` | string | ✅ Sim | Número do chat |
| `id` | array | ✅ Sim | Array de IDs de mensagens para marcar como lidas |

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
curl -X POST http://localhost:8081/message/markread \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "id": ["3EB0C5A277F7F9B6C599"]
  }'
```

---

### Editar Mensagem

Edita o conteúdo de uma mensagem enviada.

**Endpoint**: `POST /message/edit`

**Body**:
```json
{
  "chat": "5511999999999@s.whatsapp.net",
  "messageId": "3EB0C5A277F7F9B6C599",
  "message": "Texto editado da mensagem"
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `chat` | string | ✅ Sim | JID do chat |
| `messageId` | string | ✅ Sim | ID da mensagem a editar |
| `message` | string | ✅ Sim | Novo texto da mensagem |

**Nota**: Só é possível editar mensagens enviadas por você (fromMe=true), dentro da janela de edição do WhatsApp. Em mensagens de texto, `message` substitui o texto; em imagens, vídeos e documentos, `message` substitui a **legenda** (a mídia em si não muda). Áudios, stickers, enquetes e demais tipos não são editáveis e retornam `WHATSAPP_EDIT_RESTRICTED`.

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "messageId": "3EB0C5A277F7F9B6C599",
    "timestamp": "2025-11-11T10:30:00Z"
  }
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/message/edit \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "chat": "5511999999999@s.whatsapp.net",
    "messageId": "3EB0C5A277F7F9B6C599",
    "message": "Mensagem corrigida"
  }'
```

---

### Deletar Mensagem

Deleta uma mensagem para todos (revoke).

**Endpoint**: `POST /message/delete`

> No histórico, a mensagem apagada continua como um registro `message_type: "deleted"`, sem texto, mídia ou prévia. O mesmo vale quando o contato apaga a mensagem dele. O arquivo local é removido; uma cópia no S3/MinIO não é.

**Body**:
```json
{
  "chat": "5511999999999@s.whatsapp.net",
  "messageId": "3EB0C5A277F7F9B6C599"
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `chat` | string | ✅ Sim | JID do chat |
| `messageId` | string | ✅ Sim | ID da mensagem a deletar |

**Nota**: Só é possível deletar mensagens enviadas por você. O WhatsApp tem limite de tempo para deletar mensagens (geralmente até 1 hora).

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "messageId": "3EB0C5A277F7F9B6C599",
    "timestamp": "2025-11-11T10:30:00Z"
  }
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/message/delete \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "chat": "5511999999999@s.whatsapp.net",
    "messageId": "3EB0C5A277F7F9B6C599"
  }'
```

---

### Presença no Chat

Define o status de presença no chat (digitando, gravando áudio, online).

**Endpoint**: `POST /message/presence`

**Body**:
```json
{
  "number": "5511999999999",
  "state": "composing",
  "isAudio": false
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `number` | string | ✅ Sim | Número do chat |
| `state` | string | ✅ Sim | Estado: `composing`, `paused`, `recording`, `available`, `unavailable` |
| `isAudio` | bool | ❌ Não | Se true, mostra "gravando áudio" (apenas com state=composing) |

**Estados Disponíveis**:
- `composing` - Digitando...
- `paused` - Para de digitar
- `recording` - Gravando áudio (use isAudio=true)
- `available` - Online
- `unavailable` - Offline

> **Como o WaMux entrega**: ao enviar `composing`, a instância assina a presença do destinatário (assinaturas expiram a cada reconexão) e endereça o chatstate pelo LID do destinatário quando o mapeamento é conhecido — o WhatsApp só encaminha indicadores no modo de endereçamento da conversa (verificado em teste par-a-par: endereçamento por número de telefone era descartado silenciosamente). Para *receber* `ChatPresence` de outra parte, a instância precisa estar marcada como disponível (`alwaysOnline`); instâncias com `alwaysOnline=false` podem não receber indicadores de digitação de outros dispositivos. A assinatura ao remetente é automática: ao receber uma mensagem 1:1 de um par, a instância assina a presença dele nas duas formas de endereçamento; ao receber mensagem de grupo, assina o JID do grupo — é a assinatura do grupo que destrava o `ChatPresence` dos membros digitando (`Chat` = grupo, `Sender` = participante; verificado em teste par-a-par: sem ela nada era entregue). As assinaturas são refeitas após reconexões, na próxima mensagem.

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
# Mostrar "digitando..."
curl -X POST http://localhost:8081/message/presence \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "state": "composing",
    "isAudio": false
  }'

# Mostrar "gravando áudio..."
curl -X POST http://localhost:8081/message/presence \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "state": "composing",
    "isAudio": true
  }'

# Parar de digitar
curl -X POST http://localhost:8081/message/presence \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "number": "5511999999999",
    "state": "paused"
  }'
```

---

### Download de Mídia

Faz download de mídia de uma mensagem recebida (imagem, vídeo, áudio, documento
ou sticker) e retorna em base64.

**Endpoint**: `POST /message/downloadmedia`

**Body**:
```json
{
  "message": {
    "imageMessage": {
      "url": "...",
      "mimetype": "image/jpeg",
      "fileSha256": "...",
      "fileLength": "..."
    }
  }
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `message` | object | ✅ Sim | Objeto de mensagem completo (do webhook) |

**Tipos de Mídia Suportados**:
- `imageMessage` - Imagens
- `videoMessage` - Vídeos
- `audioMessage` - Áudios
- `documentMessage` - Documentos
- `stickerMessage` - Stickers (convertido para PNG)

**Nota**: O objeto `message` deve ser o mesmo recebido via webhook/event. Contém todas as informações necessárias para download (URL, chaves de criptografia, etc).

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "base64": "data:image/jpeg;base64,/9j/4AAQSkZJRg...",
    "timestamp": "2025-11-11T10:30:00Z"
  }
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/message/downloadimage \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "message": {
      "imageMessage": {
        "url": "https://mmg.whatsapp.net/...",
        "mimetype": "image/jpeg",
        "fileSha256": "...",
        "fileLength": 123456
      }
    }
  }'
```

---

### Status da Mensagem

Consulta o status de entrega/leitura de uma mensagem no banco de dados.

**Endpoint**: `POST /message/status`

**Body**:
```json
{
  "id": "3EB0C5A277F7F9B6C599"
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `id` | string | ✅ Sim | ID da mensagem |

**Nota**: Requer `DATABASE_SAVE_MESSAGES=true` para funcionar. O sistema precisa estar salvando mensagens no banco.

**Resposta de Sucesso (200)**:
```json
{
  "message": "success",
  "data": {
    "result": {
      "message_id": "3EB0C5A277F7F9B6C599",
      "instance_id": "8f2c1b9e-1c4d-4f7a-9a51-2b6f0e7d3c11",
      "chat_jid": "5511999999999@s.whatsapp.net",
      "sender_jid": "5511999999999@s.whatsapp.net",
      "is_from_me": true,
      "message_type": "text",
      "text_content": "Olá!",
      "status": "Read",
      "timestamp": "2026-11-15 14:30:00"
    },
    "timestamp": "0001-01-01 00:00:00 +0000 UTC"
  }
}
```

`result` é a linha guardada no histórico (resumida aqui).

**Status Possíveis** (o status só avança, nunca volta):
- `Sent` - Enviada (mensagem própria)
- `Received` - Recebida (mensagem de outra pessoa)
- `Delivered` - Entregue
- `Read` - Lida
- `Played` - Áudio/vídeo reproduzido
- `Failed` - Falhou (Cloud API)

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/message/status \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "id": "3EB0C5A277F7F9B6C599"
  }'
```

---

## Recursos Adicionais

### Citação de Mensagens (Quoted)

Para citar/responder uma mensagem, adicione o objeto `quoted` em qualquer endpoint de envio:

```json
{
  "number": "5511999999999",
  "text": "Respondendo sua mensagem",
  "quoted": {
    "messageId": "3EB0C5A277F7F9B6C599",
    "participant": "5511999999999@s.whatsapp.net"
  }
}
```

### Menções em Grupos

Para mencionar usuários em grupos, use `mentionedJid` ou `mentionAll`:

> O WhatsApp só marca alguém quando o texto contém `@número`. Se o texto ou a legenda não tiver, a API acrescenta ao final, e os aplicativos mostram o nome do contato. `mentionAll` não inclui quem envia. Em tipos sem texto, como áudio, figurinha, localização e enquete, ninguém é marcado.

> **Menções automáticas**: tokens `@<número>` (7–15 dígitos) já digitados
> no texto ou na legenda são resolvidos automaticamente para participantes
> do grupo — sem precisar repetir o número em `mentionedJid`. Vale para
> texto e legendas de imagem, vídeo e documento, em grupos. Números que
> não são participantes (ou que são o próprio remetente) são ignorados.

```json
{
  "number": "120363XXXXXXXXXX@g.us",
  "text": "Olá @usuario, tudo bem?",
  "mentionedJid": "5511888888888@s.whatsapp.net"
}
```

Ou mencionar todos:

```json
{
  "number": "120363XXXXXXXXXX@g.us",
  "text": "@todos Reunião às 15h!",
  "mentionAll": true
}
```

### Delay e Presença

Simule digitação antes de enviar:

```json
{
  "number": "5511999999999",
  "text": "Mensagem com delay",
  "delay": 3000
}
```

Isso mostrará "digitando..." por 3 segundos antes de enviar a mensagem.

### Verificação de Número

Por padrão, o sistema verifica se o número existe no WhatsApp antes de enviar (configurável via `CHECK_USER_EXISTS`). Se desabilitado, mensagens podem falhar silenciosamente.

### Formatação de Números

O parâmetro `formatJid` (padrão: true) normaliza automaticamente o número:
- Remove caracteres especiais
- Adiciona sufixo @s.whatsapp.net
- Valida formato

Para enviar para JIDs já formatados (grupos, etc), use `formatJid: false`.

---

## Códigos de Erro Comuns

| Código | Erro | Solução |
|--------|------|---------|
| 400 | `phone number is required` | Forneça o campo `number` |
| 400 | `message body is required` | Forneça o campo `text` ou conteúdo |
| 400 | `minimum 2 options are required` | Enquetes precisam de pelo menos 2 opções |
| 400 | `Invalid file format` | Formato de arquivo não suportado |
| 500 | `instance not found` | Instância não existe ou não está conectada |
| 500 | `client disconnected` | Instância desconectada, reconecte |
| 500 | `number X is not registered on WhatsApp` | Número não existe no WhatsApp |

---

## Outros Envios e Consultas

### Evento de calendário (WA Web)

**Endpoint**: `POST /send/event`

Envia um convite de evento, normalmente para um grupo. Só `number`, `name` e
`startTime` são obrigatórios. `startTime`/`endTime` aceitam ISO 8601 com fuso ou
segundos epoch. `joinLink` só aceita links `call.whatsapp.com`.

```json
{
  "number": "120363000000000000@g.us",
  "name": "Reunião de vendas",
  "description": "Reunião trimestral",
  "text": "Segue o convite",
  "startTime": "2026-06-25T20:00:00-03:00",
  "endTime": "2026-06-25T21:00:00-03:00",
  "location": { "name": "Sede", "latitude": -16.6869, "longitude": -49.2648 },
  "extraGuestsAllowed": true
}
```

### Status (WA Web)

**Endpoints**: `POST /send/status/text` e `POST /send/status/media`

Publica um status para os seus contatos.

```json
{ "text": "Bom dia a todos!" }
```

```json
{ "type": "image", "url": "https://example.com/status.jpg", "caption": "Promoção de hoje" }
```

`type` é `image` ou `video`.

### Receber a presença de um contato (WA Web)

**Endpoint**: `POST /message/subscribe`

O WhatsApp só envia online/offline e "digitando" de quem você assina. Depois disso
chegam eventos `Presence` e `ChatPresence` (categorias `PRESENCE` e `CHAT_PRESENCE`).

```json
{ "number": "5511999999999" }
```

### Resultado de uma enquete

**Endpoint**: `GET /polls/:pollMessageId/results`

Devolve os votos recebidos para uma enquete enviada por `/send/poll`, contados a
partir dos eventos de voto que a instância recebeu.

---


## Boas Práticas

### 1. Usar Delay em Múltiplas Mensagens
Ao enviar várias mensagens seguidas, use o parâmetro `delay` para parecer mais natural:
- Primeira mensagem: `"delay": 1000` (1 segundo)
- Segunda mensagem: `"delay": 2000` (2 segundos)
- Terceira mensagem: `"delay": 1500` (1.5 segundos)

Isso simula o tempo que uma pessoa levaria para digitar cada mensagem.

### 2. Verificar Status de Conexão
Antes de enviar mensagens em massa, verifique se a instância está conectada:
```bash
curl "http://localhost:8081/instance/status" \
  -H "apikey: TOKEN-DA-INSTANCIA"
```

### 3. Tratamento de Erros
Sempre trate erros HTTP 4xx (validação) e 5xx (servidor):
- **400**: Erro de validação (campos obrigatórios faltando, formato inválido)
- **500**: Erro no servidor (instância desconectada, número inválido, etc)

Sempre verifique o status code da resposta e o campo `error` no JSON retornado.

### Status de entrega

Uma mensagem enviada percorre `Sent → Delivered → Read → Played` (o último para
mídia de visualização única/áudio). Os recibos podem chegar fora de ordem; o
status armazenado só avança. `POST /message/markplayed` envia um recibo de
"played" para o destinatário, e um recibo `played` recebido é armazenado como
`Played`.

### 4. Usar Webhooks
Para receber mensagens, configure webhooks em vez de polling:
```env
WEBHOOK_URL=https://seu-servidor.com/webhook
```

### 5. Gerenciar Mídias
Para áudio, configure conversor externo para melhor performance:
```env
API_AUDIO_CONVERTER=https://seu-conversor.com/convert
API_AUDIO_CONVERTER_KEY=sua-chave
```

---

## Próximos Passos

- [API de Usuários](./api-user.md) - Gerenciar perfil e contatos
- [API de Grupos](./api-groups.md) - Criar e administrar grupos
- [Sistema de Eventos](../recursos-avancados/events-system.md) - Receber webhooks
- [Referência Completa da API](../guias-api/api-overview.md)

---

**Documentação gerada para WaMux v1.0**
