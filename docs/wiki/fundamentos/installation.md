# Guia de Instalação

Métodos de instalação do WaMux para diferentes ambientes.

## Índice

- [Requisitos](#requisitos)
- [Instalação com Docker (Recomendado)](#instalação-com-docker-recomendado)
- [Instalação Local](#instalação-local)
- [Instalação com Docker Swarm](#instalação-com-docker-swarm)
- [Stack Completa](#stack-completa)
- [Verificação](#verificação)
- [Solução de Problemas](#solução-de-problemas)

---

## Requisitos

### Docker (Recomendado)

- Docker 20.10+
- Docker Compose 2.0+
- PostgreSQL 12+ (containerizado)
- Mínimo 1GB RAM
- Mínimo 2GB disco

### Instalação Local

- Go 1.27+
- PostgreSQL 12+
- Git
- Mínimo 1GB RAM
- Mínimo 2GB disco

### Opcionais

- RabbitMQ - Sistema de filas
- NATS - Mensageria distribuída
- MinIO - Storage S3-compatible

---

## Instalação com Docker (Recomendado)

Método mais simples e adequado para produção.

Não há nada para configurar: a chave da API é gerada no primeiro boot e os bancos são criados automaticamente. Requer Docker Compose 2.24 ou mais novo.

### 1. Baixar o Compose

```bash
mkdir wamux && cd wamux
curl -fsSL -O https://raw.githubusercontent.com/FelipeEstevanatto/wamux/main/docker/examples/docker-compose.yml
```

### 2. Iniciar Serviços

```bash
docker compose up -d
```

### 3. Ler a API Key

```bash
docker compose exec wamux cat /app/data/global-api-key
```

Use essa chave para entrar em <http://localhost:8081/manager>. Ela fica no volume `wamux_data`, então inclua esse volume nos backups. Para escolher a sua, defina `GLOBAL_API_KEY` em um arquivo `.env` ao lado do compose, antes do primeiro boot. Todas as opções estão em [.env.example](../../../docker/examples/.env.example).

### 4. Verificar Logs

```bash
# WaMux
docker compose logs -f wamux

# PostgreSQL
docker compose logs -f wamux-database
```

### 5. Acessar Aplicação

- **API**: http://localhost:8081
- **Swagger**: http://localhost:8081/swagger/index.html
- **Health Check**: http://localhost:8081/server/ok

---

## Instalação Local

Para ambientes de desenvolvimento.

### 1. Instalar PostgreSQL

**Ubuntu/Debian:**
```bash
sudo apt-get update
sudo apt-get install postgresql postgresql-contrib
```

**macOS:**
```bash
brew install postgresql@15
brew services start postgresql@15
```

**Windows:**  
Download: https://www.postgresql.org/download/windows/

### 2. Configurar Banco de Dados

```bash
sudo -u postgres psql
```

```sql
CREATE DATABASE wamux_auth;
CREATE DATABASE wamux_users;
\q
```

### 3. Instalar Go

Download: https://go.dev/dl/

Verificar:
```bash
go version
```

### 4. Clonar Repositório

```bash
git clone https://github.com/wamux-dev/wamux.git
cd wamux
```

### 5. Instalar Dependências

```bash
go mod download
```

Ou:
```bash
make deps
```

### 6. Configurar Ambiente

```bash
cp .env.example .env
nano .env
```

Configuração mínima:

```env
SERVER_PORT=8081
GLOBAL_API_KEY=sua-chave-gerada

POSTGRES_AUTH_DB=postgresql://postgres:postgres@localhost:5432/wamux_auth?sslmode=disable
POSTGRES_USERS_DB=postgresql://postgres:postgres@localhost:5432/wamux_users?sslmode=disable
DATABASE_SAVE_MESSAGES=false

DEBUG_ENABLED=DEBUG
LOG_TYPE=console
CONNECT_ON_STARTUP=true
WEBHOOK_FILES=true
OS_NAME=Linux
```

### 7. Executar

**Modo desenvolvimento:**
```bash
make dev
```

Ou:
```bash
go run cmd/wamux/main.go -dev
```

**Build produção:**
```bash
make build-local
./build/wamux
```

---

## Instalação com Docker Swarm

Para ambientes com alta disponibilidade.

### 1. Inicializar Swarm

```bash
docker swarm init
```

### 2. Criar Recursos

```bash
docker volume create wamux_data
docker volume create wamux_logs
docker network create --driver overlay network_public
```

### 3. Configurar Stack

Copie `docker/examples/docker-compose.swarm.yml` e defina o domínio e o Postgres:

```bash
export WAMUX_DOMAIN=wamux.example.com
export POSTGRES_URL=postgresql://usuario:senha@host:5432
```

A API Key é gerada no primeiro boot, no volume `wamux_data`.

### 4. Deploy

```bash
docker stack deploy -c docker-compose.swarm.yml wamux
```

### 5. Verificar

```bash
docker service ls
docker service logs wamux_wamux -f
```

---

## Stack Completa

Incluindo RabbitMQ, MinIO e NATS.

```bash
curl -fsSL -O https://raw.githubusercontent.com/FelipeEstevanatto/wamux/main/docker/examples/docker-compose.full.yml

docker compose -f docker-compose.full.yml up -d
```

**Serviços incluídos:**

| Serviço | Porta | Função |
|---------|-------|--------|
| WaMux | 8081 | API principal |
| PostgreSQL | 5432 | Banco de dados |
| RabbitMQ | 5672, 15672 | Filas de mensagens |
| MinIO | 9000, 9001 | Storage de objetos |
| NATS | 4222 | Mensageria (opcional) |

**Acessos:**

- WaMux: http://localhost:8081
- Swagger: http://localhost:8081/swagger/index.html
- RabbitMQ: http://localhost:15672 (admin/admin)
- MinIO: http://localhost:9001 (minioadmin/minioadmin)

**Configuração MinIO (primeira vez):**

1. Acesse http://localhost:9001
2. Login: minioadmin / minioadmin
3. Create bucket: `wamux-media`
4. Configurar política de acesso

---

## Verificação

### Health Check

```bash
curl http://localhost:8081/server/ok
```

Resposta esperada:
```json
{
  "status": "ok"
}
```

### Swagger UI

Acesse: http://localhost:8081/swagger/index.html

### Criar Instância de Teste

```bash
curl -X POST http://localhost:8081/instance/create \
  -H "Content-Type: application/json" \
  -H "apikey: sua-chave-api-global" \
  -d '{
    "name": "teste",
    "token": "token-unico-para-esta-instancia"
  }'
```

> **Nota:** Use a `GLOBAL_API_KEY` no header e forneça `name` + `token` no body.

### Verificar Logs

**Docker:**
```bash
docker compose logs -f wamux
```

**Local:**
```bash
tail -f logs/wamux.log
```

---

## Solução de Problemas

### Connection Refused (PostgreSQL)

**Diagnóstico:**
```bash
docker compose ps postgres
# Ou local:
sudo systemctl status postgresql
```

**Verificar databases:**
```bash
docker compose exec postgres psql -U postgres -c "\l"
```

### Porta em Uso

Alterar porta no `docker-compose.yml`:
```yaml
ports:
  - "4001:8080"
```

Acesso via: http://localhost:4001

### Container Reiniciando

**Ver logs:**
```bash
docker compose logs wamux
```

**Causas comuns:**
- `GLOBAL_API_KEY` não definida
- PostgreSQL não acessível
- Credenciais incorretas

### Permissões de Volume

```bash
mkdir -p logs dbdata
chmod 777 logs dbdata
```

Ou usar bind mounts:
```yaml
volumes:
  - ./logs:/app/logs
  - ./dbdata:/app/dbdata
```

### MinIO Bucket Não Existe

1. Acessar console: http://localhost:9001
2. Login: minioadmin / minioadmin
3. Criar bucket: `wamux-media`

Ou via CLI:
```bash
docker compose exec minio mc mb /data/wamux-media
```

---

## Comandos Úteis

### Docker Compose

```bash
# Iniciar
docker compose up -d

# Parar
docker-compose stop

# Reiniciar
docker-compose restart

# Status
docker compose ps

# Logs
docker compose logs -f

# Remover
docker compose down

# Atualizar
docker-compose pull
docker compose up -d
```

### Docker Swarm

```bash
# Listar serviços
docker service ls

# Logs
docker service logs wamux_wamux -f

# Escalar
docker service scale wamux_wamux=3

# Atualizar
docker service update --image ghcr.io/wamux-dev/wamux:1.4.1 wamux_wamux

# Remover
docker stack rm wamux
```

### Atualização de banco com `wasa_root_secret_id` já existente (issue #82)

Versões mais antigas do WaMux (com hypermeow `441faed86d3a` sem a guarda local)
podem falhar ao subir instâncias cujo banco auth já tem a coluna
`whatsmeow_chat_settings.wasa_root_secret_id` (herdada de outra linhagem, como
um schema do tulir) com:

```
Failed to create container: failed to upgrade database: failed to run upgrade v18->v19: pq: column "wasa_root_secret_id" of relation "whatsmeow_chat_settings" already exists (42701)
```

O hypermeow v19 adicionava a coluna sem guarda, e as migrações v20
(`whatsmeow_device.is_hosted`) e v21 (`whatsmeow_event_buffer.group_status`)
seguiam o mesmo padrão. **A partir da versão atual do WaMux, não é preciso
intervenção manual:** o updater local verifica a existência de cada coluna
antes de aplicar v19–v21 em Postgres e SQLite e segue normalmente até a v22.
Bancos criados por versões antigas sobem sem o erro 42701.

Se você estiver preso em uma build anterior e não puder atualizar agora, faça
backup do banco auth e, em Postgres (banco `wamux_auth`), aplique apenas as
migrações v20–v22 e marque a versão como 22 (a v19 já está satisfeita pela
coluna existente):

```sql
-- v20
ALTER TABLE whatsmeow_device ADD COLUMN IF NOT EXISTS is_hosted BOOLEAN NOT NULL DEFAULT false;
-- v21
ALTER TABLE whatsmeow_event_buffer ADD COLUMN IF NOT EXISTS group_status BOOLEAN;
-- v22
CREATE TABLE IF NOT EXISTS whatsmeow_kyber_pre_keys (
	jid         TEXT    NOT NULL,
	key_id      INTEGER NOT NULL CHECK (key_id >= 0 AND key_id < 16777215),
	seed        bytea   NOT NULL CHECK (length(seed) = 64),
	signature   bytea   NOT NULL CHECK (length(signature) = 64),
	last_resort BOOLEAN NOT NULL,
	uploaded    BOOLEAN NOT NULL,
	created_at  BIGINT  NOT NULL,
	PRIMARY KEY (jid, key_id),
	FOREIGN KEY (jid) REFERENCES whatsmeow_device(jid) ON DELETE CASCADE ON UPDATE CASCADE
);
CREATE TABLE IF NOT EXISTS whatsmeow_kyber_state (
	jid         TEXT    PRIMARY KEY,
	next_key_id INTEGER NOT NULL CHECK (next_key_id >= 0 AND next_key_id < 16777215),
	migrated    BOOLEAN NOT NULL,
	FOREIGN KEY (jid) REFERENCES whatsmeow_device(jid) ON DELETE CASCADE ON UPDATE CASCADE
);
UPDATE whatsmeow_version SET version = 22;
```

Verifique antes que `SELECT version FROM whatsmeow_version` retorna 18 e a
coluna `wasa_root_secret_id` existe em `whatsmeow_chat_settings`; se a versão
for outra, não aplique. Em SQLite (fallback de desenvolvimento), aplique apenas
os objetos faltantes (confira com `PRAGMA table_info`) e ajuste
`whatsmeow_version` da mesma forma. Acompanhamento: polymorfa/hypermeow#82.

---

## Próximos Passos

- **[Configuração](./configuration.md)** - Variáveis de ambiente
- **[Início Rápido](./quickstart.md)** - Primeira instância
- **[API Overview](../guias-api/api-overview.md)** - Estrutura da API
- **[Docker Deployment](../deploy-producao/docker-deployment.md)** - Deploy avançado

---

## Arquivos de Exemplo

Disponíveis em `docker/examples/`:

- [docker-compose.yml](../../../docker/examples/docker-compose.yml)
- [docker-compose.swarm.yml](../../../docker/examples/docker-compose.swarm.yml)
- [docker-compose.full.yml](../../../docker/examples/docker-compose.full.yml)
- [.env.example](../../../docker/examples/.env.example)

---

**Documentação WaMux v1.0**
