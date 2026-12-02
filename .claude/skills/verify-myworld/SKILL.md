---
name: verify-myworld
description: Prove a myworld change works the way a user would see it. Starts the whole platform locally (Postgres, Redis, gateway, auth, portfolio, invest, plan), drives real flows through the gateway, and captures screenshots of the web apps as evidence. Use before calling any API, auth, data, or screen change done, and as the exit condition of unattended runs.
---

# verify myworld

Everything here runs on this machine against a local database. It never touches the remote database or production domains, so it is safe in cloud sessions and unattended runs.

## Launch

```bash
npm run stack:up          # bash scripts/dev-stack.sh up [service...]
```

- Starts Postgres on 55432 and Redis on 56379 (local binaries, or Docker when the binaries are missing), creates one database and login per service, starts the five services with local-only settings, applies each service's seed SQL, and waits for `/health`.
- Ready when it prints `✓ 로컬 스택 준비됨`. From empty it takes about 40 seconds.
- Running it again is safe. Services already up are left alone and not rebuilt. To load changed backend code, run `npm run stack:down` and then `npm run stack:up`.
- `bash scripts/dev-stack.sh env <service>` prints the environment for starting one service by hand (for example from an IDE).

## Doctor

```bash
npm run stack:status
```

Every line should read `up` or `healthy`. If a service is down, read its log in `.dev/logs/<service>.log`. A `401` on `/health` means its access policy seed did not apply. Check the `시드 적용` lines in the launch output.

## Drive

| What | Command | Proves |
|---|---|---|
| API flows | `node scripts/e2e-smoke.mjs` | Sign-up, login, 401 without a token, own profile through `X-User-Id`, service membership (403 before joining), portfolio create, list, delete with links, invest dashboard, plan calendar and event range query, logout revoking the token everywhere |
| Screens | `node scripts/e2e-screens.mjs <app> [path]` | The app loads signed in, in light mode, dark mode, and phone width, with no page exceptions and no failed local requests |
| Everything | `npm run verify:e2e` | Launch, the smoke flows, and screens for plan, portfolio, invest |

To drive a new endpoint, add a step to `scripts/e2e-smoke.mjs` next to the closest existing one. Each step gets a fresh user, so steps do not depend on leftover data.

For a manual call, sign in through the gateway and reuse the token.

```bash
curl -s -X POST localhost:8080/api/v1/users -H 'Content-Type: application/json' -d '{"loginId":"me1","password":"Me-test-1!","nickname":"me"}'
TOKEN=$(curl -s -X POST localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' -d '{"loginId":"me1","password":"Me-test-1!"}' | node -pe 'JSON.parse(require("fs").readFileSync(0)).data.accessToken')
curl -s localhost:8080/api/v1/portfolios -H "Authorization: Bearer $TOKEN"
```

Always go through the gateway (8080). It verifies the token and injects `X-User-Id`. Calling a service port directly skips that and behaves differently.

## Evidence

- Smoke runs write every request and response to `.dev/evidence/smoke-<time>.json`.
- Screenshots go to `.dev/evidence/screens/<app>-<light|dark|phone>-<time>.png`.
- Proof standard: exercise the real path a user takes through the gateway, never a test-only endpoint. Show the response body or the screenshot, not "it compiles". For writes, read the data back through the API.
- `⚠ 외부 리소스` warnings list CDN files (web fonts, the Kakao SDK) that a restricted network blocks. They are not failures.

## Cleanup

```bash
npm run stack:down
```

Stops only the processes this stack started, then Redis and Postgres. Data stays in `.dev/pg` for the next launch. Evidence in `.dev/evidence/` is kept. Delete `.dev/` to start from an empty database.

## Feature map

| Feature | User-facing entry | Driven by | End state that proves it |
|---|---|---|---|
| Sign-up and login | auth web (5173) | smoke steps 2–3 | `accessToken` whose subject is the new user |
| Unified logout | any app's logout | smoke last step | the old token gets 401 on every service |
| Service membership | first visit to an app | smoke membership steps | 403 before joining, 200 after |
| Portfolio CRUD with links | portfolio web (5174) | smoke portfolio step, `e2e-screens portfolio` | created item and its link come back in the list, then deletion |
| Plan calendar and events | plan web (5176) | smoke plan step, `e2e-screens plan` | the new event appears in the range query |
| Invest dashboard | invest web (5175) | smoke invest step, `e2e-screens invest` | dashboard answers with `hasKeys=false` for a new user |

## Gotchas

- Admin, OAuth (Google, Kakao), mail, push, brokers, and object storage need external keys and are not exercised here.
- The plan app keeps its own dark mode toggle, so its dark screenshot follows the system setting only where the app reads it.
- Vite apps reuse the ports in their `dev` scripts. Stop a dev server you started by hand before running the screens.
