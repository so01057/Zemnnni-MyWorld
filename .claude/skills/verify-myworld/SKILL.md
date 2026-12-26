---
name: verify-myworld
description: Prove a myworld change works the way a user would see it. Starts the whole platform locally (Postgres, Redis, gateway, auth, portfolio, invest, plan), drives real flows through the gateway, and captures screenshots of the web apps as evidence. Use before calling any API, auth, data, or screen change done, and as the exit condition of unattended runs.
---

# verify myworld

Everything here runs on this machine against a local database. It never touches the remote database or production domains, so it is safe in cloud sessions and unattended runs. [Production stays out](#production-stays-out) says how that is kept true and checked.

## Production stays out

A local check never sends a request to a production domain (`zemnnni.com` or any `*.zemnnni.com`). On 2026-12-15 it happened twice. A service worker went around Playwright's `route` and retried about 98 invest dashboard requests with a local token against `api.zemnnni.com`, and a portfolio image built from its Dockerfile read `.env.production` and sent local tokens to production. The gateway rejected all of them with 401, but none of them should have left the machine.

- Never verify with a production token or against the production API. Checking production is the `myworld-deploy` procedure, and only `myworld-ops` runs it.
- Build an app image for a local check against the local gateway:

  ```bash
  docker build -f apps/<app-dir>/Dockerfile --build-arg VITE_MODE=development --label myworld.checkout=$PWD -t <app-dir>:verify .
  docker run --rm <app-dir>:verify sh -c "grep -rl 'api\.zemnnni\.com' /usr/share/nginx/html/assets || echo clean"
  ```

  `VITE_MODE=development` makes Vite read `.env` and `.env.development` instead of `.env.production`, so every API address is `http://localhost:8080` (the apps' fallback when a variable is unset). The default stays `production`, so CI and k3s images do not change. The second command must print `clean`. Header links to `*.zemnnni.com` and blog's `llms.txt` `<link rel="alternate">` are links a user clicks, not requests, and may stay.
- Open screens with Playwright through `newGuardedContext(browser, options, sink)` from `scripts/e2e-prod-guard.mjs`, never a bare `browser.newContext`. It blocks service workers (`serviceWorkers: 'block'`), aborts every request to a production domain and pushes it to `sink`. That covers `fetch`, XHR, `EventSource`, page resources, and WebSocket (`routeWebSocket`), and a `request` listener also counts anything that still went around the route. `e2e-screens.mjs` uses it, prints `운영 도메인 요청: N건`, and fails when N is above 0. An ad hoc Playwright script does the same: one or more is a failure.
- The guard cannot see requests made outside the page: `page.request`, `context.request`, Node's `fetch`, and `curl`. Pass their URL through `assertLocalUrl(url)` first, or use the `gateway` constant (`http://localhost:8080`). `e2e-smoke.mjs` already refuses any gateway that is not localhost.
- `node scripts/e2e-prod-guard.mjs --self-test` checks the guard without touching production: it stands a `.invalid` domain in for the production one. `verify:e2e` runs it before the screens.
- Write `운영 도메인 요청: 0건` in the result, with where the number came from. If it is above 0, the check failed. Fix the address the app was built with; do not run it again as is.
- The one exception is `e2e/blog-draft.mjs --prod`: in the owner's session, the owner logs in and it uploads one blog draft. Checks and unattended runs never use it; they use only `--local`. Its allowlist is in [`e2e/README.md`](../../../e2e/README.md).

### The production database stays out too

A local check never connects to the production database (the `DB_URL` and `SPRING_DATASOURCE_URL` values in `k8s/02-configmaps.yaml`). `npm run stack:up` already uses only the local Postgres: `dev-stack.sh` gives every service `127.0.0.1:55432` and a local login. A local cluster (kind and the like) does not, because the `k8s/` manifests carry production values.

- Apply to a local cluster only manifests that passed `scripts/k8s-local-guard.mjs`. Never apply `k8s/02-configmaps.yaml` or any `k8s/` file as is.

  ```bash
  node scripts/k8s-local-guard.mjs k8s/                 # fails and prints file:line, kind/name, key for every production value
  OUT=$(node scripts/k8s-local-guard.mjs --rewrite k8s/02-configmaps.yaml k8s/03-gateway.yaml | tail -1)
  kubectl --context kind-<name> apply -f "$OUT"
  ```

  `--rewrite` puts the local database (`--local-db`, default `host.docker.internal:55432`) in place of the production one and `*.localhost` (`--local-domain`) in place of production domains, writes the result to a temporary folder outside the repository, checks it again, and prints the folder. It reads every value outside comments, base64 `Secret` data included, also when wrapped over several lines the way `base64` prints it, in the forms `jdbc:postgresql://`, `postgres://`, `host= port=`, and a host on its own (`PGHOST`, `DB_HOST`). A production `Ingress` or `ClusterIssuer` is caught as well, since applying it would send ACME validation to production domains. When piping rendered manifests, pass `-` for standard input.

  Limits: the guard matches names from a list, so it misses values hidden on purpose: `\` line continuation inside double quotes, escapes like `\x2e`, octets with leading zeros, an IP written as one integer or in hex, and DNS names that embed an IP (`*.nip.io`) or otherwise point at the production database. Add any such name with `--prod-db <host[:port]>` (and `--prod-domain`), and do not hand-write manifests that way.
- Never apply `k8s/01-secrets.local.yaml` to a local cluster. It holds the production keys for storage, mail, and payments. Give the local cluster local values of your own.
- `k8s/deploy.sh --local` is not for verification: it applies the `k8s/` manifests as they are, with that secrets file when present. Verify with manifests that passed the guard.
- `node scripts/k8s-local-guard.mjs --self-test` checks the guard with made-up addresses (a `.invalid` domain and documentation IP `192.0.2.x`). It never connects to production.
- Write `운영 DB 연결 시도: 0건` in the result, with where the number came from: the guard passed on what was applied, and the pod logs (`kubectl logs`) do not contain the production DB host. If it is above 0, the check failed.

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
| Screens | `node scripts/e2e-screens.mjs --changed`, `--all`, `<app>`, or `<app> <path>` | The web apps' main screens and states (empty, with data, loading, error, dialogs) load at desktop and phone width, in light and dark theme, with no page exceptions, no failed local requests, every scripted click found, and no request to a production domain |
| Everything | `npm run verify:e2e` | Launch, the integration tests of the changed Go modules and auth (Java), the smoke flows, and screens for the web apps changed since main (`E2E_SCREENS_ALL=1` for every app) |

`verify:e2e` runs `--changed`: only the apps whose `apps/<app>/` folder or `APPS.<app>` scenes would change on main if the branch were merged (plus uncommitted and untracked files). A change to `apps/myworld-ui-common/`, the root npm files, or the screen runner runs every app, and a change with no screen files skips screens with a reason and exit 0. CI runs every app after a merge to main. CI splits the picked scenes over up to 4 jobs. Apps with more than 30 expected shots are split into 2 or 3 scene chunks on their own vite ports, and the budget is 15 minutes. The rules and examples are in [`docs/how-to/screen-e2e.md`](../../../docs/how-to/screen-e2e.md).

Screens use `playwright` from the root `devDependencies`, so `npm ci` is all a new worktree needs. Browsers are not part of `npm ci`: on a machine without them, run `npx playwright install chromium` once.

To drive a new endpoint, add a step to `scripts/e2e-smoke.mjs` next to the closest existing one. Each step gets a fresh user, so steps do not depend on leftover data.

For a manual call, sign in through the gateway and reuse the token.

```bash
curl -s -X POST localhost:8080/api/v1/users -H 'Content-Type: application/json' -d '{"loginId":"verify-me1","password":"Me-test-1!","nickname":"me"}'
TOKEN=$(curl -s -X POST localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' -d '{"loginId":"verify-me1","password":"Me-test-1!"}' | node -pe 'JSON.parse(require("fs").readFileSync(0)).data.accessToken')
curl -s localhost:8080/api/v1/portfolios -H "Authorization: Bearer $TOKEN"
```

Always go through the gateway (8080). It verifies the token and injects `X-User-Id`. Calling a service port directly skips that and behaves differently.

## Evidence

- Smoke runs write every request and response to `.dev/evidence/smoke-<time>.json`.
- Screenshots go to `.dev/evidence/screens/<time>/<app>-<screen>-<desktop|mobile>-<light|dark>.png`. `summary.json` in the same folder lists horizontal overflow and touch targets under 24px (WCAG 2.2 2.5.8) for each screenshot.
- The screen list is `APPS` in `scripts/e2e-screens.mjs`. Add a screen there when you add one to an app. Loading and error states are made by holding or failing the app's data requests in the browser, so the services stay untouched. The admin screens give their user `ROLE_ADMIN` in the local auth database only.
- Proof standard: exercise the real path a user takes through the gateway, never a test-only endpoint. Show the response body or the screenshot, not "it compiles". For writes, read the data back through the API.
- `⚠ 외부 리소스` warnings list CDN files (web fonts, the Kakao SDK) that a restricted network blocks. They are not failures. Production domains are not in this list; they are counted on their own line, `운영 도메인 요청: N건`, and any of them fails the run.

## Report

A verification worker posts its result in this form (Korean, like every user-facing text). In an Orca team run, when the verdict rests on CI results ([`docs/how-to/orca-bot-team.md`](../../../docs/how-to/orca-bot-team.md)), put the CI run URL under `명령` and `증거`.

```
검증: PASS | FAIL
명령: npm run verify:e2e (실제로 돌린 명령)
증거: .dev/evidence/... (스모크 JSON, 스크린샷 폴더)
운영 도메인 요청: 0건 (e2e-screens 출력 또는 newGuardedContext 집계, 이미지면 번들 grep 결과)
운영 DB 연결 시도: 0건 (dev-stack 은 127.0.0.1:55432 만 쓴다, 로컬 클러스터면 k8s-local-guard 통과 + 파드 로그에 운영 DB 호스트 없음)
정리: stack:down, 지운 컨테이너·이미지·builder, 끈 프로세스
```

The `운영 도메인 요청` line is required even for an API-only check. There it reads `0건 (e2e-smoke 는 localhost 게이트웨이만 받는다)`. The `운영 DB 연결 시도` line is required too, and one or more is a failure.

## Cleanup

```bash
npm run stack:down
```

Stops only the processes this stack started, then Redis and Postgres. Data stays in `.dev/pg` for the next launch. Evidence in `.dev/evidence/` is kept. Delete `.dev/` to start from an empty database.

Clean up as soon as the check ends, whether it passed or failed. Docker Desktop is shared by several agents.

1. `npm run stack:down`, then `docker ps` to confirm no myworld container is left.
2. Export the containers, images, and buildx builders you made for the check, then delete them.
3. Stop every process you started: dev servers, `go run`, java and gradle, node, Playwright browsers, `kubectl port-forward`.
4. Tell whoever owns the Docker queue (`myworld-verifier` in an Orca team run) "스택 반납". Stop Docker Desktop only when it says to.
5. As a worker, list what you cleaned up in your final report.

`npm run stack:clean` does steps 1 to 3 for this checkout: it prints what it stops, then stops it (`--dry-run` only prints). It leaves another checkout's stack, unrelated containers, and Docker Desktop alone.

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
- Apps keep dark mode in different places (a `localStorage` key, or the account's preferences for portfolio). The screens set the one each app reads, next to the browser's color scheme. The auth app has no dark screens.
- Vite apps reuse the ports in their `dev` scripts. Stop a dev server you started by hand before running the screens.
