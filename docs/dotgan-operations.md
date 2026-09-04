# Dotgan registry operations

All `/api/*` routes below require an authenticated console session. Long-running
garbage collection, webhook delivery, and scanning are queued and never run on
the Docker push request path.

## Tag immutability

Rules use path globs. `*`, `?`, and character classes match within one path
segment; `**` as a complete segment matches zero or more segments, so
`production/**` protects nested repositories. Both repository and tag globs must match. An
existing matching tag cannot be overwritten or deleted, and a digest referenced
by any matching tag cannot be deleted. Initial creation and digest pulls remain
allowed. Repository deletion and retention also honor the rules.

```text
GET|POST                 /api/tag-immutability-rules
PUT|DELETE               /api/tag-immutability-rules/{id}
```

Example body: `{"repositoryGlob":"production/*","tagGlob":"v[0-9]*"}`.

## Registry secret lifecycle

`POST /api/secrets` accepts nullable `expiresAt`. `PATCH /api/secrets/{id}`
accepts `expiresAt` or `clearExpiresAt:true` in addition to push access fields.
`POST /api/secrets/{id}/rotate` optionally accepts a new `expiresAt`. Expiry is
checked even on authentication-cache hits and therefore applies immediately.
List responses expose `expiresAt` and `lastUsedAt`; plaintext secrets are only
returned by create and rotate.

## Storage usage and garbage collection

`GET /api/storage/usage` reports physical filesystem bytes, registry-wide
logical referenced bytes, and per-repository logical bytes. Content digests are
deduplicated globally and within each repository. A blob shared between
repositories can still appear in both repository subtotals; the registry-wide
logical total counts it once, and physical bytes are the authoritative on-disk
figure.

```text
POST /api/maintenance/gc
GET  /api/maintenance/gc/runs?limit=50&cursor=...
GET|PUT /api/maintenance/gc/settings
```

Set `DOTGAN_GC_CONFIG` to the registry YAML path. Dry runs need only
`{"dryRun":true}`. Destructive runs and destructive schedules require
`"confirm":"DELETE_UNREFERENCED_BLOBS"`. Only one run is accepted at a time.
Destructive GC fails closed when filesystem storage is unavailable or any
`_uploads` entry was touched during the one-hour safety window. Stop writes for
the strongest upstream GC safety guarantee.

## Backup and restore

Build `bin/dotgan-backup`. The workflow requires explicit offline confirmation,
stages a new directory, records SHA-256 and size for every file, verifies it,
then publishes it with one rename. Symlinks and special files fail closed.

SQLite uses `VACUUM INTO` for a consistent compact database. PostgreSQL uses
`pg_dump --format=custom`; the connection string is inherited through
`DOTGAN_DATABASE_URL`, never placed in command arguments. PostgreSQL restore
uses `pg_restore --clean --if-exists --exit-on-error`. Install matching major
versions of the PostgreSQL client tools.

```bash
# Stop registry writes first.
dotgan-backup backup --offline --output /backup/dotgan-2026-09-04 \
  --storage-root /var/lib/registry --sqlite /var/lib/registry/console.db
dotgan-backup verify --backup /backup/dotgan-2026-09-04

# Restore keeps timestamped *.pre-restore-* paths for rollback.
dotgan-backup restore --offline --confirm RESTORE \
  --backup /backup/dotgan-2026-09-04 \
  --storage-root /var/lib/registry --sqlite /var/lib/registry/console.db
```

For PostgreSQL omit `--sqlite` and set `DOTGAN_DATABASE_URL` in the process
environment. Always run `verify` before moving backups off-host and perform a
periodic restore drill. Database and blobs cannot be atomically restored as one
cross-system transaction, so keep the registry stopped until both complete.

## Webhooks

```text
GET|POST   /api/webhooks
PUT|DELETE /api/webhooks/{id}
POST       /api/webhooks/{id}/rotate
GET        /api/webhooks/{id}/deliveries?limit=50&cursor=...
```

Subscriptions support `push`, `delete`, `retention`, `gc`, and `scan`.
Requests carry `X-Dotgan-Event` and
`X-Dotgan-Signature: sha256=<hex HMAC-SHA256 of exact body>`. The signing secret
is shown only on endpoint creation or rotation. Delivery timeout is bounded to
1–30 seconds; redirects are rejected and failures use bounded exponential
retry. DNS is checked again at connect time. Loopback, private, link-local,
non-public, and carrier-grade NAT targets are denied unless an operator
explicitly sets `allowPrivate:true`.

## Trivy scanning and SBOM

Scanning is optional and never blocks a push. Configure an operator-installed
binary with `DOTGAN_TRIVY_PATH` and the registry `host[:port]` (without a scheme
or path) with `DOTGAN_SCAN_REGISTRY`. Both are required, preventing an
unqualified image name from falling through to Docker Hub. Dotgan passes its
memory-only system credential through the scanner child environment, never
through arguments or logs. Dotgan never downloads a scanner at runtime. Following
the March 2026 compromised-release incident, use verified Trivy **0.74.0** (or a
later version your security process has independently approved), never
`latest`. Verify the release checksum/signature from the official release
channel before installation and pin the package version or container digest.

```text
POST /api/scans                         manual trigger
GET  /api/scans?repository=...&cursor= history summaries
GET  /api/scans/{id}                    raw report + CycloneDX SBOM
GET|PUT /api/scan-settings              scan-on-push and timeout
```

At most two scanner processes run concurrently. Each uses
`exec.CommandContext` with an argument list (no shell), a configurable
30–3600-second timeout, and a bounded output buffer. Results normalize critical,
high, medium, low, and unknown counts while durably retaining the raw JSON report
and CycloneDX SBOM. Missing Trivy produces a clear failed scan record. Scanning
does not block pulls.

TLS verification remains enabled by default. For an explicitly trusted
self-signed deployment, set `DOTGAN_TRIVY_INSECURE=true`; there is no automatic
insecure loopback fallback.

## API compatibility

History APIs use opaque keyset cursors. Mutation APIs emit console audit
records. New migration `0007_registry_operations.sql` is forward-only and runs
unchanged on SQLite and PostgreSQL; all owned tables include non-null
`created_at` and `updated_at` columns.
