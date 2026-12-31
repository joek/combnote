# CombNote architecture

Status: draft, 2026-12-24. Items marked **(proposed)** still need confirmation.

## Goals

- Keep records for one or more beekeeping operations, including at apiaries without mobile reception.
- Run as a single self-hosted container.
- Offer one documented API for the web app, scripts and devices.

Not in the first version: AI features inside the app, audio uploads, iOS, PostgreSQL, sharing single apiaries, equipment tracking.

## Overview

```
Android phone / desktop browser        Scripts, Home Assistant, sensors
  React PWA + local database                     |
        | session cookie                         | API token
        +-------------------+--------------------+
                            v
              Go server (API + embedded React build)
                    |                    |
       SQLite and photo files     Issuary (OIDC)
            on a volume
```

## API

- `api/openapi.yaml` (OpenAPI 3.0) is the source of truth. Go server interfaces and TypeScript types are generated from it; CI fails if they are out of date.
- Order of work for every feature: spec, server, frontend.
- The server checks every request against the spec before it reaches a handler: login, role (`x-required-role`), parameters and body. An operation without a declared role prevents the server from starting.
- Base path `/api/v1`. Tenant data is under `/api/v1/tenants/{tenantId}/...`.
- The server offers Swagger UI at `/api/docs`. It uses the normal login and can be turned off with `COMBNOTE_API_DOCS=false`.
- Errors use RFC 9457 problem details. If a login fails in a browser, the server instead redirects to the app with the error code. Lists use cursor pagination.
- Timestamps are UTC in RFC 3339 format.

## AI tools (MCP)

- AI tools connect at `/mcp` with the Model Context Protocol (streamable HTTP, without sessions). `COMBNOTE_MCP=false` turns it off. Users find the setup in [mcp.md](mcp.md).
- The MCP server (`internal/mcpserver`) is a client of the API within the same process. Every tool sends requests with the caller's API token to the handler that also serves other clients, so login, roles, validation and rules exist only once. The session cookie is not accepted.
- The schemas of the tools come from the API spec. A new field or filter becomes available without a change in the MCP server; a new type of record needs an entry in `allTypes`.
- There are no tools for deleting, because a deleted hive takes its history with it. A viewer token gets only the reading tools.
- When creating records, the AI chooses an `importKey`, and the server derives the record ID from it. Repeating an import therefore creates no duplicates.
- Fields that the API does not know are refused, not ignored as in the API. Otherwise the AI would believe that they had been saved.
- ChatGPT accepts only OAuth. That would make CombNote an authorization server with a consent page, short-lived tokens and Client ID Metadata Documents. The tools would not change.

## Persistence

- SQLite in WAL mode, using a driver without CGO (`modernc.org/sqlite`).
- Data access sits behind Go repository interfaces, with `sqlc` for queries and `goose` for migrations.
- IDs are UUIDv7. SQLite-specific SQL is avoided where practical, so that PostgreSQL can be added later.
- SQLite means one running server instance. Needing several is the trigger for adding PostgreSQL.
- Backups must use SQLite's backup mechanism, not a plain copy of the live file.

## Photos

- A photo belongs to exactly one record: an apiary, hive, inspection, varroa count or treatment.
- SQLite stores the metadata: owning record, content type, size, checksum, time taken and upload state. The image itself is a file on the same volume, at `blobs/{tenantId}/{photoId}`, with its thumbnail next to it (`.thumbnail`).
- File access sits behind the `blob.Store` interface, so S3-compatible storage can be added later. It becomes necessary if several server instances are needed.
- Files never change after upload; replacing a photo creates a new one. The server writes to a temporary file, renames it, and only then marks the photo as uploaded.
- Upload has two steps: create the metadata, then `PUT` the image. Both can be repeated safely. The app sends records first and photos afterwards, so a slow photo does not hold up inspection data.
- The app scales photos down to 2,560 pixels on the longer side before storing them locally, and creates its own thumbnail. Images are sent while the app is open, after the records of all tenants; new entries go before the next image.
- Photos of an unfinished inspection or varroa count are part of its draft. They become records when it is saved.
- The server accepts JPEG, PNG and WebP up to 20 MiB and 50 megapixels, checks the actual file type and creates a thumbnail.
- The server keeps only those parts of an image file that are needed to show the picture. This removes the location, other embedded data, and anything appended to the file. The picture is not compressed again. JPEG images keep their orientation.
- Images are processed one at a time, because decoding a large one takes a lot of memory.
- An upload changes the state of a photo, but not its version, because nobody edited the photo.
- Photos are served only through the API, with the same tenant check as other data. Offline, the app keeps thumbnails and loads full images on demand.
- Deleting a photo hides it immediately; the files are removed after 7 days. Deleting a record also deletes its photos.
- Back up the database first and the files second. With the grace period, every photo in the database backup then has its file, as long as less than 7 days pass between the two.

## Authentication

| Client | Method |
|---|---|
| Web app / PWA | The server performs the OIDC login and sets a session cookie |
| Scripts and devices | API token as `Authorization: Bearer ...` |

### OIDC login

- Issuary is the reference provider. Only standard OIDC is used, so another provider can replace it.
- The server is a confidential client using authorization code flow with PKCE (S256), `state` and `nonce`.
- Scopes are `openid profile email`. `offline_access` is not needed, because the server keeps its own session.
- Users are identified by issuer and `sub`, never by email.
- The cookie is `HttpOnly`, `Secure` and `SameSite=Lax`. State-changing requests also check the `Origin` header.
- Logging out ends the session in CombNote, removes the local data of the device and then ends the login at the provider (`end_session_endpoint`). Otherwise the next login would need no password. `COMBNOTE_OIDC_LOGOUT=false` turns the last step off, for providers that several applications share.
- Users can choose a display name and a profile image in CombNote. A login does not overwrite them. The image is stored as a JPEG of up to 480 pixels at `blobs/avatars/{userId}`; so far, only the user can load it.
- Disabling a user in Issuary does not end an existing CombNote session. Sessions therefore have a limited lifetime and can be revoked in CombNote.

### API tokens

- Shown once and stored only as a hash.
- Revocable, with an optional expiry.
- Usable for the API and MCP, or only for MCP. The second kind can delete nothing even if it is stolen, because the MCP server has no tools for that. The API refuses it with `mcp_only`.
- After 20 requests per minute with invalid tokens, a client gets 429 instead of 401, and the log contains one warning with its address. Valid tokens are never refused, because clients can share an address. The address comes from the last entry of `X-Forwarded-For` if the connection comes from a private address, otherwise from the connection.
- Bound to one tenant and one role. The effective role is the lower of the token's role and its creator's current role.

## Authorization

| Role | Permissions |
|---|---|
| Viewer | Read beekeeping data |
| Editor | Viewer, plus create, change and delete beekeeping data |
| Owner | Editor, plus manage members, API tokens and tenant settings |

- Memberships and roles are stored in CombNote, not in Issuary. A user can belong to several tenants.
- Every tenant has at least one owner.
- Removing a member also deletes the API tokens that person created for the tenant.
- Non-members receive 404, so tenant IDs are not revealed.
- The super admin is a system role configured by issuer and `sub`. It creates tenants and assigns the first owner. It gives no access to beekeeping data.
- **(proposed)** Members are added by email. The invitation is linked to the user at first login, and only if the provider reports the email as verified.

## Mobile and offline

The Android client is the web app installed as a PWA in Chrome. Chrome on Android offers NFC and Bluetooth LE to web apps, so no separate app build or login flow is needed. The app requires HTTPS.

If the browser proves too limiting, or iOS is needed, the same React code can be packaged with Capacitor. Local storage and scanning are kept behind interfaces for this reason. That step would add a login flow for native apps.

### Synchronisation

- The app reads from and writes to a local database (IndexedDB).
- Local changes go into an outbox and are sent through the normal API. IDs are created on the client, so a repeated request has no additional effect. The outbox holds at most one change per record; editing a record again replaces it. The app shows records with these changes applied, so discarding a change restores the state of the server.
- Every user has their own local database on a device. Logging out deletes it; an expired session does not.
- A synchronisation loads changes first and then sends the outbox. This way, the app notices if the server was restored from a backup.
- An unfinished new inspection, varroa count or harvest is kept as a draft on the device, because phones close apps in the background. It is not synchronised.
- If a response is lost, the server may have stored a change without the app knowing. The app remembers what it sent, so its own earlier attempt does not count as a conflict.
- A change that the server refuses waits for the user's decision and does not hold up other changes, except those that depend on it.
- `GET /api/v1/tenants/{tenantId}/changes?cursor=...` returns changes since the last sync. The cursor is a per-tenant sequence number, not a timestamp.
- All types of records share one table with ID, version and change number. Deleted records keep their row there, without content, so that deletions reach every device. These rows are never removed so far.
- The app sends records in an order in which references exist: apiaries before hives, and a parent hive before its split. The server rejects references to unknown records.
- Each record has a version, exposed as an ETag. Updates send `If-Match`; a mismatch returns 412 and the user resolves the conflict. Updates replace the whole record (`PUT`). Repeating an update that was already applied succeeds.
- If a session expires offline, unsent changes stay in the outbox until the same user logs in again.
- If a user loses access to a tenant, the app deletes that tenant's local data at the next sync.
- The app requests persistent storage and shows the number of unsent changes, because the browser may otherwise evict local data.

## Tag scanning

- A tag identifies a hive and moves with the colony when it changes boxes. It can be released and assigned to another hive. The server stores the tag's type and value, unique within a tenant. NFC and RFID identifiers must be sent as upper-case hexadecimal without separators; the server rejects other forms instead of converting them. No beekeeping data is stored on the tag.
- Tags are looked up in the local database, so scanning works offline.
- All sources implement one `TagScanner` interface that emits a type and a value: QR code, phone NFC, and later a Bluetooth scanner. A value can also be entered by hand; it then finds tags of any type.
- Any QR code or NFC tag can be used, because the app only stores what identifies it. Removing a tag from a hive releases it, so the next scan offers to assign it again.
- **(proposed)** Use NFC tags (13.56 MHz, for example NTAG213), because both a phone and a self-built scanner can read them.
- The self-built scanner should use Bluetooth LE. It can act as a keyboard, which is simplest, or offer a custom GATT service, which also allows battery status and feedback.

## Domain model

A hive is the colony. The physical box is not tracked.

| Entity | Purpose |
|---|---|
| Tenant | A beekeeping operation; owns all data below |
| Apiary | A location with hives |
| Hive | The colony; has a kind (production or nucleus), a current apiary and a status such as active, merged, sold or dead |
| Tag | Type and value; assigned to at most one hive |
| Queen | Year, marking, studbook number, origin, and the hive she heads |
| Inspection | Observations at a point in time: queen seen, brood stages, strength, calmness, gentleness, swarm cells, frames and layers added, weather, hive weight, notes |
| Varroa count | Mites counted in a hive, with method and time period |
| Treatment | A course of one product on one hive, with start, end and effect period |
| Application | One dated dose within a treatment, with batch, supplier and receipt |
| Feeding | Type and amount |
| Harvest | Amount, date, honey type and water content; recorded per hive |
| Task | Follow-up work with a due date |
| Photo | Image attached to one record |

A hive also records the hive it was split from, the hive it was merged into, and its moves between apiaries.

### Layers and frames

- A hive has a brood section and a honey section, separated by a queen excluder. Each has its own layers, frames and check. A frame moved between them is removed from one and added to the other.
- A layer (Zarge) holds 10 frames by default. The number can be changed per hive and section, for example for nucleus boxes.
- Each section starts with an initial number of layers and frames. Inspections record what was added or removed; the current totals are calculated from these changes.
- Frames are recorded by kind: foundation, drawn, and brood or food in the brood section; foundation, drawn and honey in the honey section. Only the total per section is tracked, because foundation later becomes drawn comb.
- The app checks the new total of each section before saving an inspection:

| New total | App asks |
|---|---|
| Fills a different number of layers, for example 10 to 20 | Was a layer added or removed? |
| Does not fill the layers, for example 11 | Was another frame removed, or is the difference intended? An intended difference needs a reason. |

- If a layer was entered without its frames, the app offers to add or remove a full layer of one kind of frame.
- An existing mismatch does not prevent an inspection that does not touch the section, such as weighing the hive.
- The app calculates the totals in the same way as the server, so that they are also right with unsent inspections.
- The server accepts a mismatch and marks the section as `unexplained`. Rejecting it would block offline changes that arrive late or out of order.
- A difference counts as explained if the latest inspection with an entry for that section gives a reason. "Latest" refers to the date of the inspection, not to when it arrived.
- When an inspection changes the totals, the hive is sent to offline clients again, but keeps its version, because nobody edited the hive itself.
- Deleting a hive is meant for mistakes. It also deletes the queens, inspections, varroa counts, feedings, harvests and tasks of the hive, and releases its tags. Deleting an apiary also deletes the tasks of the apiary.

### Hive weight

An inspection can consist of a weight only, so a hive can be weighed without opening it. Together with the layers and frames at that time, the weight is the basis for estimating food stores. The estimate itself is a later feature.

### Varroa counts

- A count is a separate record, so it can be made with or without an inspection.
- The method determines what else is recorded and which result is calculated:

| Method | Recorded | Result |
|---|---|---|
| Mite drop on a board | Mites, start and end of the period | Mites per day |
| Sample (sugar roll, alcohol wash, CO2) | Mites, number of bees | Mites per 100 bees |

- Only results from the same kind of method are compared with each other.

### Treatments

A treatment is a course containing one or more applications:

| Type | Example | Applications | End |
|---|---|---|---|
| Single | Oxalic acid trickling | One | Same as start |
| Repeated | Oxalic acid vaporisation every few days | One per dose | Last application |
| Continuous | Strips left in the hive | One, when inserted | When removed |

- The start is the first application. A continuous treatment without an end is still running.
- `effectUntil` is the time until which the treatment is expected to keep killing mites. It is calculated as the end plus `effectDays`. Each product has a default number of days, which can be changed for each treatment. Adding a dose therefore moves `effectUntil` automatically.

Counts are not linked to treatments by hand. Their phase follows from the dates:

| Phase | Rule |
|---|---|
| Before | The count ends at or before the start of the treatment |
| During | The count overlaps the time from start to `effectUntil` |
| After | The count starts at or after `effectUntil` |

- A mite drop count has a start and an end; a sample has a single point in time. Times are stored, not only dates, because a count and a treatment often happen on the same day.
- One count can be "after" for one treatment and "before" for the next.
- Before and after only include counts up to the neighbouring treatment of the same hive. "Before" reaches back to the time until which earlier treatments worked, and "after" ends when the next treatment starts.
- The phase is calculated, never stored, so correcting a date corrects the evaluation. The test cases for this rule are in `api/testcases/treatment-phases.json`, so that the app can use the same ones as the server.
- Treating several hives at once creates one treatment per hive. The app offers the next dose or the removal for all hives that have been treated together so far.
- To show the effect, the app compares the last count before a treatment with the first one after it, if both have the same unit.
- For a new treatment, the app suggests the values of the last one with the same product, including batch, supplier and receipt. It points out that these have to be checked.

### Treatment register

Beekeepers must keep a register of medicines used (Bestandsbuch) under Article 108 of Regulation (EU) 2019/6. The records must be available for at least five years. The model holds every required item:

| Article 108 (2) | Stored in |
|---|---|
| a) Date of first administration | Application |
| b) Name of the medicine | Product; batch number on the application |
| c) Quantity | Application |
| d) Supplier's name and address | Application |
| e) Evidence of purchase | Application (receipt number) |
| f) Animals treated | Hive, and its apiary at the time of the application |
| g) Prescribing veterinarian, if any | Treatment |
| h) Withdrawal period, even if zero | Treatment, prefilled from the product |
| i) Duration of treatment | Application, or start and end of the treatment |

A hive that has treatments cannot be deleted, and neither can a product that treatments use. Exporting the register is not part of the API yet.

## Languages

- The app is available in German and English from the start. It follows the browser language; the user can change it on each device, like the choice between light and dark colours.
- Translations are files in the frontend (`react-i18next`). The build fails if a key is missing in one language.
- Numbers, dates and units are formatted for the selected language.
- The API is language-neutral: clients translate error codes and enum values. Text entered by users is not translated.
- Code, API and documentation are in English.

## Operations

- One Docker image contains the server and the React build. The app is embedded in the server binary and kept in memory. A service worker stores it on the device for offline use; a new version is offered, not forced, so that no form is lost. The database and photos are on a mounted volume.
- Configuration is through environment variables; see `.env.example`. The client secret is read from a file (`COMBNOTE_OIDC_CLIENT_SECRET_FILE`), which Docker Compose provides as a secret. The variable `COMBNOTE_OIDC_CLIENT_SECRET` is meant for development.
- The container runs without root and with a read-only file system, apart from the data volume and `/tmp`.
- A Git tag such as `v0.1.0` makes GitHub test the code and publish the image for amd64 and arm64 as `ghcr.io/joek/combnote`.
- Migrations are applied when the server starts.
- `/healthz`: the process is running; no dependency checks.
- `/readyz`: the database is reachable and migrations are applied. Issuary is not checked, so its outage does not stop existing sessions.
- `/metrics`: optional Prometheus metrics, not exposed publicly.
- `combnote healthcheck` is a subcommand for Docker's `HEALTHCHECK`.

## Later

AI features inside the app are planned as a separate, self-hosted service. It should use the public API or MCP like any other client, so nothing needs to be prepared for it now.
