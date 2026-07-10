# oidc-logout-hub

> A **hub-and-spoke single-logout (SLO) orchestrator** for OIDC-style ecosystems: when a user logs out of one application, the hub fans the logout out to every other application over an authenticated back channel — so the session dies *everywhere*, not just where the user clicked.

[![CI](https://github.com/gustavoamaral21/oidc-logout-hub/actions/workflows/ci.yml/badge.svg)](https://github.com/gustavoamaral21/oidc-logout-hub/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![Dependencies](https://img.shields.io/badge/deps-standard%20library%20only-brightgreen)
![License](https://img.shields.io/badge/license-MIT-blue)

## Why this exists

Single sign-**on** is easy; single sign-**out** is where real deployments break. An identity provider's native back-channel logout is fragile across heterogeneous apps: some never receive the callback, others keep a live local session long after the IdP session is gone. The result is the classic bug — *"I logged out, but I'm still logged in over there."*

`oidc-logout-hub` fixes that with **defence in depth**:

1. **Push** — a central hub actively notifies every app (fan-out) over a signed back channel.
2. **Pull** — the hub also records revoked subjects, so an app that missed the push can *ask* the hub `is this subject revoked?` and self-terminate.

## Architecture

```mermaid
flowchart LR
    U([User logs out of App A]) --> A[App A]
    A -->|POST /v1/logout {subject}| H{{logout hub}}
    H -->|records revocation| R[(revocation store<br/>TTL)]
    H -->|signed back-channel<br/>fan-out| B[App B]
    H -->|signed back-channel<br/>fan-out| C[App C]
    B -. GET /v1/revoked?subject .-> H
    C -. GET /v1/revoked?subject .-> H
```

- **Push** is concurrent: one slow or failing spoke never blocks the others, and the hub returns a per-spoke result.
- Every hub→spoke call is signed with **HMAC-SHA256** over the body (`X-Logout-Signature`), so a spoke only acts on requests that genuinely came from the hub.

## API

| Method & path | Purpose |
|---------------|---------|
| `POST /v1/logout` | `{"subject":"alice","reason":"user_request"}` → revokes and fans out; returns per-spoke results |
| `GET /v1/revoked?subject=alice` | pull model: `{"revoked": true\|false}` |
| `GET /healthz` | liveness |

Each spoke exposes a `POST /backchannel-logout` endpoint that verifies the signature and kills the local session.

## Run the demo (Docker Compose)

Spins up the hub + two demo apps, logs a user into both, triggers **one** logout, and shows both sessions dropping:

```bash
make demo
```

Expected tail of the output:

```
== sessions BEFORE logout ==
{"app":"app-a","subject":"alice","active":true}
{"app":"app-b","subject":"alice","active":true}
== trigger single logout via the hub ==
{"subject":"alice","results":[{"spoke":"app-a","ok":true,"status":204},{"spoke":"app-b","ok":true,"status":204}]}
== sessions AFTER logout (both should be active:false) ==
{"app":"app-a","subject":"alice","active":false}
{"app":"app-b","subject":"alice","active":false}
```

## Run it by hand

```bash
# 1. build
make build

# 2. start two demo apps (spokes)
APP_NAME=app-a APP_ADDR=:9001 APP_SECRET=s3cret ./bin/app &
APP_NAME=app-b APP_ADDR=:9002 APP_SECRET=s3cret ./bin/app &

# 3. start the hub pointing at them
HUB_SECRET=s3cret \
HUB_SPOKES="app-a=http://localhost:9001/backchannel-logout,app-b=http://localhost:9002/backchannel-logout" \
./bin/hub &

# 4. log in, then log out once through the hub
curl -X POST "http://localhost:9001/login?subject=alice"
curl -X POST "http://localhost:9002/login?subject=alice"
curl -X POST "http://localhost:8080/v1/logout" -H 'Content-Type: application/json' -d '{"subject":"alice"}'
curl "http://localhost:9001/session?subject=alice"   # -> active:false
curl "http://localhost:9002/session?subject=alice"   # -> active:false
```

## Tests

```bash
go test ./...                 # unit + fan-out integration tests
go test -race -cover ./...    # race detector + coverage
```

> On Windows with **Smart App Control**/WDAC enabled, the OS may block Go's unsigned temporary test binaries (`-race`/`-cover`). It's a machine policy, not a code issue — run them in Linux instead: `docker run --rm -v "${PWD}:/src" -w /src golang:1.26 go test -race -cover ./...` (or `pwsh ./scripts/test.ps1`). CI runs the full `-race` suite on Linux.

## Project layout

```
oidc-logout-hub/
├─ cmd/hub/            # the orchestrator (HTTP API + fan-out)
├─ examples/app/       # a demo spoke app (in-memory sessions)
├─ internal/
│  ├─ hub/             # fan-out engine + HTTP handlers (tested)
│  ├─ signer/          # HMAC-SHA256 request signing (100% covered)
│  └─ store/           # TTL revocation store (100% covered)
├─ deploy/docker-compose.yml   # end-to-end demo
├─ Dockerfile · Makefile · .github/workflows/ci.yml
└─ README.md · LICENSE
```

## Design notes

- **Zero dependencies** — standard library only (`net/http`, `crypto/hmac`, `sync`, `context`).
- **Concurrent, isolated fan-out** with a per-spoke timeout; failures are reported, never fatal.
- **Signed back channel** (HMAC, constant-time compare) so spokes don't trust the network.
- **Push + pull** — revocation store with TTL backs up any missed push.
- Pluggable revocation store (`internal/store`) — swap the in-memory implementation for Redis/Postgres to scale horizontally.

## Scope & production notes

This is a focused reference implementation. For production you would typically add: authentication on the inbound `POST /v1/logout` (e.g. signed by the triggering app or the IdP), retries/backoff and a dead-letter path for spokes that are down, a shared revocation store (Redis) across hub replicas, and OIDC back-channel-logout token parsing if you drive it directly from the IdP.

## License

[MIT](LICENSE) © Gustavo Amaral Guimarães
