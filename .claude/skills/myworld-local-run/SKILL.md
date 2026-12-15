---
name: myworld-local-run
description: Start myworld backend services and frontend apps locally. Use when a change must be proven by a real call or by opening a screen.
---

# myworld local run

To prove a change, start the changed service and the gateway in front of it, then call it for real. This skill covers starting things. The repeatable proof (smoke flows and screenshots) is the `verify-myworld` skill.

## Ports

| Part | Module | Port |
|---|---|---|
| Gateway | `myworld-gateway` | 8080 |
| Auth | `myworld-auth` | 8081 |
| Portfolio | `myworld-portfolio` | 8082 |
| Invest | `myworld-invest` | 8083 |
| Plan | `myworld-plan` | 8084 |
| Auth web | `apps/myworld-auth-ui-web` | 5173 (Vite default) |
| Admin web | `apps/myworld-admin-ui-web` | 5178 |
| Portfolio web | `apps/myworld-portfolio-ui-web` | 5174 |
| Invest web | `apps/myworld-invest-ui-web` | 5175 |
| Plan web | `apps/myworld-plan-ui-web` | 5176 |
| Home | `apps/myworld-home-web` | 5180 |

The sources of truth are `server.port` in each module's `application.yml` and each app's `dev` script in `package.json`. If they disagree with this table, trust them and fix the table.

## Prerequisites

- Java 17 or newer, Node 20.
- `npm ci` installs `playwright` from the root `devDependencies`, with no separate install. It does not download browsers. On a machine without them, run `npx playwright install chromium` once.
- Default to the local stack: `npm run stack:up` starts Postgres, Redis, and every backend service against a local database (see the `verify-myworld` skill). It works offline and in cloud sessions.
- The remote development database is for the user's own sessions only. Each service's `spring.datasource` reads it from environment variables. Never put a password in a command, doc, or commit.

## Backend

```bash
npm run stack:up                       # every service, local database
bash scripts/dev-stack.sh up plan      # only some services
bash scripts/dev-stack.sh env plan     # environment for running one service by hand
```

- To run one service from an IDE or with `./gradlew :<module>:bootRun`, start the infrastructure with the stack and export `bash scripts/dev-stack.sh env <service>` first. `Started ...Application` in the log means ready.
- The gateway starts without a database. `GatewayApplication` excludes `DataSourceAutoConfiguration`.
- Auth builds its schema with Flyway (`myworld-auth/src/main/resources/db/migration`) and Hibernate only validates it. Change its tables by adding a new `V<n>__<description>.sql`, never by editing an applied file.
- The Go services (portfolio, invest, plan, blog) migrate themselves at startup with goose (`myworld-<service>/migrations/<5-digit number>_<description>.sql`, starting with `-- +goose Up`). Add the next number, never edit an applied file. `[main] listening` in the log means ready.
- Call through the gateway (8080). It verifies the JWT and injects `X-User-Id`, so calling an internal port directly behaves differently.

## Frontend

```bash
npm ci
npm run dev --workspace=<app>
```

Root shortcuts exist for some apps: `npm run auth:dev`, `admin:dev`, `portfolio:dev`, `plan:dev`.

Check screens with Playwright and save screenshots in light mode, dark mode, and a phone width.

## Clean up

`npm run stack:down` stops what the stack started. Otherwise stop only the processes you started. Never kill by process name. If the user already has an instance running, do not start a second one on the same port.

When you finish, pass or fail, stop everything you started (dev servers, `go run`, java and gradle, node, Playwright browsers, `kubectl port-forward`) and delete the containers, images, and buildx builders you made after exporting them. `npm run stack:clean` stops this checkout's stack, labeled containers, and port holders in one go (`--dry-run` to only list them). Docker Desktop is shared: tell whoever owns the Docker queue (`myworld-verifier` in an Orca team run) "스택 반납" and stop it only when it says to. The full rule is in `CLAUDE.md` under "Clean up after checking".
