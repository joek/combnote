# CombNote

A self-hosted beekeeping toolkit. Keep records of your apiaries and hives on your own server, and use them at the hive even without mobile reception.

<p>
  <img src="docs/images/hives.png" width="240" alt="Overview of the hives at an apiary">
  <img src="docs/images/hive.png" width="240" alt="Page of a hive with its queen, layers and inspections">
  <img src="docs/images/treatment.png" width="240" alt="A varroa treatment with mite counts before and after">
</p>

> **Status: early development.** The features below work, but there is no release yet, and CombNote has not been in use for a full season.

## Features

- **Hives and apiaries:** locations, moves, splits and merges, with separate brood and honey sections and their frames
- **Inspections:** brood, colony strength, temperament, swarm cells, hive weight and photos
- **Varroa:** mite counts and treatments, with a comparison before, during and after each treatment
- **Treatment records:** batch, supplier and withdrawal period, based on Article 108 of Regulation (EU) 2019/6
- **Queens, feedings, harvests and tasks**
- **Offline use:** an installable web app for Android that synchronises when there is a connection
- **Tags:** open a hive by scanning its NFC tag or QR code
- **Shared access:** several beekeeping operations on one server, with the roles owner, editor and viewer
- **API:** everything the app can do is also available to scripts and devices, with an API token
- **AI tools:** import data, add records and ask questions with claude.ai, Hermes and other tools that support MCP
- **German and English**

Planned: PDF export of the treatment register, food store estimates, a Bluetooth tag scanner and AI features inside the app.

## Installation

You need:

- a server with Docker and Docker Compose
- a domain name and a reverse proxy with HTTPS; without HTTPS, neither the login nor offline use nor scanning works
- an OpenID Connect provider, which handles the logins. Any provider works; CombNote is tested with [Issuary](https://github.com/tinyrack-net/issuary). It must report email addresses as verified, otherwise invitations are not accepted.

The examples use `https://bees.example.com` for CombNote.

### 1. Register CombNote at the login provider

Create a confidential client with the authorization code flow, the scopes `openid profile email` and these addresses:

| Setting | Value |
|---|---|
| Redirect URI | `https://bees.example.com/auth/callback` |
| Post-logout redirect URI | `https://bees.example.com/` (with the slash at the end) |

### 2. Configure

```bash
git clone https://github.com/joek/combnote.git && cd combnote

cp .env.example .env    # then fill in the addresses and the client ID

mkdir -m 700 secrets
printf 'Client secret: ' && read -rs SECRET && printf '%s' "$SECRET" > secrets/oidc_client_secret && unset SECRET
chmod 644 secrets/oidc_client_secret
```

The client secret is the only secret CombNote needs. The server reads it from that file, so it appears neither in `.env` nor in the environment of the container. The file must be readable for the server, which does not run as root; the folder protects it from other users of the machine.

### 3. Start

```sh
docker compose up -d --build
docker compose ps       # shows "healthy" after a few seconds
```

This builds the image from the source, which takes a few minutes the first time.

### 4. Set up the reverse proxy

CombNote listens on `127.0.0.1:8080`. Forward your domain to it and allow requests of at least 20 MB, otherwise photos are refused.

Caddy:

```
bees.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

nginx:

```nginx
server {
    listen 443 ssl;
    server_name bees.example.com;
    # ssl_certificate ...

    client_max_body_size 25m;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
    }
}
```

### 5. Create the first operation

Operations are created by a super admin:

1. Log in to CombNote once and find your subject: `docker compose logs combnote | grep '"subject"'`
2. Enter it as `COMBNOTE_SUPER_ADMINS` in `.env` and run `docker compose up -d`.
3. Reload CombNote, open "Administration" and create an operation with your own email address as owner. Log in again to open it.

Invite others in the settings under "Members". On an Android phone, choose "Add to home screen" in Chrome to install the app.

## Operation

### Data and backup

The database and the photos are in the Docker volume `combnote-data`. `docker compose down` keeps it; `docker compose down -v` deletes it.

To back it up, stop the server briefly, because the database must not change while it is copied. The app keeps working offline meanwhile.

```sh
docker compose stop
docker run --rm -v combnote-data:/data:ro -v "$PWD":/backup alpine tar czf "/backup/combnote-$(date +%F).tar.gz" -C /data .
docker compose start
```

Keep the backup on another machine. To restore it, which replaces all present data:

```sh
docker compose stop
docker run --rm -v combnote-data:/data -v "$PWD":/backup:ro alpine sh -c 'find /data -mindepth 1 -delete && tar xzf /backup/combnote-2027-05-01.tar.gz -C /data'
docker compose start
```

### Updates

Make a backup first, because a new version may change the database so that an older one no longer works with it.

```sh
git pull
docker compose up -d --build
```

### Settings

All settings are in `.env`; the optional ones are explained in [.env.example](.env.example). After a change, run `docker compose up -d`. To replace the client secret, change the file and run `docker compose restart`.

`/healthz` tells whether the server is running, `/readyz` whether its database is available.

## API

Everything is available through a documented API. Open `/api/docs` on your server to try it, or read the [specification](api/openapi.yaml). Owners create tokens in the settings under "API tokens":

```sh
curl -H "Authorization: Bearer $TOKEN" https://bees.example.com/api/v1/tenants/$TENANT_ID/hives
```

The tenant ID is the first ID in the address of every page: `/t/<tenant ID>/hives`.

## AI tools

AI tools connect to `https://bees.example.com/mcp` with an API token. They can read, add and change records, but not delete them. Nothing is sent to an AI provider unless you connect a tool. See [Using CombNote with AI tools](docs/mcp.md) for the setup and for importing existing data.

## Development

The server is written in Go, the web app with React. Data is stored in SQLite, photos as files. [Architecture](docs/architecture.md) explains the decisions, the domain model and the synchronisation.

Requires Go 1.27, Node.js 24, Docker and Make.

```sh
make dev       # app and server on http://localhost:8080 with a local Issuary on port 8090
make web-dev   # in addition: web app with live reload on http://localhost:5173
make test
make generate  # after changing api/openapi.yaml or the SQL files
```

For live reload, log in on port 8080 first; port 5173 uses the same session. Log in with password `combnote` as:

- `admin@example.com`: super admin, may create operations
- `owner@example.com`: ordinary user

To release a version, push a tag such as `v0.1.0`. GitHub then builds the Docker image and publishes it as `ghcr.io/joek/combnote`.

To add an operation to the API, describe it in `api/openapi.yaml`, run `make generate` and write the handler in `internal/server`. To check the specification:

```sh
npx @redocly/cli lint api/openapi.yaml
```

## License

Licensed under the [Apache License 2.0](LICENSE). See [NOTICE](NOTICE) for the copyright holder. The licences of the third-party software are in the Docker image, in `/THIRD_PARTY_LICENSES`.
