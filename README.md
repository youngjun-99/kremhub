# KremHub · 크렘허브

> *KremHub* = [Kremer](https://kremer.im) + hub. A self-hosted Docker registry with its console built in.
> 콘솔이 내장된 셀프호스팅 Docker 레지스트리. 예전 이름은 Dotgan입니다.

```bash
docker run -d -p 5000:5000 -p 5001:5001 -v kremhub:/var/lib/registry nyj5979/kremhub
```

<details name="lang" open>
<summary><b>English</b></summary>

A fork of [distribution/distribution](https://github.com/distribution/distribution) v3.1.1
with a **built-in management console** (REST API + React UI) in the same registry binary.

```bash
docker run -d -p 5000:5000 -p 5001:5001 -v kremhub:/var/lib/registry nyj5979/kremhub
```

- Issue and revoke `docker login` accounts (secrets) from the console UI — passwords are
  server-generated (32 random bytes, base64url), **shown exactly once**, stored only as bcrypt
- Console login accounts (operators) are fully separate from registry secrets — operator
  passwords are chosen by you, not generated
- **PostgreSQL** or **MySQL 8** when `KREMHUB_DATABASE_URL` is set, automatic **SQLite** fallback otherwise
- Sessions the nginx-proxy-guard way — a JWT carrying only a session id plus a revocable DB
  session row; no HA, so an in-process cache replaces Valkey
- htpasswd auth is **removed** — leftover htpasswd config fails startup with a migration hint
- Path-style names (`alpha/app`, `live/app`) work — the console lists repositories by their
  last push and searches the whole name
- Image retention: cap how many images each repository keeps (global default + per-repo
  override) — the ones pushed longest ago are deleted automatically, `latest` is always kept;
  scheduled garbage collection then frees their layers
- Delete a whole repository from the console: an empty one goes at once, one with images only
  after a warning that they are deleted too
- Immutable-tag rules, storage accounting, queued garbage collection, signed webhooks,
  expiring registry secrets, verified backup/restore, and optional queued Trivy scans


## Layout

```
port 5000 — registry API (http.addr)
└── /v2/*      docker push/pull (upstream, untouched)

port 5001 — admin console (KREMHUB_CONSOLE_ADDR)
├── /api/*     console REST API
├── /healthz   process + DB health
└── /*         console UI (React, go:embed, EN/KO)
```

The two listeners are intentionally separate: expose 5000 to docker clients,
keep 5001 on your internal network (or behind your reverse proxy's auth).

```mermaid
sequenceDiagram
    participant GH as GitHub Actions
    participant R as KremHub (:5000 registry, :5001 console)
    participant DB as postgres | mysql | sqlite
    participant OP as operator browser

    OP->>R: POST /api/auth/login (operator id/pw)
    R->>DB: verify console_user → INSERT console_session
    R-->>OP: Set-Cookie: JWT(sid)
    OP->>R: POST /api/secrets {username, pushScope: selected, pushRepositories: [org/app]}
    R->>DB: INSERT credential + exact repository grants (bcrypt)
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

- Console roles are exactly `Admin` and `Developer`. KremHub intentionally has no Guest
  role and no public self-registration; an Admin creates every operator account.
- Registry auth is a custom `AccessController` (`registry/auth/kremhub`) registered in place
  of htpasswd. Creating/deleting/rotating a secret takes effect **immediately, without a
  restart** — the console flushes the in-process verify cache directly.
- Every secret can pull. Push/delete uses an explicit per-secret mode: `none`, `all`, or
  `selected`. `selected` grants only exact repository names such as `org/team/image` — no
  wildcard or prefix matching. A repository may be granted before its first image exists.
  Changes apply immediately because the console flushes the verify cache. Legacy API clients
  may still send `canPush`; `true` maps to `all` and `false` to `none`. Rotating a secret
  changes only its password and preserves this scope.
- An Admin can register trusted IPs or CIDRs under **Policies → Push without a password**.
  Requests without credentials from those addresses may push and pull every repository;
  delete and catalog listing still need an account. Changes apply immediately, and the
  activity log records the actor as `ip:<address>`. **Behind a reverse proxy, set
  `KREMHUB_TRUSTED_PROXIES`** — see [trusted push addresses](docs/kremhub-operations.md#trusted-push-addresses).
- Console sessions: the JWT (HS256) carries only a session id; the `console_session` row is
  the source of truth. 30-minute sliding idle expiry by default — activity keeps the session alive (30-day absolute cap), adjustable in the console settings page. Changing your password
  revokes every other session. The JWT secret is generated on first boot and persisted in
  the DB — sessions survive restarts.
- The console reads catalogs/tags by calling its own `/v2/` over loopback with a
  memory-only system credential — one auth path, never listed in the UI.

## Running

### docker compose

Minimal setup — single container, SQLite, data in one volume:

```yaml
services:
  kremhub:
    image: nyj5979/kremhub
    restart: unless-stopped
    ports:
      - "5000:5000"   # registry API (docker login/push/pull)
      - "5001:5001"   # console (UI + /api)
    environment:
      KREMHUB_ADMIN_USER: admin
      KREMHUB_ADMIN_PASSWORD: admin   # change it right after first login
    volumes:
      - kremhub:/var/lib/registry
volumes:
  kremhub:
```

```bash
docker compose up -d
open http://localhost:5001        # console (registry API: :5000)
```

The console database defaults to SQLite inside the volume. To use PostgreSQL,
set `KREMHUB_DATABASE_URL` — see [docker-compose.yml](docker-compose.yml) in this
repo for a full example.

### MySQL

A `mysql://` URL runs the console on MySQL 8.0.19 or later (tested on 8.4 LTS
and 9.7). [docker-compose.mysql.yml](docker-compose.mysql.yml) is a complete
setup with `mysql:8.4`:

```bash
ADMIN_PASSWORD=... MYSQL_PASSWORD=... docker compose -f docker-compose.mysql.yml up --build -d
```

```
KREMHUB_DATABASE_URL=mysql://kremhub:secret@db.internal:3306/kremhub?tls=true
```

- The query string takes [go-sql-driver/mysql](https://github.com/go-sql-driver/mysql#parameters)
  options (`tls`, `timeout`, ...) and session variables. KremHub always sets
  `parseTime`, `loc=UTC`, `time_zone`, `sql_mode` (strict, `ANSI_QUOTES`) and
  `clientFoundRows` itself.
- Tables are created on first start, in `utf8mb4_0900_bin` so tags and names
  compare case-sensitively as on PostgreSQL. The user needs `CREATE`, `ALTER`,
  `INDEX`, `REFERENCES`, `DROP` (backup restore) and the usual data privileges.
- Give KremHub a database of its own: `kremhub-backup` dumps every table in it,
  and refuses views, triggers or routines.
- The engine is chosen when you install. Moving an existing install between
  SQLite, PostgreSQL and MySQL is not supported.

### Local development

```bash
# UI (optional — without it the console page shows "not built")
cd console/web && npm ci && npm run build && cd ../..

go build -o bin/registry ./cmd/registry
KREMHUB_SQLITE_PATH=/tmp/console.db \
KREMHUB_ADMIN_USER=admin KREMHUB_ADMIN_PASSWORD=admin1234 \
  ./bin/registry serve cmd/registry/config-dev.yml
```

For UI work run `cd console/web && npm run dev` — vite proxies `/api` to `:5001` and `/v2` to `:5000`.

## Environment variables

| Variable | Description | Default |
|---|---|---|
| `KREMHUB_DATABASE_URL` | database server URL: `mysql://…` selects MySQL, anything else PostgreSQL | (unset → sqlite) |
| `KREMHUB_SQLITE_PATH` | sqlite fallback path | `/var/lib/registry/console.db` |
| `KREMHUB_ADMIN_USER` | initial console admin id (first boot only) | `admin` |
| `KREMHUB_ADMIN_PASSWORD` | initial admin password. If unset, the account starts as `admin/admin` and the console **forces a password change on first login** | `admin` |
| `KREMHUB_JWT_SECRET` | console session JWT signing key | (generated, kept in DB) |
| `KREMHUB_CONSOLE_ADDR` | console listen address | `:5001` |
| `KREMHUB_REGISTRY_HOST` | registry address the console shows in `docker login`/`pull` snippets and copied image references; set it when clients reach the registry through another host or port (reverse proxy) | the console's hostname + the registry listen port |
| `KREMHUB_TRUSTED_PROXIES` | comma-separated IPs/CIDRs of reverse proxies whose `X-Forwarded-For` is believed when matching trusted push addresses | (unset → forwarded requests never match) |
| `KREMHUB_CONSOLE_URL` | address people open the console at; required for single sign-on | (unset) |
| `KREMHUB_OIDC_*` | single sign-on, see [Single sign-on](#single-sign-on) | (unset → off) |
| `KREMHUB_GC_CONFIG` | registry YAML passed to queued garbage collection | (GC unavailable) |
| `KREMHUB_TRIVY_PATH` | verified operator-installed Trivy binary | (scanning unavailable) |
| `KREMHUB_SCAN_REGISTRY` | registry host prefix used as the Trivy target | (unset) |
| `KREMHUB_TRIVY_INSECURE` | explicitly allow Trivy to use an untrusted registry TLS certificate | `false` |

The `REGISTRY_*` prefix is consumed by the upstream configuration parser, hence `KREMHUB_*`.

See [registry operations](docs/kremhub-operations.md) for API routes, safe GC,
backup/restore, webhook signing and SSRF policy, and pinned Trivy guidance.

The auth section of config.yml:

```yaml
auth:
  kremhub:
    realm: kremhub
```

## GitHub Actions

Console → secrets tab → issue a `github-action` account with `pushScope: selected` and the
repository this workflow publishes (for example `whatno/bael-gateway`), then put the revealed
secret into the repo secret `REGISTRY_PASS`. The repository name can be configured before the
first push. The workflow is a plain docker login:

```yaml
- run: echo "${{ secrets.REGISTRY_PASS }}" | \
    docker login ${{ secrets.REGISTRY_HOST }} -u github-action --password-stdin
```

Issue separate `pull`-only accounts for deploy hosts — push/delete attempts get 401.

The API accepts the same explicit scope on create and update:

```json
POST /api/secrets
{"username":"github-action","pushScope":"selected","pushRepositories":["whatno/bael-gateway"]}

PATCH /api/secrets/{id}
{"pushScope":"all","pushRepositories":[]}
```

For `none` and `all`, `pushRepositories` must be empty. For `selected`, it must contain at
least one exact repository name. Duplicate names are normalized away.

## Single sign-on

The console can sign people in through an OpenID Connect provider such as
[authentik](https://goauthentik.io). Password sign-in stays available.

1. In authentik, create an OAuth2/OpenID provider (confidential client, a signing key, the
   `openid` and `profile` scopes) with the strict redirect URI
   `https://<console>/api/auth/oidc/callback`, and an application that uses it.
2. Start KremHub with:

```yaml
KREMHUB_CONSOLE_URL: https://registry-console.example.com
KREMHUB_OIDC_ISSUER: https://auth.example.com/application/o/kremhub/
KREMHUB_OIDC_CLIENT_ID: ...
KREMHUB_OIDC_CLIENT_SECRET: ...
KREMHUB_OIDC_NAME: authentik             # shown on the sign-in button
KREMHUB_OIDC_ADMIN_GROUPS: authentik Admins
KREMHUB_OIDC_DEVELOPER_GROUPS: developers  # both are comma-separated
```

- Someone in one of those groups gets a console account on first sign-in. Its role follows the
  groups on every sign-in, and access ends when no group matches.
- An existing password account is never taken over by a matching username. Its owner signs in
  with the password once and connects under **My account → Single sign-on**. Its role stays
  what the console says.
- Single sign-on is for the console only. `docker login` keeps using registry secrets.

## Upgrading from Dotgan

KremHub is the new name of Dotgan. An existing install keeps working after you change the
image to `nyj5979/kremhub`:

| Old name | After the rename |
|---|---|
| `DOTGAN_*` environment variables | still read when the `KREMHUB_*` one is not set; a warning is logged at startup |
| `auth: dotgan:` and the `dotgan-quota` middleware | still accepted |
| `dotgan-backup` and MySQL backups made with it | the command is a link to `kremhub-backup`; old backups restore |
| `X-Dotgan-Event`, `X-Dotgan-Signature` webhook headers | still sent next to `X-Kremhub-*` |

- **Do not rename the volume, database or database user.** The compose files in this repo
  now use `kremhub` for all three; an existing stack must keep its old values, or it starts empty.
- Operators sign in once more, because the session cookie has a new name. Registry secrets,
  robots and trusted addresses are unchanged.

## Migrating from htpasswd

1. Change `auth: htpasswd:` to `auth: kremhub:` in your config (see above)
2. Re-issue accounts in the console — htpasswd passwords are not imported
3. Swap the secrets on CI / deploy hosts

Startup fails with a hint while `auth: htpasswd:` remains.

## Tracking upstream

The module path (`github.com/distribution/distribution/v3`) is kept as-is. Our changes are
isolated in new directories (`console/`, `registry/auth/kremhub/`); upstream edits are limited
to `cmd/registry/main.go` (blank import), `Dockerfile` (web stage), `cmd/registry/config-*.yml`,
and the removal of `registry/auth/htpasswd/`.

```bash
git fetch upstream --tags
git merge v3.2.0 --allow-unrelated-histories   # history is squashed; conflicts limited to the files above
go mod vendor
go test ./console/... ./registry/auth/kremhub/
```

## Code layout (new code)

```
console/
├── mount.go              # registry.RegisterHandler — routes /api, /healthz, UI
├── bootstrap.go          # first-boot admin creation
├── store/                # postgres | mysql | sqlite (modernc, CGO-free) + embedded migrations
├── session/              # JWT + console_session + in-process cache
├── api/                  # secrets / users / sessions / repositories handlers
└── web/                  # React 19 + TS + Vite + Tailwind, go:embed all:dist, EN/KO
registry/auth/kremhub/
├── access.go             # AccessController — Basic → DB verify → pull/push decision
└── cache.go              # verify cache (TTL 5m) + Invalidate + system credential
```

## Tests

```bash
go test ./console/... ./registry/auth/kremhub/
```

- auth: `none`/`all`/exact selected-repository push decisions, disabled accounts,
  cache invalidation, cross-repository mounts, system credential
- store: sqlite migrations/CRUD/session lifecycle (postgres is covered by the same portable
  SQL plus a rebind test). With `KREMHUB_TEST_MYSQL_ADMIN_URL` set, the whole store suite
  and the backup round trip run against fresh MySQL databases on that server:

  ```bash
  docker run -d --name kremhub-mysql -e MYSQL_ROOT_PASSWORD=root -p 3306:3306 mysql:8.4
  KREMHUB_TEST_MYSQL_ADMIN_URL=mysql://root:root@127.0.0.1:3306/mysql \
    go test ./console/store/ ./cmd/kremhub-backup/
  ```
- session: expiry, revocation, other-session invalidation on password change, JWT secret
  persistence across restarts

E2E via docker compose: issue a secret → `docker login`/push → check the UI → delete the
secret → immediate 401.

## License

Apache-2.0, same as upstream. See [LICENSE](LICENSE).

</details>

<details name="lang">
<summary><b>한국어</b></summary>

[distribution/distribution](https://github.com/distribution/distribution) v3.1.1 포크.
registry 바이너리 하나에 **관리 콘솔(REST API + React UI)** 을 내장했다.

```bash
docker run -d -p 5000:5000 -p 5001:5001 -v kremhub:/var/lib/registry nyj5979/kremhub
```

- `docker login` 계정(secret)을 콘솔 UI에서 발급/폐기 — 비밀번호는 서버가 생성(base64url 32바이트), **생성 시 1회만 노출**, DB에는 bcrypt 해시만 저장
- 콘솔 로그인 계정(operator)은 registry secret과 **완전 분리** — 비밀번호는 직접 지정
- DB는 **postgres** 또는 **MySQL 8** (`KREMHUB_DATABASE_URL`), 없으면 **sqlite** 자동 폴백
- 로그인 유지는 nginx-proxy-guard 방식 — JWT + 폐기 가능한 DB 세션 레코드, HA가 없으므로 Valkey 대신 인프로세스 캐시
- htpasswd 인증은 **제거(deprecated)** — 설정에 남아 있으면 마이그레이션 안내와 함께 기동 실패
- 경로형 이름(`alpha/app`, `live/app`) 지원 — 콘솔은 저장소를 마지막 push 순으로 보여 주고 전체 이름으로 검색
- 이미지 보관 한도: 레포당 최대 이미지 수 지정(전역 기본값 + 레포별 오버라이드) — 초과 시
  push한 지 오래된 이미지부터 자동 삭제, `latest`가 가리키는 이미지는 항상 유지. 레이어는 예약된 GC가 정리
- 저장소째 삭제: 비어 있으면 바로 삭제, 이미지가 있으면 함께 지워진다는 경고를 확인한 뒤 삭제


## 구조

```
포트 5000 — registry API (http.addr)
└── /v2/*      docker push/pull (upstream 그대로)

포트 5001 — 관리 콘솔 (KREMHUB_CONSOLE_ADDR)
├── /api/*     콘솔 REST API
├── /healthz   프로세스 + DB 헬스체크
└── /*         콘솔 UI (React, go:embed, EN/KO)
```

두 리스너는 의도적으로 분리되어 있다: 5000은 docker 클라이언트에 열고,
5001은 내부망(또는 리버스프록시 인증 뒤)에만 노출한다.

```mermaid
sequenceDiagram
    participant GH as GitHub Actions
    participant R as KremHub (:5000 registry, :5001 console)
    participant DB as postgres | mysql | sqlite
    participant OP as 운영자 브라우저

    OP->>R: POST /api/auth/login (operator id/pw)
    R->>DB: console_user 검증 → console_session INSERT
    R-->>OP: Set-Cookie: JWT(sid)
    OP->>R: POST /api/secrets {username, pushScope: selected, pushRepositories: [org/app]}
    R->>DB: credential + 정확한 repository 권한 INSERT (bcrypt)
    R-->>OP: plaintext secret (이때 한 번만)

    GH->>R: docker login / push (Basic github-action:secret)
    R->>DB: registry_credential 조회 (+검증 캐시, TTL 5m)
    R-->>GH: 200 / push 진행
```

### 인증 모델

| 계정 | 저장 | 비밀번호 | 용도 |
|---|---|---|---|
| registry secret | `registry_credential` | 서버 생성, 1회 노출, bcrypt | `docker login` (CI·배포 호스트) |
| 콘솔 operator | `console_user` | 운영자가 직접 지정, bcrypt | 콘솔 UI 로그인 |

- 콘솔 역할은 `Admin`, `Developer` 두 개뿐이다. Guest 역할과 공개 가입은 의도적으로
  제공하지 않으며, 모든 운영자 계정은 Admin이 생성한다.
- registry 인증은 커스텀 `AccessController`(`registry/auth/kremhub`)가 처리한다.
  htpasswd 자리에 등록되며, 계정 생성/삭제/rotate가 **재시작 없이 즉시 반영**된다
  (콘솔이 같은 프로세스의 검증 캐시를 직접 비운다).
- 모든 시크릿은 pull 가능하다. Push/delete 권한은 시크릿별로 `none`, `all`, `selected`
  중 하나이며, `selected`는 `org/team/image`처럼 지정한 repository 이름과 정확히 일치할
  때만 허용한다. 와일드카드나 접두사 매칭은 없다. 아직 이미지가 한 번도 push되지 않은
  미래 repository 이름도 미리 등록할 수 있다. 변경은 검증 캐시를 비워 **즉시 반영**된다.
  기존 API의 `canPush`도 호환하며 `true`는 `all`, `false`는 `none`으로 해석한다. Secret
  rotate는 비밀번호만 바꾸고 repository 권한은 그대로 유지한다.
- Admin은 **정책 → 비밀번호 없이 푸시**에서 신뢰할 IP나 CIDR을 등록할 수 있다. 등록한
  주소에서 인증 정보 없이 온 요청은 모든 저장소에 push와 pull을 할 수 있고, 삭제와 카탈로그
  조회에는 계속 계정이 필요하다. 변경은 즉시 반영되며 활동 로그에는 `ip:<주소>`로 남는다.
  **리버스 프록시 뒤라면 `KREMHUB_TRUSTED_PROXIES`를 지정해야 한다** —
  [운영 문서](docs/kremhub-operations.md#trusted-push-addresses) 참고.
- 콘솔 세션: JWT(HS256)는 세션 id만 담고, 진실은 `console_session` 행.
  유휴 30분 슬라이딩(기본값) — 활동 중이면 계속 연장 (절대 상한 30일). 콘솔 설정 페이지에서 조정 가능. 비밀번호 변경 시 본인 외 세션 전부 폐기.
  JWT 시크릿은 미설정 시 최초 기동에 생성해 DB(`console_setting`)에 보관 — 재시작에도 세션 유지.
- 콘솔이 카탈로그/태그를 읽을 때는 프로세스 메모리에만 존재하는 시스템 credential로
  루프백 `/v2/`를 호출한다 — 인증 경로가 하나로 유지되고 UI에 노출되지 않는다.

## 실행

### docker compose

최소 구성 — 컨테이너 하나, SQLite, 볼륨 하나:

```yaml
services:
  kremhub:
    image: nyj5979/kremhub
    restart: unless-stopped
    ports:
      - "5000:5000"   # registry API (docker login/push/pull)
      - "5001:5001"   # 콘솔 (UI + /api)
    environment:
      KREMHUB_ADMIN_USER: admin
      KREMHUB_ADMIN_PASSWORD: admin   # 첫 로그인 직후 변경 권장
    volumes:
      - kremhub:/var/lib/registry
volumes:
  kremhub:
```

```bash
docker compose up -d
open http://localhost:5001        # 콘솔 (registry API: :5000)
```

콘솔 DB는 기본적으로 볼륨 안 SQLite. postgres를 쓰려면 `KREMHUB_DATABASE_URL`을
설정한다 — 전체 예시는 이 레포의 [docker-compose.yml](docker-compose.yml) 참고.

### MySQL

`mysql://` URL을 주면 콘솔이 MySQL 8.0.19 이상에서 동작한다 (8.4 LTS, 9.7에서 테스트).
[docker-compose.mysql.yml](docker-compose.mysql.yml)이 `mysql:8.4`까지 포함한 전체 구성이다:

```bash
ADMIN_PASSWORD=... MYSQL_PASSWORD=... docker compose -f docker-compose.mysql.yml up --build -d
```

```
KREMHUB_DATABASE_URL=mysql://kremhub:secret@db.internal:3306/kremhub?tls=true
```

- 쿼리스트링에는 [go-sql-driver/mysql](https://github.com/go-sql-driver/mysql#parameters)
  옵션(`tls`, `timeout` 등)과 세션 변수를 넣을 수 있다. `parseTime`, `loc=UTC`,
  `time_zone`, `sql_mode`(strict, `ANSI_QUOTES`), `clientFoundRows`는 kremhub이 항상 직접 설정한다.
- 테이블은 첫 기동 때 `utf8mb4_0900_bin`으로 만들어진다. 태그·이름 비교가 postgres처럼
  대소문자를 구분한다. 계정에는 `CREATE`, `ALTER`, `INDEX`, `REFERENCES`, `DROP`(백업 복원)과
  일반 데이터 권한이 필요하다.
- kremhub 전용 database를 쓴다: `kremhub-backup`은 그 안의 모든 테이블을 덤프하고,
  view·trigger·routine이 있으면 거부한다.
- DB 엔진은 설치할 때 정한다. 운영 중인 설치를 SQLite·PostgreSQL·MySQL 사이에서 옮기는 것은
  지원하지 않는다.

### 로컬 개발

```bash
# UI (선택 — 없으면 콘솔 화면만 "not built")
cd console/web && npm ci && npm run build && cd ../..

go build -o bin/registry ./cmd/registry
KREMHUB_SQLITE_PATH=/tmp/console.db \
KREMHUB_ADMIN_USER=admin KREMHUB_ADMIN_PASSWORD=admin1234 \
  ./bin/registry serve cmd/registry/config-dev.yml
```

UI 개발은 `cd console/web && npm run dev` — vite가 `/api`는 `:5001`로, `/v2`는 `:5000`으로 프록시한다.

## 환경변수

| 변수 | 설명 | 기본값 |
|---|---|---|
| `KREMHUB_DATABASE_URL` | DB 서버 접속 URL. `mysql://…`이면 MySQL, 그 외는 postgres | (없음 → sqlite) |
| `KREMHUB_SQLITE_PATH` | sqlite 폴백 파일 경로 | `/var/lib/registry/console.db` |
| `KREMHUB_ADMIN_USER` | 최초 기동 시 생성할 콘솔 관리자 id | `admin` |
| `KREMHUB_ADMIN_PASSWORD` | 초기 관리자 비밀번호. 미설정 시 `admin/admin`으로 시작하고 **첫 로그인 때 비밀번호 변경을 강제** | `admin` |
| `KREMHUB_JWT_SECRET` | 콘솔 세션 JWT 서명키 | (생성 후 DB 보관) |
| `KREMHUB_CONSOLE_ADDR` | 콘솔 리슨 주소 | `:5001` |
| `KREMHUB_REGISTRY_HOST` | 콘솔의 `docker login`/`pull` 예시와 복사되는 이미지 주소에 쓰는 레지스트리 주소. 리버스 프록시처럼 클라이언트가 다른 호스트·포트로 접속할 때 지정 | 콘솔 호스트명 + 레지스트리 리슨 포트 |
| `KREMHUB_CONSOLE_URL` | 사람들이 콘솔을 여는 주소. 통합 로그인에 필요 | (없음) |
| `KREMHUB_OIDC_*` | 통합 로그인. [통합 로그인](#통합-로그인) 참고 | (없음 → 꺼짐) |
| `KREMHUB_TRUSTED_PROXIES` | 비밀번호 없이 푸시할 IP를 판별할 때 `X-Forwarded-For`를 믿을 리버스 프록시의 IP/CIDR (쉼표로 구분) | (없음 → 프록시를 거친 요청은 허용되지 않음) |

`REGISTRY_*` 접두사는 upstream 설정 파서가 소비하므로 콘솔 변수는 `KREMHUB_*`를 쓴다.

config.yml의 auth 섹션:

```yaml
auth:
  kremhub:
    realm: kremhub
```

## GitHub Actions 연동

콘솔 → secrets 탭 → `github-action` 계정을 `selected` 모드로 발급하고 이 워크플로가
업로드할 repository(예: `whatno/bael-gateway`)만 지정한다. repository는 첫 push 전에도
미리 등록할 수 있다. 노출된 secret을 레포 시크릿 `REGISTRY_PASS`에 넣는다. 워크플로는
평범한 docker login:

```yaml
- run: echo "${{ secrets.REGISTRY_PASS }}" | \
    docker login ${{ secrets.REGISTRY_HOST }} -u github-action --password-stdin
```

기존 `bael-gateway` CI(`REGISTRY_HOST`/`REGISTRY_USER`/`REGISTRY_PASS`)는 수정 없이 호환된다.

배포 서버에는 `pull` 전용 계정을 따로 발급한다 — push/delete 시도는 401.

생성·수정 API도 같은 명시적 권한 형식을 사용한다:

```json
POST /api/secrets
{"username":"github-action","pushScope":"selected","pushRepositories":["whatno/bael-gateway"]}

PATCH /api/secrets/{id}
{"pushScope":"all","pushRepositories":[]}
```

`none`과 `all`에서는 `pushRepositories`가 비어 있어야 한다. `selected`에서는 정확한
repository 이름이 하나 이상 필요하며 중복 이름은 정규화 과정에서 제거된다.

## 통합 로그인

[authentik](https://goauthentik.io) 같은 OpenID Connect 서비스로 콘솔에 로그인할 수 있다.
비밀번호 로그인도 그대로 쓸 수 있다.

1. authentik에서 OAuth2/OpenID 프로바이더(confidential, 서명 키 지정, `openid`·`profile` 스코프)를
   만들고 리디렉션 URI를 strict로 `https://<콘솔>/api/auth/oidc/callback`에 맞춘 뒤 애플리케이션에 연결한다.
2. 다음 환경변수를 넣고 기동한다.

```yaml
KREMHUB_CONSOLE_URL: https://registry-console.example.com
KREMHUB_OIDC_ISSUER: https://auth.example.com/application/o/kremhub/
KREMHUB_OIDC_CLIENT_ID: ...
KREMHUB_OIDC_CLIENT_SECRET: ...
KREMHUB_OIDC_NAME: authentik             # 로그인 버튼에 표시
KREMHUB_OIDC_ADMIN_GROUPS: authentik Admins
KREMHUB_OIDC_DEVELOPER_GROUPS: developers  # 둘 다 쉼표로 구분
```

- 위 그룹에 속한 사람은 처음 로그인할 때 콘솔 계정이 생긴다. 역할은 로그인할 때마다 그룹을 따르고,
  해당하는 그룹이 없어지면 접근이 끊긴다.
- 아이디가 같다고 기존 비밀번호 계정을 넘겨주지 않는다. 비밀번호로 한 번 로그인한 뒤
  **내 계정 → 통합 로그인**에서 연결한다. 이 계정의 역할은 콘솔에서 정한 그대로다.
- 통합 로그인은 콘솔에만 적용된다. `docker login`은 계속 레지스트리 시크릿을 쓴다.

## Dotgan에서 업그레이드

KremHub는 Dotgan의 새 이름이다. 이미지를 `nyj5979/kremhub`로 바꾸면 기존 설치가 그대로 동작한다.

| 이전 이름 | 변경 후 |
|---|---|
| `DOTGAN_*` 환경변수 | `KREMHUB_*`가 없으면 계속 읽는다. 기동 시 경고 로그가 남는다 |
| `auth: dotgan:`, `dotgan-quota` 미들웨어 | 계속 허용 |
| `dotgan-backup`과 그것으로 만든 MySQL 백업 | 명령은 `kremhub-backup` 링크이고, 이전 백업도 복원된다 |
| 웹훅 헤더 `X-Dotgan-Event`, `X-Dotgan-Signature` | `X-Kremhub-*`와 함께 계속 전송 |

- **볼륨, DB, DB 사용자 이름은 바꾸지 않는다.** 이 저장소의 compose 파일은 셋 다 `kremhub`로
  바뀌었으므로, 기존 스택은 이전 값을 유지해야 한다. 바꾸면 빈 상태로 시작한다.
- 세션 쿠키 이름이 바뀌어 운영자는 한 번 다시 로그인한다. 레지스트리 시크릿, 로봇, 신뢰 IP는 그대로다.

## htpasswd에서 마이그레이션

1. 기존 config의 `auth: htpasswd:` → `auth: kremhub:` (위 참고)
2. 기동 후 콘솔에서 계정 재발급 — htpasswd의 비밀번호는 가져올 수 없다 (같은 bcrypt라도 정책상 재발급)
3. CI/배포 호스트의 secret 교체

`auth: htpasswd:`가 남아 있으면 안내 메시지와 함께 기동이 실패한다.

## upstream 추종

모듈 경로(`github.com/distribution/distribution/v3`)는 그대로 유지한다. 우리 변경은
신규 디렉토리(`console/`, `registry/auth/kremhub/`)에 격리되어 있고, upstream 파일 수정은
`cmd/registry/main.go`(blank import), `Dockerfile`(web 스테이지), `cmd/registry/config-*.yml`,
`registry/auth/htpasswd/` 삭제뿐이다.

```bash
git fetch upstream --tags
git merge v3.2.0 --allow-unrelated-histories   # 히스토리를 squash했으므로. 충돌 지점은 위 파일들 정도
go mod vendor            # vendor 동기화
go test ./console/... ./registry/auth/kremhub/
```

## 구조 (신규 코드)

```
console/
├── mount.go              # registry.RegisterHandler — /api, /healthz, UI 라우팅
├── bootstrap.go          # 최초 기동 시 관리자 생성
├── store/                # postgres | mysql | sqlite (modernc, CGO-free) + embed 마이그레이션
├── session/              # JWT + console_session + 인프로세스 캐시
├── api/                  # secrets / users / sessions / repositories 핸들러
└── web/                  # React 19 + TS + Vite + Tailwind, go:embed all:dist
registry/auth/kremhub/
├── access.go             # AccessController — Basic → DB 검증 → pull/push 판정
└── cache.go              # 검증 캐시(TTL 5m) + Invalidate + 시스템 credential
```

## 테스트

```bash
go test ./console/... ./registry/auth/kremhub/
```

- auth: `none`/`all`/선택 repository 정확 일치 push 판정, 비활성 계정 거부,
  캐시 무효화, repository 간 blob mount, 시스템 credential
- store: sqlite 마이그레이션·CRUD·세션 라이프사이클 (postgres는 동일한 포터블 SQL + rebind 테스트로 커버).
  `KREMHUB_TEST_MYSQL_ADMIN_URL`을 주면 store 전체 테스트와 백업 왕복 테스트가 그 서버의 새 MySQL
  database에서 돈다:

  ```bash
  docker run -d --name kremhub-mysql -e MYSQL_ROOT_PASSWORD=root -p 3306:3306 mysql:8.4
  KREMHUB_TEST_MYSQL_ADMIN_URL=mysql://root:root@127.0.0.1:3306/mysql \
    go test ./console/store/ ./cmd/kremhub-backup/
  ```
- session: 만료·폐기·비밀번호 변경 시 타 세션 무효화, JWT 시크릿 재기동 유지

E2E는 docker compose로: secret 발급 → `docker login`/push → UI 확인 → secret 삭제 → 즉시 401.

</details>
