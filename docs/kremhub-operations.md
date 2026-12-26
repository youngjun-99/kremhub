# KremHub registry operations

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

## Repository deletion

An Admin can delete a whole repository. One without tags is deleted right away;
one that still has tags answers `409` unless `withImages=true` is given, and the
console asks before it sends that. Repositories below it (`team/app` when
`team` is deleted) are not touched. The image limit of the repository goes with
it, its quota and retention rule stay. Layer data is freed by the next garbage
collection. Pushes are refused for the moment the deletion takes.

```text
DELETE                   /api/repository?repository=org/team/image[&withImages=true]
```

## Trusted push addresses

An Admin can let specific addresses push without `docker login`. A request that
carries no credentials and comes from a registered network may pull and push
every repository. Delete and catalog listing still require a credential, a
request that does carry credentials is always checked against them, and tag
immutability and quotas apply as usual. The activity log actor is `ip:<address>`.

```text
GET|POST                 /api/trusted-ips
DELETE                   /api/trusted-ips/{id}
```

Example body: `{"cidr":"203.0.113.10","description":"build server"}`. `cidr` is
one address or a network; `/0` is refused.

Behind a reverse proxy the connection comes from the proxy, so set
`KREMHUB_TRUSTED_PROXIES` to the proxy's address as KremHub sees it, for example
`172.18.0.5` or a dedicated proxy network `172.18.0.0/16`. KremHub then reads
`X-Forwarded-For` from the right and uses the first address that is not a listed
proxy, so entries a client adds itself are ignored. List only proxies: any host
in this range can claim any address. The proxy must append to or set
`X-Forwarded-For` (nginx: `$proxy_add_x_forwarded_for`). A forwarded request from
an unlisted proxy never matches, even if the proxy's own address is registered.

`GET /api/trusted-ips` returns `currentIp`, the caller's address by the same
rules, or `currentIpError`. Check it before registering: a TCP-level proxy, or
Docker's userland proxy, sends no header and makes every client appear as one
gateway address such as `172.17.0.1`. Never register such an address, because
that opens push to everyone.

## Tag retention

Retention rules are repository-specific and start disabled. A rule may keep the
most recent N tags by observed push time, permanently preserve tags matching a
Go regular expression, and delete manifests that have remained untagged for a
configured number of days. A zero keep count or zero untagged period disables
that cleanup mode; with no rule, KremHub deletes nothing.

```text
GET|POST                 /api/tag-retention-rules
PUT|DELETE               /api/tag-retention-rules/{id}
POST                     /api/tag-retention-rules/{id}/dry-run
POST                     /api/tag-retention-rules/{id}/run
```

Create and policy-edit operations leave the rule disabled. Run the dry-run to
record a preview before enabling it. Policy changes invalidate the preview and
disable the rule again. Manual destructive execution additionally requires the
`DELETE_RETENTION_CANDIDATES` confirmation value. Enabled rules are evaluated by
the one-minute maintenance scheduler.

Every candidate is checked with the tag-immutability policy immediately before
deletion. Immutable tags always win. Tag cleanup uses the registry tag-delete
operation, so sibling tags that point at the same digest remain intact. Each
successful or failed deletion records the rule, repository, target, reason, and
outcome in the audit log and emits a retention webhook event.

KremHub records push timestamps from in-process registry events. Tags that
predate this tracking are discovered but have an unknown push time and are
protected rather than assigned an invented timestamp. Untagged-manifest aging
can only cover manifests observed by this event tracking, including manifests
untagged by KremHub. The Distribution HTTP API cannot enumerate historical
untagged manifests or recover historical push times, so older unknown data must
be handled by an explicit operator migration or GC review.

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

## Repository quotas

Repositories are unlimited unless an Admin explicitly sets a byte limit. The
console first pauses registry mutations and inventories the repository's
currently tagged, referenced blobs, so enabling or changing a quota starts from
a consistent known baseline.

```text
GET    /api/repository-quotas
PUT    /api/repository-quota?repository=org/team/image
DELETE /api/repository-quota?repository=org/team/image
```

The PUT body is `{"limitBytes":10737418240}`. DELETE removes enforcement and
makes the repository unlimited; it does not delete registry content.

Enforcement runs inside KremHub's automatically installed Distribution
repository middleware, not in the out-of-band console HTTP client. The wrapper
reserves capacity in the shared console database immediately before
`BlobWriter.Commit`. A commit that would exceed the limit is rejected before
the storage driver's commit with the OCI Distribution `DENIED` code and a
message containing current usage, the configured limit, and the proposed blob
size. Monolithic blob puts use the same reservation path.

Distribution cross-repository mounts normally create a link during upload
creation and bypass `BlobWriter.Commit`. For a quota-enabled target repository,
KremHub disables that optimization and returns the standard upload fallback so
the final commit is checked. Unlimited targets retain cross-repository mounts.

Quota reservations are serialized by locking the repository quota row. Once a
baseline is initialized, KremHub processes that share the same PostgreSQL or
MySQL database therefore include concurrent commits in the check and do not
intentionally allow a small concurrency overrun. On MySQL these transactions
run at READ COMMITTED, so a waiter sees what the previous lock holder
committed, as with PostgreSQL's default. SQLite serializes writes
through its single Store connection. Quota creation and baseline refresh use
the in-process mutation pause; an HA deployment must route those Admin actions
through a maintenance window that pauses every registry replica. Temporary
upload chunks are written before commit and can consume physical storage even
when the final commit is denied; cancelled uploads must still be covered by
normal upload cleanup. Direct storage edits or writers that bypass KremHub can
make accounting drift. Successful GC refreshes every configured baseline while
the destructive-GC mutation pause is still held.

The baseline inventory uses the Distribution HTTP API, which cannot enumerate
historical untagged uploads. Pre-existing untagged blobs are therefore not
included until they become referenced or are removed by GC. Blob commits made
after quota activation are tracked even before a manifest references them.
Review this limitation and run GC before setting a tight quota on an existing
repository.

```text
POST /api/maintenance/gc
GET  /api/maintenance/gc/runs?limit=50&cursor=...
GET|PUT /api/maintenance/gc/settings
```

Set `KREMHUB_GC_CONFIG` to the registry YAML path. Dry runs need only
`{"dryRun":true}`. Destructive runs and destructive schedules require
`"confirm":"DELETE_UNREFERENCED_BLOBS"`. Only one run is accepted at a time.
Destructive GC fails closed when filesystem storage is unavailable or any
`_uploads` directory was touched during the one-hour safety window, which also
covers a push that just ended. A destructive schedule waits for a quiet hour
instead of recording a failed run. Stop writes for the strongest upstream GC
safety guarantee.

GC also removes manifests that no tag reaches, directly or through an image
index, so deleting a tag frees the platform images behind it. Images pulled
only by digest need a tag to survive. While an enabled tag retention rule has a
waiting period for untagged manifests, GC leaves untagged manifests to it.

After a destructive run KremHub empties the in-memory blob descriptor cache.
With `blobdescriptor: redis`, flush that cache yourself after GC: a stale entry
lets a push skip a layer that no longer exists.

## Backup and restore

Build `bin/kremhub-backup`. The workflow requires explicit offline confirmation,
stages a new directory, records SHA-256 and size for every file, verifies it,
then publishes it with one rename. Symlinks and special files fail closed.

SQLite uses `VACUUM INTO` for a consistent compact database. PostgreSQL uses
`pg_dump --format=custom`; the connection string is inherited through
`KREMHUB_DATABASE_URL`, never placed in command arguments. PostgreSQL restore
uses `pg_restore --clean --if-exists --exit-on-error`. Install matching major
versions of the PostgreSQL client tools.

MySQL needs no client tools. `kremhub-backup` writes `console.mysql.jsonl`
itself from one consistent snapshot: every base table's `SHOW CREATE TABLE`
statement and its rows as the server's text values, closed by a trailer that
counts both, which `verify` checks. Restore drops and recreates the backup's
tables with foreign key checks off, then loads every row in one transaction.
Because MySQL commits DDL statements on their own, a restore that fails after
it starts dropping tables leaves the database partially restored. Running the
restore again starts over. Restore refuses a target database that holds tables
the backup does not have, before it touches storage, and backup refuses a
database with views, triggers, routines or events.

```bash
# Stop registry writes first.
kremhub-backup backup --offline --output /backup/kremhub-2026-09-04 \
  --storage-root /var/lib/registry --sqlite /var/lib/registry/console.db
kremhub-backup verify --backup /backup/kremhub-2026-09-04

# Restore keeps timestamped *.pre-restore-* paths for rollback.
kremhub-backup restore --offline --confirm RESTORE \
  --backup /backup/kremhub-2026-09-04 \
  --storage-root /var/lib/registry --sqlite /var/lib/registry/console.db
```

For PostgreSQL and MySQL omit `--sqlite` and set `KREMHUB_DATABASE_URL` in the
process environment. A backup restores only into the engine it came from. Always run `verify` before moving backups off-host and perform a
periodic restore drill. Database and blobs cannot be atomically restored as one
cross-system transaction, so keep the registry stopped until both complete.

### PostgreSQL restore drill

Treat a backup as usable only after restoring it into a newly created empty
database. Use isolated source and restore databases and an isolated registry
storage path. Load `KREMHUB_DATABASE_URL` through the host's secret manager or
masked environment setup; do not put connection credentials in command
arguments, URLs in shell history, or logs.

1. Install `pg_dump` and `pg_restore` with the same major version as the source
   and restore PostgreSQL servers. Record all three versions before the drill.
2. Stop registry writes and run `kremhub-backup backup --offline`, then
   `kremhub-backup verify`.
3. Check `manifest.json`, the `PGDMP` magic bytes, archive size, checksums, and
   `pg_restore --list` output. The archive must contain `TABLE DATA` entries for
   all console tables, including `schema_migration`.
4. Point `KREMHUB_DATABASE_URL` at a completely new database with no application
   tables. Run `kremhub-backup restore --offline --confirm RESTORE` against an
   isolated empty storage directory.
5. Compare actual values for credentials, tag immutability rules, webhooks,
   scan settings/results, and audit entries. Verify a restored registry
   credential still authenticates, an invalid webhook-delivery foreign key is
   rejected, and a new UUID-keyed row can be inserted after restore.
6. Start the registry process against the restored database. Require a healthy
   console endpoint, authenticate, and query the secret, immutability, webhook,
   scan, and audit lists before accepting the backup.

The repository integration drill is `TestPostgresBackupRestoreRoundTrip`. It
requires distinct `KREMHUB_TEST_POSTGRES_SOURCE_URL` and
`KREMHUB_TEST_POSTGRES_RESTORE_URL` values. Set
`KREMHUB_TEST_REGISTRY_BINARY` to also start the real registry/console process.
The MySQL drill is `TestMySQLBackupRestoreRoundTrip`, which needs only
`KREMHUB_TEST_MYSQL_ADMIN_URL` and creates its own source and restore databases.
It restores in place and into an empty database, and checks that a target with
an unknown table is refused.

The September 8, 2026 drill used PostgreSQL and client tools 18.6. The current
regression archive was approximately 42 KiB with one filesystem test object and
table-data entries for all 20 console schema tables, including repository quota
state. Restore into a separate empty database succeeded, all seeded values
matched, the credential hash still authenticated, foreign keys remained active,
a post-restore insert succeeded, and the restored console returned all required
lists. A deliberate PostgreSQL 18.6 `pg_dump` to PostgreSQL 16.15 restore failed
on `SET transaction_timeout = 0`; this is why matching client/server majors is a
hard prerequisite, not a recommendation.

KremHub currently has no decryptable application-level ciphertext or separate
encryption-key backup. Console and registry passwords are one-way bcrypt hashes;
the drill verifies authentication against the restored hash. Webhook signing
secrets and the generated session JWT secret are stored as plaintext database
values and are therefore carried inside `console.pgdump` (or
`console.mysql.jsonl`). Protect backup media
as production secret material. Adding application-level encryption at rest and
an independently backed-up key lifecycle remains separate security work.

## Webhooks

```text
GET|POST   /api/webhooks
PUT|DELETE /api/webhooks/{id}
POST       /api/webhooks/{id}/rotate
GET        /api/webhooks/{id}/deliveries?limit=50&cursor=...
```

Subscriptions support `push`, `delete`, `retention`, `gc`, and `scan`.
Requests carry `X-Kremhub-Event` and
`X-Kremhub-Signature: sha256=<hex HMAC-SHA256 of exact body>`. The same values
are also sent as `X-Dotgan-Event` and `X-Dotgan-Signature`, the names used before the
project was renamed. The signing secret
is shown only on endpoint creation or rotation. Delivery timeout is bounded to
1–30 seconds; redirects are rejected and failures use bounded exponential
retry. DNS is checked again at connect time. Loopback, private, link-local,
non-public, and carrier-grade NAT targets are denied unless an operator
explicitly sets `allowPrivate:true`.

## Trivy scanning and SBOM

Scanning is optional and never blocks a push. Configure an operator-installed
binary with `KREMHUB_TRIVY_PATH` and the registry `host[:port]` (without a scheme
or path) with `KREMHUB_SCAN_REGISTRY`. Both are required, preventing an
unqualified image name from falling through to Docker Hub. KremHub passes its
memory-only system credential through the scanner child environment, never
through arguments or logs. KremHub never downloads a scanner at runtime. Following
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
self-signed deployment, set `KREMHUB_TRIVY_INSECURE=true`; there is no automatic
insecure loopback fallback.

## API compatibility

History APIs use opaque keyset cursors. Mutation APIs emit console audit
records. New migration `0007_registry_operations.sql` is forward-only and runs
unchanged on SQLite and PostgreSQL; all owned tables include non-null
`created_at` and `updated_at` columns.

MySQL cannot run the portable migrations unchanged (TEXT keys, partial
indexes, `TIMESTAMP WITH TIME ZONE`), so `console/store/migrations/mysql`
holds a MySQL form of each one under the same file name, and both record the
same `schema_migration` versions. A new migration needs both files.
`TestMySQLMigrationsMirrorPortableOnes` fails when they drift apart. MySQL
commits each DDL statement on its own, so the runner treats "table, column or
index already exists" as done when it re-runs a migration that was
interrupted.
