# dotgan · 돗간

> *dotgan* (돗간) — "dot" from docker + *gotgan* (곳간), the storehouse of Joseon-era Korea.
> A place to stack your containers.

A fork of [distribution/distribution](https://github.com/distribution/distribution) v3.1.1
with a **built-in management console** (REST API + React UI) in the same registry binary.

```bash
docker run -d -p 5000:5000 -p 5001:5001 -v dotgan:/var/lib/registry nyj5979/dotgan
```

- Issue and revoke `docker login` accounts (secrets) from the console UI — passwords are
  server-generated (32 random bytes, base64url), **shown exactly once**, stored only as bcrypt
- Console login accounts (operators) are fully separate from registry secrets — operator
  passwords are chosen by you, not generated
- **PostgreSQL** when `DOTGAN_DATABASE_URL` is set, automatic **SQLite** fallback otherwise
- Sessions the nginx-proxy-guard way — a JWT carrying only a session id plus a revocable DB
  session row; no HA, so an in-process cache replaces Valkey
- htpasswd auth is **removed** — leftover htpasswd config fails startup with a migration hint

**한국어** → [README.ko.md](README.ko.md) · upstream README → [README.upstream.md](README.upstream.md)

## Layout

```
port 5000 — registry API (http.addr)
└── /v2/*      docker push/pull (upstream, untouched)

port 5001 — admin console (DOTGAN_CONSOLE_ADDR)
├── /api/*     console REST API
├── /healthz   process + DB health
└── /*         console UI (React, go:embed, EN/KO)
```

The two listeners are intentionally separate: expose 5000 to docker clients,
keep 5001 on your internal network (or behind your reverse proxy's auth).

```mermaid
sequenceDiagram
    participant GH as GitHub Actions
    participant R as dotgan (:5000 registry, :5001 console)
    participant DB as postgres | sqlite
    participant OP as operator browser

    OP->>R: POST /api/auth/login (operator id/pw)
    R->>DB: verify console_user → INSERT console_session
    R-->>OP: Set-Cookie: JWT(sid)
    OP->>R: POST /api/secrets {username: github-action, canPush: true}
    R->>DB: INSERT registry_credential (bcrypt)
    R-->>OP: plaintext secret (shown once)

    GH->>R: docker login / push (Basic github-action:secret)
    R->>DB: lookup registry_credential (+verify cache, TTL 5m)
    R-->>GH: 200 / push proceeds
```

### Auth model

| Account | Stored in | Password | Used for |
|---|---|---|---|
| registry secret | `registry_credential` | generated, shown once, bcrypt | `docker login` (CI, deploy hosts) |
| console operator | `console_user` | operator-chosen, bcrypt | console UI login |

- Registry auth is a custom `AccessController` (`registry/auth/dotgan`) registered in place
  of htpasswd. Creating/deleting/rotating a secret takes effect **immediately, without a
  restart** — the console flushes the in-process verify cache directly.
- Permissions are per-account global `pull` / `pull+push`. Only `canPush` accounts may
  push or delete. (The schema's `scope` column is reserved for per-repo scoping — unused.)
- Console sessions: the JWT (HS256) carries only a session id; the `console_session` row is
  the source of truth. 7-day sliding idle + 30-day absolute expiry. Changing your password
  revokes every other session. The JWT secret is generated on first boot and persisted in
  the DB — sessions survive restarts.
- The console reads catalogs/tags by calling its own `/v2/` over loopback with a
  memory-only system credential — one auth path, never listed in the UI.

## Running

### docker compose (postgres)

```bash
ADMIN_PASSWORD=<console admin password> docker compose up --build -d
open http://localhost:5001        # console (registry API: :5000)
```

Remove the `postgres` service and `DOTGAN_DATABASE_URL` from the compose file to fall back
to SQLite at `/var/lib/registry/console.db`.

### Local development

```bash
# UI (optional — without it the console page shows "not built")
cd console/web && npm ci && npm run build && cd ../..

go build -o bin/registry ./cmd/registry
DOTGAN_SQLITE_PATH=/tmp/console.db \
DOTGAN_ADMIN_USER=admin DOTGAN_ADMIN_PASSWORD=admin1234 \
  ./bin/registry serve cmd/registry/config-dev.yml
```

For UI work run `cd console/web && npm run dev` — vite proxies `/api` to `:5001` and `/v2` to `:5000`.

## Environment variables

| Variable | Description | Default |
|---|---|---|
| `DOTGAN_DATABASE_URL` | postgres URL; postgres is used when set | (unset → sqlite) |
| `DOTGAN_SQLITE_PATH` | sqlite fallback path | `/var/lib/registry/console.db` |
| `DOTGAN_ADMIN_USER` | initial console admin id (first boot only) | `admin` |
| `DOTGAN_ADMIN_PASSWORD` | admin password. If unset, a temporary password is generated and **printed to the log once** | (generated) |
| `DOTGAN_JWT_SECRET` | console session JWT signing key | (generated, kept in DB) |
| `DOTGAN_CONSOLE_ADDR` | console listen address | `:5001` |
| `DOTGAN_REGISTRY_HOST` | external registry address for docker login snippets — only needed when the published port differs from the listen port | `<console hostname>:<registry port>` |

The `REGISTRY_*` prefix is consumed by the upstream configuration parser, hence `DOTGAN_*`.

The auth section of config.yml:

```yaml
auth:
  dotgan:
    realm: dotgan
```

## GitHub Actions

Console → secrets tab → issue a `github-action` account with `pull+push`, put the revealed
secret into the repo secret `REGISTRY_PASS`. The workflow is a plain docker login:

```yaml
- run: echo "${{ secrets.REGISTRY_PASS }}" | \
    docker login ${{ secrets.REGISTRY_HOST }} -u github-action --password-stdin
```

Issue separate `pull`-only accounts for deploy hosts — push/delete attempts get 401.

## Migrating from htpasswd

1. Change `auth: htpasswd:` to `auth: dotgan:` in your config (see above)
2. Re-issue accounts in the console — htpasswd passwords are not imported
3. Swap the secrets on CI / deploy hosts

Startup fails with a hint while `auth: htpasswd:` remains.

## Tracking upstream

The module path (`github.com/distribution/distribution/v3`) is kept as-is. Our changes are
isolated in new directories (`console/`, `registry/auth/dotgan/`); upstream edits are limited
to `cmd/registry/main.go` (blank import), `Dockerfile` (web stage), `cmd/registry/config-*.yml`,
and the removal of `registry/auth/htpasswd/`.

```bash
git fetch upstream --tags
git merge v3.2.0 --allow-unrelated-histories   # history is squashed; conflicts limited to the files above
go mod vendor
go test ./console/... ./registry/auth/dotgan/
```

## Code layout (new code)

```
console/
├── mount.go              # registry.RegisterHandler — routes /api, /healthz, UI
├── bootstrap.go          # first-boot admin creation
├── store/                # postgres | sqlite (modernc, CGO-free) + embedded migrations
├── session/              # JWT + console_session + in-process cache
├── api/                  # secrets / users / sessions / repositories handlers
└── web/                  # React 19 + TS + Vite + Tailwind, go:embed all:dist, EN/KO
registry/auth/dotgan/
├── access.go             # AccessController — Basic → DB verify → pull/push decision
└── cache.go              # verify cache (TTL 5m) + Invalidate + system credential
```

## Tests

```bash
go test ./console/... ./registry/auth/dotgan/
```

- auth: pull-only push denial, disabled accounts, cache hit/invalidation, system credential
- store: sqlite migrations/CRUD/session lifecycle (postgres is covered by the same portable
  SQL plus a rebind test)
- session: expiry, revocation, other-session invalidation on password change, JWT secret
  persistence across restarts

E2E via docker compose: issue a secret → `docker login`/push → check the UI → delete the
secret → immediate 401.

## License

Apache-2.0, same as upstream. See [LICENSE](LICENSE).
