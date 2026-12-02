---
name: myworld-new-service
description: Add a new backend microservice or a new frontend app to myworld without missing module registration, security, table prefixes, Dockerfiles, PWA files, the header menu, k8s manifests, or DNS.
disable-model-invocation: true
---

# myworld new service

The places that are easy to miss are spread over many files. Check every step. Prove it at the end with `npm run verify` and a local run (`myworld-local-run`).

## Start

```bash
./scripts/new-service.sh backend  <service> <port>       # e.g. myworld-chat 8085
./scripts/new-service.sh frontend <app> <subdomain>      # e.g. myworld-chat-ui chat
```

The script writes the `Dockerfile` and `k8s/NN-<name>.yaml` (Deployment and Service). For a frontend it also adds routing to `k8s/10-ingress-prod.yaml` and, if `~/.gh_token` holds a Cloudflare token, registers the DNS A record. Without a token, a person adds DNS in Cloudflare.

Pick a free port. In use now: gateway 8080, auth 8081, portfolio 8082, invest 8083, plan 8084.

## Backend service

1. Add `include '<service>'` to `settings.gradle` and write `<service>/build.gradle`, modeled on `myworld-plan`.
2. Choose the table prefix and add it to the prefix table in `CLAUDE.md` first (zstack **principle-data-identity**).
3. Wire security (zstack **principle-gateway-trust**, `zstack:spring-conventions`).
   - With `spring-boot-starter-security` and `myworld-common`, `HeaderAuthenticationFilter` registers itself.
   - Put `@PreAuthorize("isAuthenticated()")` on controllers that need a signed-in user.
   - If the service has its own membership, design the membership table and its check bean.
4. Add the gateway route. List public APIs in the gateway's public routes too.
5. For per-user preferences, follow §5 of [`docs/explanation/gateway-auth-integration-design.md`](../../../docs/explanation/gateway-auth-integration-design.md).
6. Add a ConfigMap to `k8s/02-configmaps.yaml` for settings, and an empty template to `k8s/01-secrets.example.yaml` for secrets.
7. Read DB connection details from environment variables in `application.yml`. Never put a password default in a file.

## Frontend app

Three of these four are enforced by lint (`web-workspace-registered`, `docker-no-npx-vite`, `web-pwa-files`).

1. Add `apps/<app>` to `workspaces` in the root `package.json`. Add `<name>:dev` and `<name>:build` scripts if you will use them often.
2. The Dockerfile installs from the app's own lockfile and builds with `npm run build` (see `zstack:react-conventions`).
3. Copy the PWA files from `apps/myworld-plan-ui-web` and change only the name, colors, and letter.
   - `public/manifest.json`: `name`, `short_name`, `theme_color` (the app's `--color-primary`), `background_color`, icon paths.
   - `public/sw.js`: change only the `CACHE` constant to `'<app>-v1'`.
   - `public/icon-192.svg`, `public/icon-512.svg`: a two-color brand gradient and the same letter as `AppHeader`'s `logo`.
   - `index.html`: the `manifest` link, `theme-color`, the three `apple-mobile-web-app-*` tags, `apple-touch-icon`.
   - `src/main.jsx`: after render, `if ('serviceWorker' in navigator) navigator.serviceWorker.register('/sw.js');`
4. Add an entry to `SERVICES` in `apps/myworld-ui-common/src/Header.jsx` so the header menu shows it.
5. Find shared components in [`apps/myworld-ui-common/README.md`](../../../apps/myworld-ui-common/README.md).
6. Production URLs go in `VITE_*` variables in `.env.production`. Never write a domain into source.

## Connect deploys

Add the new image to the `IMAGES` array in `k8s/deploy.sh`. Deploy with the `myworld-deploy` skill.

**Reply:** the files added, the port and prefix chosen, verify output, what you saw when you ran it locally.
