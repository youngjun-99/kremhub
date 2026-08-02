# dotgan · 돗간

> 돗간 = docker의 '돗' + 조선시대 곳간(庫間). 컨테이너 이미지를 쌓아두는 곳.

[distribution/distribution](https://github.com/distribution/distribution) v3.1.1 포크.
registry 바이너리 하나에 **관리 콘솔(REST API + React UI)** 을 내장했다.

```bash
docker run -d -p 5000:5000 -p 5001:5001 -v dotgan:/var/lib/registry nyj5979/dotgan
```

- `docker login` 계정(secret)을 콘솔 UI에서 발급/폐기 — 비밀번호는 서버가 생성(base64url 32바이트), **생성 시 1회만 노출**, DB에는 bcrypt 해시만 저장
- 콘솔 로그인 계정(operator)은 registry secret과 **완전 분리** — 비밀번호는 직접 지정
- DB는 **postgres** (`DOTGAN_DATABASE_URL`), 없으면 **sqlite** 자동 폴백
- 로그인 유지는 nginx-proxy-guard 방식 — JWT + 폐기 가능한 DB 세션 레코드, HA가 없으므로 Valkey 대신 인프로세스 캐시
- htpasswd 인증은 **제거(deprecated)** — 설정에 남아 있으면 마이그레이션 안내와 함께 기동 실패

**English** → [README.md](README.md) · 원본(upstream) README → [README.upstream.md](README.upstream.md)

## 구조

```
포트 5000 — registry API (http.addr)
└── /v2/*      docker push/pull (upstream 그대로)

포트 5001 — 관리 콘솔 (DOTGAN_CONSOLE_ADDR)
├── /api/*     콘솔 REST API
├── /healthz   프로세스 + DB 헬스체크
└── /*         콘솔 UI (React, go:embed, EN/KO)
```

두 리스너는 의도적으로 분리되어 있다: 5000은 docker 클라이언트에 열고,
5001은 내부망(또는 리버스프록시 인증 뒤)에만 노출한다.

```mermaid
sequenceDiagram
    participant GH as GitHub Actions
    participant R as dotgan (:5000 registry, :5001 console)
    participant DB as postgres | sqlite
    participant OP as 운영자 브라우저

    OP->>R: POST /api/auth/login (operator id/pw)
    R->>DB: console_user 검증 → console_session INSERT
    R-->>OP: Set-Cookie: JWT(sid)
    OP->>R: POST /api/secrets {username: github-action, canPush: true}
    R->>DB: registry_credential INSERT (bcrypt)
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

- registry 인증은 커스텀 `AccessController`(`registry/auth/dotgan`)가 처리한다.
  htpasswd 자리에 등록되며, 계정 생성/삭제/rotate가 **재시작 없이 즉시 반영**된다
  (콘솔이 같은 프로세스의 검증 캐시를 직접 비운다).
- 권한은 계정별 전역 `pull` / `pull+push`. push/delete는 `canPush` 계정만.
  (스키마의 `scope` 컬럼은 repo별 확장용 자리 — 현재 미사용)
- 콘솔 세션: JWT(HS256)는 세션 id만 담고, 진실은 `console_session` 행.
  idle 7일 슬라이딩 + 절대 30일. 비밀번호 변경 시 본인 외 세션 전부 폐기.
  JWT 시크릿은 미설정 시 최초 기동에 생성해 DB(`console_setting`)에 보관 — 재시작에도 세션 유지.
- 콘솔이 카탈로그/태그를 읽을 때는 프로세스 메모리에만 존재하는 시스템 credential로
  루프백 `/v2/`를 호출한다 — 인증 경로가 하나로 유지되고 UI에 노출되지 않는다.

## 실행

### docker compose (postgres)

```bash
ADMIN_PASSWORD=<콘솔 관리자 비밀번호> docker compose up --build -d
open http://localhost:5001        # 콘솔 (registry API: :5000)
```

compose에서 `postgres` 서비스와 `DOTGAN_DATABASE_URL`을 지우면
`/var/lib/registry/console.db` (sqlite)로 자동 폴백된다.

### 로컬 개발

```bash
# UI (선택 — 없으면 콘솔 화면만 "not built")
cd console/web && npm ci && npm run build && cd ../..

go build -o bin/registry ./cmd/registry
DOTGAN_SQLITE_PATH=/tmp/console.db \
DOTGAN_ADMIN_USER=admin DOTGAN_ADMIN_PASSWORD=admin1234 \
  ./bin/registry serve cmd/registry/config-dev.yml
```

UI 개발은 `cd console/web && npm run dev` — vite가 `/api`는 `:5001`로, `/v2`는 `:5000`으로 프록시한다.

## 환경변수

| 변수 | 설명 | 기본값 |
|---|---|---|
| `DOTGAN_DATABASE_URL` | postgres 접속 URL. 설정 시 postgres 사용 | (없음 → sqlite) |
| `DOTGAN_SQLITE_PATH` | sqlite 폴백 파일 경로 | `/var/lib/registry/console.db` |
| `DOTGAN_ADMIN_USER` | 최초 기동 시 생성할 콘솔 관리자 id | `admin` |
| `DOTGAN_ADMIN_PASSWORD` | 관리자 비밀번호. 미설정 시 임시 비밀번호를 생성해 **로그에 1회 출력** | (생성) |
| `DOTGAN_JWT_SECRET` | 콘솔 세션 JWT 서명키 | (생성 후 DB 보관) |
| `DOTGAN_CONSOLE_ADDR` | 콘솔 리슨 주소 | `:5001` |
| `DOTGAN_REGISTRY_HOST` | docker login 스니펫용 registry 외부 주소 — 외부 공개 포트가 리슨 포트와 다를 때만 필요 | `<콘솔 호스트명>:<registry 포트>` |

`REGISTRY_*` 접두사는 upstream 설정 파서가 소비하므로 콘솔 변수는 `DOTGAN_*`를 쓴다.

config.yml의 auth 섹션:

```yaml
auth:
  dotgan:
    realm: dotgan
```

## GitHub Actions 연동

콘솔 → secrets 탭 → `github-action` 계정을 `pull+push`로 발급하고,
노출된 secret을 레포 시크릿 `REGISTRY_PASS`에 넣는다. 워크플로는 평범한 docker login:

```yaml
- run: echo "${{ secrets.REGISTRY_PASS }}" | \
    docker login ${{ secrets.REGISTRY_HOST }} -u github-action --password-stdin
```

기존 `bael-gateway` CI(`REGISTRY_HOST`/`REGISTRY_USER`/`REGISTRY_PASS`)는 수정 없이 호환된다.

배포 서버에는 `pull` 전용 계정을 따로 발급한다 — push/delete 시도는 401.

## htpasswd에서 마이그레이션

1. 기존 config의 `auth: htpasswd:` → `auth: dotgan:` (위 참고)
2. 기동 후 콘솔에서 계정 재발급 — htpasswd의 비밀번호는 가져올 수 없다 (같은 bcrypt라도 정책상 재발급)
3. CI/배포 호스트의 secret 교체

`auth: htpasswd:`가 남아 있으면 안내 메시지와 함께 기동이 실패한다.

## upstream 추종

모듈 경로(`github.com/distribution/distribution/v3`)는 그대로 유지한다. 우리 변경은
신규 디렉토리(`console/`, `registry/auth/dotgan/`)에 격리되어 있고, upstream 파일 수정은
`cmd/registry/main.go`(blank import), `Dockerfile`(web 스테이지), `cmd/registry/config-*.yml`,
`registry/auth/htpasswd/` 삭제뿐이다.

```bash
git fetch upstream --tags
git merge v3.2.0 --allow-unrelated-histories   # 히스토리를 squash했으므로. 충돌 지점은 위 파일들 정도
go mod vendor            # vendor 동기화
go test ./console/... ./registry/auth/dotgan/
```

## 구조 (신규 코드)

```
console/
├── mount.go              # registry.RegisterHandler — /api, /healthz, UI 라우팅
├── bootstrap.go          # 최초 기동 시 관리자 생성
├── store/                # postgres | sqlite (modernc, CGO-free) + embed 마이그레이션
├── session/              # JWT + console_session + 인프로세스 캐시
├── api/                  # secrets / users / sessions / repositories 핸들러
└── web/                  # React 19 + TS + Vite + Tailwind, go:embed all:dist
registry/auth/dotgan/
├── access.go             # AccessController — Basic → DB 검증 → pull/push 판정
└── cache.go              # 검증 캐시(TTL 5m) + Invalidate + 시스템 credential
```

## 테스트

```bash
go test ./console/... ./registry/auth/dotgan/
```

- auth: pull-only push 거부, 비활성 계정 거부, 캐시 히트/무효화, 시스템 credential
- store: sqlite 마이그레이션·CRUD·세션 라이프사이클 (postgres는 동일한 포터블 SQL + rebind 테스트로 커버)
- session: 만료·폐기·비밀번호 변경 시 타 세션 무효화, JWT 시크릿 재기동 유지

E2E는 docker compose로: secret 발급 → `docker login`/push → UI 확인 → secret 삭제 → 즉시 401.
