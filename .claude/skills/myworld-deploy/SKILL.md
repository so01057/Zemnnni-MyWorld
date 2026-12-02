---
name: myworld-deploy
description: Deploy myworld to the k3s cluster and check production. Use for deploys, rollouts, getting a new image live, pod logs, certificates, and domain changes.
disable-model-invocation: true
---

# myworld deploy

Production deploys are hard to undo. Build and check the image, then stop right before `kubectl rollout restart` or `kubectl apply` and confirm with the user (zemnnni-mode autonomy rule).

## Layout

- Cluster: k3s on the user's WSL2, namespace `myworld`. Traefik ingress, Let's Encrypt certificates that renew themselves.
- External path: public IP ports 80/443 → router port forwarding → Windows `netsh portproxy` → WSL2 → Traefik → services.
- Manifests: `k8s/NN-*.yaml`, applied in number order.
- Every app Deployment uses `imagePullPolicy: Never`. Images come only from `k3s ctr images import`, never from a registry.
- This repository has no `.github/workflows/`. Whether push-to-deploy still works cannot be confirmed from here. Treat the manual steps below as the procedure.

## Deploy

1. Pick the services. Deploy only changed modules.
2. **Read the real image name first.** Registry prefixes differ per service. Build under another name and the rollout "succeeds" without the new image.

   ```bash
   kubectl get deployment <name> -n myworld -o jsonpath='{.spec.template.spec.containers[0].image}'
   ```

3. Pass `npm run verify`.
4. Build under exactly that name and import it into k3s.

   ```bash
   docker build -t <image name you read> -f <module>/Dockerfile .
   docker save <image name you read> | sudo k3s ctr images import -
   ```

   For everything at once, `./k8s/deploy.sh --local --apply`. It reads secrets from the root `.env`.
5. **Stop and confirm with the user.** Say what restarts with which image.
6. Roll out and wait.

   ```bash
   kubectl rollout restart deployment/<name> -n myworld
   kubectl rollout status deployment/<name> -n myworld --timeout=120s
   ```

7. Prove it. Paste output showing the new pod runs the image you read, the health endpoint answers, and the changed feature works on the production domain.

A deploy ends in the same state however many times it runs (pstack **principle-make-operations-idempotent**).

## Operations

```bash
kubectl get pods -n myworld
kubectl logs -n myworld deployment/<name> -f
kubectl get certificate -n myworld
kubectl describe certificate <certificate> -n myworld
sudo systemctl restart k3s
```

## Domains

| Subdomain | Service |
|---|---|
| `api.zemnnni.com` | API gateway |
| `admin.zemnnni.com` | Auth admin UI |
| `portfolio.zemnnni.com` | Portfolio UI |
| `invest.zemnnni.com` | Invest UI |
| `storage.zemnnni.com` | App icon object storage (MinIO) on a separate machine outside the cluster. When `STORAGE_ENDPOINT` and `STORAGE_PUBLIC_BASE_URL` in `myworld-storage-secret` are empty, only the icon API turns off |

The sources of truth are `k8s/10-ingress-prod.yaml` and `SERVICES` in `apps/myworld-ui-common/src/Header.jsx`.

## Changing a domain

Change all four places together. Missing one breaks CORS or the sign-in redirect.

1. `k8s/02-configmaps.yaml`: `CORS_ALLOWED_ORIGINS` for the gateway and auth.
2. `k8s/10-ingress-prod.yaml`: TLS `hosts` and `rules[].host`.
3. `apps/myworld-auth-ui-web/.env.production`: `VITE_GATEWAY_URL`, `VITE_AUTH_URL`.
4. `apps/myworld-portfolio-ui-web/.env.production`: `VITE_GATEWAY_URL`, `VITE_AUTH_UI_URL`.

Never edit app source for this. URLs arrive through `import.meta.env.*`. Local defaults are in each app's `.env`.

## Secrets

- `k8s/01-secrets.example.yaml` is an empty template. Real values live in `k8s/01-secrets.local.yaml` (ignored by git) or directly in the cluster, never in a commit. `deploy.sh --apply` applies the local file only when it exists and otherwise leaves cluster secrets alone.
- No secret, password, key, or remote host goes into code or a default value (`${VAR:default}`, `|| 'default'`). Defaults point at the local stack or are empty.
- Mail secrets (`myworld-mail-secret`) follow [`docs/how-to/send-email.md`](../../../docs/how-to/send-email.md).
- Install the self-hosted runner with `./scripts/setup-runner.sh <GitHub PAT>`. Keep the PAT out of shell history.
