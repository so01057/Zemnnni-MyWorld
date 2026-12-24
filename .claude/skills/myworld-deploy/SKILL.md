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

   `--apply` applies every manifest in its list whatever `--only` says (`--only` narrows the images only). The notify backend (`k8s/30-notify-backend.yaml`) goes before the gateway and is skipped with one line when `myworld-notify-db-secret` is missing. When that check itself fails (ssh down, another kubectl error), the script stops there instead of skipping. When the notify backend is applied but does not become ready, the script prints a warning, goes on with the other services, and exits 1 at the end (the gateway starts without the notify backend). `k8s/33-notify-ingress.yaml` (the `notify.zemnnni.com` Ingress) is in the list, so `--apply` fits only a cluster where that name resolves.

   `k8s/32-yuunnmy-redis.yaml` (connects yuunnmy to Redis and turns its notifications on; the withdrawal cleanup starts with it and cannot be undone) is skipped with one line unless `--enable-yuunnmy-notify` is given. A skip leaves the ConfigMap in the cluster as it is. With the flag it is applied last, after the notify backend is ready, and yuunnmy restarts right away, every time the flag is given, even when the ConfigMap is unchanged: drafts in progress are cut off, and with notifications on each one sends a failure notification. So on a cluster where it is already on, leave the flag out of ordinary deploys. Give the flag only after the checks in `docs/reference/services/notify.md` ("운영 배포" → "순서", the step "yuunnmy를 Redis에 붙이고 알림 켜기"). If the restart fails after the ConfigMap went in, the script says so and prints how to turn it on or off: it turns on the moment a yuunnmy container restarts.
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
| `notify.zemnnni.com` | Notify UI (`k8s/33-notify-ingress.yaml`) |
| `zemnnni.com` | Home |

`api.zemnnni.com/myworld-files/icons/` goes to MinIO, not the gateway (`k8s/27-minio-public-ingress.yaml`). Browsers load app icons from there.

The sources of truth are `k8s/10-ingress-prod.yaml`, `k8s/33-notify-ingress.yaml` and `SERVICES` in `apps/myworld-ui-common/src/Header.jsx`.

## Changing a domain

Change all four places together. Missing one breaks CORS or the sign-in redirect.

1. `k8s/02-configmaps.yaml`: `CORS_ALLOWED_ORIGINS` for the gateway and auth.
2. `k8s/10-ingress-prod.yaml`: TLS `hosts` and `rules[].host`.
3. `apps/myworld-auth-ui-web/.env.production`: `VITE_GATEWAY_URL`, `VITE_AUTH_URL`.
4. `apps/myworld-portfolio-ui-web/.env.production`: `VITE_GATEWAY_URL`, `VITE_AUTH_UI_URL`.

Never edit app source for this. URLs arrive through `import.meta.env.*`. Local defaults are in each app's `.env`.

## Object storage (MinIO)

`k8s/26-minio.yaml` runs one MinIO, single node and single drive (StatefulSet `myworld-minio`, Service `myworld-minio:9000`, PVC `myworld-minio-data` on `local-path`). It has two buckets (checked on production 2026-12-23):

| Bucket | What goes in | Access | State |
|---|---|---|---|
| `yuunnmy-review` | yuunnmy review photos (`reviews/...`) and desktop app zips (`desktop/...`) | Private. yuunnmy uses its own app key (`myworld-yuunnmy-storage-secret`) | Holds all the data. Versioning on |
| `myworld-files` | plan day photos (`plan/day-photos/...`) and auth app icons (`icons/...`), through `myworld-storage-secret` | Anonymous `GetObject` under `icons/` only. plan serves photos itself after a membership check | Empty: plan and auth point at it, nothing has been uploaded yet. Versioning off. Leave it in place |

Services send path-style requests.

- `myworld-minio-secret` holds the root user (`MINIO_ROOT_USER`, `MINIO_ROOT_PASSWORD`). Generate it on the server, never in the repository. Only the MinIO pod reads it.
- Apps never use the root key. Each uses an access key whose policy covers only its own bucket. The `myworld-files` bucket policy lets anonymous users `GetObject` under `icons/*` and nothing else. Set it with a trailing slash, `mc anonymous set download <alias>/myworld-files/icons/`: without the slash the resource becomes `myworld-files/icons*` and keys such as `icons-private/...` turn public too. `yuunnmy-review` has no anonymous policy.
- Run `mc` inside the pod (`ssh myworld-srv 'sudo k3s kubectl -n myworld exec statefulset/myworld-minio -- sh -c "..."'`) and never leave an alias there. `HOME` is `/tmp`, so a plain `mc alias set` writes the keys to `/tmp/.mc/config.json`, which stays until the pod restarts. Inside one `sh -c`: `export MC_CONFIG_DIR=/tmp/mc-$$`, make that folder, set `trap 'rm -rf "$MC_CONFIG_DIR"' EXIT` and `trap 'exit 1' INT TERM HUP PIPE` so it is removed even when the reader of the output goes away first, pass the two keys from the pod's own environment to `mc alias set <alias> http://localhost:9000` on standard input (two lines, so they are not command arguments), run the commands. `k8s/minio-buckets.sh` does exactly this, and removes a folder that an earlier killed run left behind. Never print a key, and never print object names of real photos: counts and sizes only.
- The data is on one server disk and there is no backup off the server yet (T-61b). The PVC lives on the same disk as everything else, so it is not a backup by itself. Deleting the PVC deletes the data (`local-path` reclaim policy is `Delete`): never delete the PVC or the namespace without a copy elsewhere. To copy by hand, open `ssh -L 9000:localhost:9000 myworld-srv 'sudo k3s kubectl -n myworld port-forward svc/myworld-minio 9000:9000'` and run `mc mirror` from the PC into a local folder.

### Versioning on `yuunnmy-review`

Versioning keeps what a delete or an overwrite would destroy, so a photo removed by mistake can be brought back for about 30 days. It does not protect against a disk failure or a deleted PVC.

- Lifecycle rules remove only noncurrent versions and delete markers left with no version behind them. **No rule expires a current version.** There is one rule per prefix, so no two rules match the same object:

  | Rule ID | Prefix | Noncurrent versions removed after |
  |---|---|---|
  | `reviews-noncurrent` | `reviews/` | 30 days |
  | `desktop-noncurrent` | `desktop/` | 7 days (the zips are large) |

  The prefixes and day counts are set in one place, `RULES` at the top of `k8s/minio-buckets.sh`. `apply`, `check`, and the covered-prefix list all read it. Change a number there, run `apply`, and update this table and `docs/reference/services/yuunnmy.md`.
- When two rules do match one object, MinIO acts on whichever comes due first, so the shorter period wins. That is read from the server source (`internal/bucket/lifecycle`), not stated in the documentation, which is why the rules are split by prefix. A top-level prefix without a rule keeps its noncurrent versions forever: `check` fails when it finds one. Add a rule to `RULES` before a service starts writing under a new prefix.
- The days count from when a version stopped being the latest. The background scanner applies the rules and rounds up to the next UTC midnight, so removal comes a day or more after the period ends, not at the exact hour.
- Services do not know about versions. They read, write, and delete the latest only. The content of a deleted photo (also one deleted with its review, or by yuunnmy's cleanup after a withdrawal) stays as a noncurrent version for up to 30 days, plus about a day for the scanner, then is gone for good.
- The settings live in the bucket, not in a manifest. `k8s/minio-buckets.sh` recreates them and reads the keys from the pod's environment. Run it from the repository root:

  ```bash
  ssh myworld-srv 'sudo k3s kubectl -n myworld exec -i statefulset/myworld-minio -- sh -s -- <command> [arguments]' < k8s/minio-buckets.sh
  ```

  **Take the whole output. Never pipe it into `head`, `grep -m`, or anything else that stops reading early.** The script removes its temporary folder (it holds the keys) on every exit it can catch, a closed pipe included, but a cut-off output also hides the lines that say whether a step passed.

  | Command | What it does |
  |---|---|
  | `status` | Versioning, rules, object and version counts, top-level prefixes of both buckets. Changes nothing |
  | `check` | Reads the versioning settings and the exported rules as values and passes only when they equal `RULES` exactly: versioning on with no excluded prefix or folder, the same number of rules, every field of every rule the same, nothing else. Also fails when a top-level prefix has no rule. Changes nothing |
  | `apply yuunnmy-review` | Prints the state before, creates the bucket if missing, turns versioning on, replaces all lifecycle rules with `RULES`, then runs `check`. Same result however many times it runs |
  | `restore-test` | With a small made-up object under `ops-restore-test/`: overwrite, delete, bring back the deleted object, bring back the overwritten content, then remove every version and delete marker of it and compare the counts with the start |
  | `clean-test` | Removes what an interrupted `restore-test` left under `ops-restore-test/` |
  | `purge-versions yuunnmy-review reviews/<deleted review id>/ [count]` | Only after the review was deleted in the service, and only after the owner confirms: removes that review's leftover noncurrent versions and delete markers for good. Refuses when the prefix holds any current object. Not part of the apply procedure (below) |
  | `suspend yuunnmy-review`, `remove-lifecycle yuunnmy-review` | Roll back (below) |
  | `forget-alias` | Removes `/tmp/.mc` and any leftover `/tmp/mc-buckets-*` in the pod, then checks that none is left. Not while another command is running |

  Commands that change the bucket run only when the bucket name is typed again as an argument. Without it they change nothing and exit 2.

Apply it on production in this order. It needs no restart and no manifest change. **If a step fails or its output is not what the step says, stop there. Do not go on to the next step.**

`apply` deletes no object and rewrites none. It turns versioning on and sets rules that touch noncurrent versions only, and at that moment there are none. That is why it runs without a copy of the bucket elsewhere.

1. `status`, always first. Write down the object and version counts of `yuunnmy-review` (equal while versioning is off) and check that the top level holds only `reviews/` and `desktop/`. If there is anything else, stop.
2. **Stop and confirm with the user**, showing the `status` output.
3. `apply yuunnmy-review`. It must end with "적용과 확인 통과", with the same object and version counts before and after. Objects already there get the version id `null`. In the rule table it prints, "Expiration for latest version" shows `DAYS TO EXPIRE` `0` (that table is there only for the delete markers) and "Expiration for older versions" shows `30` and `7`. If it ends with "실패", stop: do not run `restore-test`. Read the ✗ lines, run `status`, and report.
4. `check`. It must end with "확인 통과". If not, stop.
5. `restore-test`. It must end with "되살리기 시험 통과" and the same counts as at the start. If it stops halfway or the connection drops, run `clean-test`, then `status`, and do not go on until `check` passes again.
6. Check the service on the production domain with a test account: upload a photo to a review, open it, delete it. All three behave as before. Each deleted test photo leaves one noncurrent version and one delete marker for 30 days, so the version count is now higher than the object count by that much.
7. `forget-alias`. It must end with "확인:", which says `/tmp/.mc` and `/tmp/mc-buckets-*` are gone from the pod. Then `status` once more for the deploy report (counts, versioning on, two rules).

To bring back a real object later, find its key from the database (yuunnmy `yu_review_photo.object_key`), never by listing the bucket into the chat. Inside one `sh -c` with a temporary `MC_CONFIG_DIR` as above, trapping `EXIT INT TERM HUP PIPE` to remove it: `mc ls --versions <alias>/yuunnmy-review/<key>` shows the versions. For a deleted object, remove its delete marker with `mc rm --version-id <id of the DEL line> <alias>/yuunnmy-review/<key>`. For an overwritten one, copy the old version over the latest with `mc cp --version-id <id> <alias>/yuunnmy-review/<key> <alias>/yuunnmy-review/<key>`.

### Removing a deleted review's old versions early (`purge-versions`)

This is not part of a deploy or of the apply procedure above. Normally the lifecycle rule removes these versions by itself after 30 days.

- **When**: only after the review was deleted in the service (by its owner, or by the cleanup after a withdrawal), and its noncurrent versions must be gone now instead of in 30 days, for example when the owner decided to erase them at once on a user's request.
- **Who**: ops, and **only after the owner confirms that run**. Show the owner the first step's output before the second.
- **It cannot be undone.** After it, the photos cannot be brought back by any means.
- **It refuses a live review.** If the prefix holds even one current object (a latest version that is not a delete marker), it removes nothing, prints the reason and the number of current objects on one line, and exits non-zero. It checks this in both steps, and again right before removing. The removal itself uses `mc rm --non-current`, which takes only noncurrent versions and objects whose latest version is a delete marker, so a photo uploaded in between stays.

Steps:

1. Check in the database that the review's row no longer exists (`yu_review`, and no `yu_review_photo` rows for it). If it still exists, stop: delete the review in the service first.
2. `purge-versions yuunnmy-review reviews/<review id>/` prints how many noncurrent versions and delete markers are under that prefix and removes nothing.
3. Get the owner's confirmation, then run the same command with that count at the end. It removes only when the count still matches and there is still no current object, then checks that the prefix is empty and that the bucket lost exactly that many versions.

**The prefix must end with `/`.** The command refuses a prefix without the trailing slash, anything outside `reviews/<review id>/`, and anything deeper or wider. Never do this with `mc rm` by hand: `mc rm --recursive --versions --force` on `reviews/R00A` without the slash also removes `reviews/R00AB/`, and it removes current objects too.

**If the output is cut off or the connection drops during step 3, the removal still runs to the end. Only the result lines are missing.** Run step 2 again and check that the count is 0.

Not verified: this was tested against a local MinIO only. How the production pod's `sh` and `mc` behave, and what happens when `kubectl exec` is cut off mid-run, were not checked. The first production run needs extra care: read the whole output of step 2 before step 3.

Roll back:

- Versioning cannot be turned off again, only suspended. `suspend yuunnmy-review` prints the state, then stops new versions: from then on an overwrite or a delete destroys the latest content as it did before. Versions made earlier stay until the lifecycle rules remove them (up to about 30 days), so `suspend` leaves the rules in place. Confirm with the user before it.
- `remove-lifecycle yuunnmy-review` removes all rules. It refuses while versioning is on (versions would pile up without end) or while any noncurrent version or delete marker is left (they would stay forever). Run it once `status` shows equal object and version counts.
- Neither step touches current objects. `apply yuunnmy-review` turns everything back on.

## Secrets

- Production secrets live only in the server's cluster, with a backup in the owner's password manager. Manage them with `~/myworld/myworld-secrets.sh` on the server (`status` shows which keys are filled without printing values, `set` asks for external keys, `rotate` regenerates internal keys). Never print a value into the chat.
- `k8s/01-secrets.example.yaml` is an empty template that lists every key. `deploy.sh --apply` applies `k8s/01-secrets.local.yaml` (ignored by git) only when it exists and otherwise leaves cluster secrets alone.
- No secret, password, key, or remote host goes into code or a default value (`${VAR:default}`, `|| 'default'`). Defaults point at the local stack or are empty.
- Mail secrets (`myworld-mail-secret`) follow [`docs/how-to/send-email.md`](../../../docs/how-to/send-email.md).
- Install the self-hosted runner with `./scripts/setup-runner.sh <GitHub PAT>`. Keep the PAT out of shell history.
