# Beekeeper

A self-hosted beekeeping toolkit. Keep records of your apiaries and hives on your own server, and use them at the hive even without mobile reception.

> **Status: early development.** The server handles login, tenants, members, API tokens, apiaries, hives, inspections, varroa counts, treatments, tags, queens, feedings, harvests, tasks, photos and synchronisation. The web app covers login, tenants, apiaries, hives, inspections, varroa counts, treatments, feedings, harvests, tasks, queens, tags and photos, also offline, and member management; API tokens and the details of an operation follow.

## Planned features

- **Hives and apiaries:** locations, moves, splits and merges, queens, and separate brood and honey sections with frame counts
- **Inspections:** brood, colony strength, temperament, swarm cells, hive weight and photos
- **Varroa:** mite counts and treatments, with a comparison before, during and after each treatment
- **Treatment records:** batch, supplier and withdrawal period, based on Article 108 of Regulation (EU) 2019/6
- **Feedings, harvests and tasks**
- **Offline use:** installable web app for Android that synchronises when there is a connection
- **Tag scanning:** open a hive by scanning its QR code or NFC tag
- **Shared access:** several beekeeping operations on one server, with the roles owner, editor and viewer
- **German and English**

Planned for later: PDF export of the treatment register, food store estimates, a Bluetooth tag scanner and self-hosted AI features.

## Technology

| Part | Choice |
|---|---|
| API | OpenAPI 3.0, written before the code |
| Server | Go |
| Web app | React, installable as a PWA |
| Storage | SQLite, with photos as files |
| Login | Any OpenID Connect provider; [Issuary](https://github.com/tinyrack-net/issuary) is the reference |
| Deployment | A single Docker container |

Scripts and devices can use the same API with an API token.

## Documentation

- [Architecture](docs/architecture.md): decisions, domain model and synchronisation
- [API specification](api/openapi.yaml): all endpoints and data types

## Running with Docker

```sh
cp .env.example .env   # then fill in the values
docker compose up -d --build
```

The container includes the web app. Open the address from `BEEKEEPER_PUBLIC_URL`, log in as a super admin and create the first operation under "Administration". On an Android phone, choose "Add to home screen" in Chrome to install it.

Register the two redirect URIs from `.env.example` at the OpenID Connect provider. Beekeeper needs such a provider and a reverse proxy with HTTPS. The proxy must accept requests of up to 20 MB, otherwise photos are refused (nginx: `client_max_body_size 20m`). Data is stored in the volume `beekeeper-data`.

## Development

Requires Go 1.27, Node.js 24, Docker and Make.

```sh
make dev       # app and server on http://localhost:8080 with a local Issuary on port 8090
make web-dev   # in addition: web app with live reload on http://localhost:5173
make test
make generate  # after changing api/openapi.yaml or the SQL files
```

Open <http://localhost:8080>, or <http://localhost:8080/api/docs> to try the API in Swagger UI. For live reload, log in on port 8080 first; port 5173 uses the same session. Log in with password `beekeeper` as:

- `admin@example.com`: super admin, may create tenants
- `owner@example.com`: ordinary user

To add an operation to the API, describe it in `api/openapi.yaml`, run `make generate` and write the handler in `internal/server`.

To check the API specification, with Node.js installed:

```sh
npx @redocly/cli lint api/openapi.yaml
```

## License

Licensed under the [Apache License 2.0](LICENSE). See [NOTICE](NOTICE) for the copyright holder.
