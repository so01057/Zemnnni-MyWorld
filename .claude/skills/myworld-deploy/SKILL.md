---
name: myworld-deploy
description: Deploy myworld to the k3s cluster and check production. Use for deploys, rollouts, getting a new image live, pod logs, certificates, and domain changes.
disable-model-invocation: true
---

# myworld deploy

Production deploys are hard to undo. Build and check the image, then stop right before `kubectl rollout restart` or `kubectl apply` and confirm with the user (zemnnni-mode autonomy rule).

## Layout

- Cluster: k3s on the Ubuntu server reached as SSH alias `myworld-srv`, namespace `myworld`. Traefik ingress, Let's Encrypt certificates that renew themselves. Secrets are encrypted at rest.
- External path: public IP ports 80/443 → router port forwarding → `myworld-srv` → Traefik → services. A cron job on the server (`~/myworld/myworld-ddns.sh`) updates the Cloudflare A records when the public IP changes.
- Build on the PC, run on the server. The server has no Docker. On it, `sudo` without a password covers only `/usr/local/bin/k3s`, so every command below runs as `ssh myworld-srv 'sudo k3s kubectl ...'`.
- Manifests: `k8s/NN-*.yaml`. `k8s/deploy.sh` applies them in a safe order.
- Every app Deployment uses `imagePullPolicy: Never`. Images come only from `k3s ctr images import`, never from a registry. Third-party images are pinned with `imagePullPolicy: IfNotPresent`: `redis` to a tag, MinIO (`cgr.dev/chainguard/minio`, because the official MinIO server image can no longer be pulled) to a digest. Pull the MinIO image on the server by digest before the first apply (`ssh myworld-srv "sudo k3s crictl pull <image@digest>"`) and check that `sudo k3s crictl images --digests` shows the manifest's digest. Never `docker save` a digest reference for `ctr import`: the tar has no RepoTags and a different manifest digest, so the manifest's reference is not found. Without the pull, kubelet pulls it at apply time anyway (`IfNotPresent`).

## Deploy

1. Pick the services. Deploy only changed modules.
2. **Read the real image name first.** Registry prefixes differ per service. Build under another name and the rollout "succeeds" without the new image.

   ```bash
   ssh myworld-srv "sudo k3s kubectl -n myworld get deployment <name> -o jsonpath='{.spec.template.spec.containers[0].image}'"
   ```

3. Pass `npm run verify`.
4. Build under exactly that name and import it into the server's k3s. Docker Desktop must be running on the PC.

   ```bash
   ./k8s/deploy.sh --remote myworld-srv --only <image name without registry>
   ```

   For everything at once, `./k8s/deploy.sh --remote myworld-srv --apply`. It starts JVM services one at a time and waits until each is ready. It never writes secrets unless `k8s/01-secrets.local.yaml` exists.
5. **Stop and confirm with the user.** Say what restarts with which image.
6. Roll out and wait.

   ```bash
   ssh myworld-srv 'sudo k3s kubectl -n myworld rollout restart deployment/<name>'
   ssh myworld-srv 'sudo k3s kubectl -n myworld rollout status deployment/<name> --timeout=420s'
   ```

   A service that uses Flyway migrates its database on start. Before the first start against an older database, compare its V1 baseline with the live schema: a baseline marks V1 as applied without checking it.

7. Prove it. Paste output showing the new pod runs the image you read, the health endpoint answers, and the changed feature works on the production domain.

A deploy ends in the same state however many times it runs (pstack **principle-make-operations-idempotent**).

## Operations

```bash
ssh myworld-srv 'sudo k3s kubectl -n myworld get pods'
ssh myworld-srv 'sudo k3s kubectl -n myworld logs deployment/<name> --tail=200'
ssh myworld-srv 'sudo k3s kubectl -n myworld get certificate'
ssh myworld-srv 'sudo k3s kubectl -n myworld describe certificate <certificate>'
```

The owner can also open the cluster in Headlamp on the PC: `powershell -ExecutionPolicy Bypass -File "$HOME\myworld-gui.ps1"` opens an SSH tunnel and uses a service account limited to the `myworld` namespace.

## Domains

| Subdomain | Service |
|---|---|
| `api.zemnnni.com` | API gateway |
| `admin.zemnnni.com` | Auth admin UI |
| `portfolio.zemnnni.com` | Portfolio UI |
| `invest.zemnnni.com` | Invest UI |
| `plan.zemnnni.com` | Plan UI |
| `blog.zemnnni.com` | Blog UI |
| `zemnnni.com` | Home |

`api.zemnnni.com/myworld-files/icons/` goes to MinIO, not the gateway (`k8s/27-minio-public-ingress.yaml`). Browsers load app icons from there.

The sources of truth are `k8s/10-ingress-prod.yaml` and `SERVICES` in `apps/myworld-ui-common/src/Header.jsx`.

## Changing a domain

Change all four places together. Missing one breaks CORS or the sign-in redirect.

1. `k8s/02-configmaps.yaml`: `CORS_ALLOWED_ORIGINS` for the gateway and auth.
2. `k8s/10-ingress-prod.yaml`: TLS `hosts` and `rules[].host`.
3. `apps/myworld-auth-ui-web/.env.production`: `VITE_GATEWAY_URL`, `VITE_AUTH_URL`.
4. `apps/myworld-portfolio-ui-web/.env.production`: `VITE_GATEWAY_URL`, `VITE_AUTH_UI_URL`.

Never edit app source for this. URLs arrive through `import.meta.env.*`. Local defaults are in each app's `.env`.

## Object storage (MinIO)

`k8s/26-minio.yaml` runs one MinIO (StatefulSet `myworld-minio`, Service `myworld-minio:9000`, PVC `myworld-minio-data` on `local-path`). plan day photos (`plan/day-photos/...`) and auth app icons (`icons/...`) share the bucket `myworld-files`. Both services reach it through `myworld-storage-secret` with path-style requests. Only icons are public: plan serves photos itself after a membership check.

- `myworld-minio-secret` holds the root user (`MINIO_ROOT_USER`, `MINIO_ROOT_PASSWORD`). Generate it on the server, never in the repository. Only the MinIO pod reads it.
- Apps never use the root key. They use an access key whose policy covers only `myworld-files`. The bucket policy lets anonymous users `GetObject` under `icons/*` and nothing else. Set it with a trailing slash, `mc anonymous set download local/myworld-files/icons/`: without the slash the resource becomes `myworld-files/icons*` and keys such as `icons-private/...` turn public too.
- Run `mc` inside the pod: `ssh myworld-srv 'sudo k3s kubectl -n myworld exec statefulset/myworld-minio -- mc ...'`. Set the alias first with the root user from the secret, inside the same `sh -c` so values never reach the chat.
- Back up off the server disk: open `ssh -L 9000:localhost:9000 myworld-srv 'sudo k3s kubectl -n myworld port-forward svc/myworld-minio 9000:9000'` and run `mc mirror` from the PC into a local folder. The PVC lives on the same disk as everything else, so it is not a backup by itself. Deleting the PVC deletes the data (`local-path` reclaim policy is `Delete`).

## Secrets

- Production secrets live only in the server's cluster, with a backup in the owner's password manager. Manage them with `~/myworld/myworld-secrets.sh` on the server (`status` shows which keys are filled without printing values, `set` asks for external keys, `rotate` regenerates internal keys). Never print a value into the chat.
- `k8s/01-secrets.example.yaml` is an empty template that lists every key. `deploy.sh --apply` applies `k8s/01-secrets.local.yaml` (ignored by git) only when it exists and otherwise leaves cluster secrets alone.
- No secret, password, key, or remote host goes into code or a default value (`${VAR:default}`, `|| 'default'`). Defaults point at the local stack or are empty.
- Mail secrets (`myworld-mail-secret`) follow [`docs/how-to/send-email.md`](../../../docs/how-to/send-email.md).
- Install the self-hosted runner with `./scripts/setup-runner.sh <GitHub PAT>`. Keep the PAT out of shell history.
