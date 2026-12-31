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

   `--apply` applies every manifest in its list whatever `--only` says (`--only` narrows the images only). If `--only` holds a name that is not in the script's `IMAGES` list, the script does nothing, prints the known names, and exits 1. The notify backend (`k8s/30-notify-backend.yaml`) goes before the gateway and is skipped with one line when `myworld-notify-db-secret` is missing. When that check itself fails (ssh down, another kubectl error), the script stops there instead of skipping. When the notify backend is applied but does not become ready, the script prints a warning, goes on with the other services, and exits 1 at the end (the gateway starts without the notify backend). `k8s/33-notify-ingress.yaml` (the `notify.zemnnni.com` Ingress) is in the list, so `--apply` fits only a cluster where that name resolves.

   `k8s/32-yuunnmy-redis.yaml` (connects yuunnmy to Redis and turns its notifications on; the withdrawal cleanup starts with it and cannot be undone) is skipped with one line unless `--enable-yuunnmy-notify` is given. A skip leaves the ConfigMap in the cluster as it is. With the flag it is applied last, after the notify backend is ready, and yuunnmy restarts right away, every time the flag is given, even when the ConfigMap is unchanged: drafts in progress are cut off, and with notifications on each one sends a failure notification. So on a cluster where it is already on, leave the flag out of ordinary deploys. Give the flag only after the checks in `docs/reference/services/notify.md` ("운영 배포" → "순서", the step "yuunnmy를 Redis에 붙이고 알림 켜기"). If the restart fails after the ConfigMap went in, the script says so and prints how to turn it on or off: it turns on the moment a yuunnmy container restarts.

   `k8s/35-stt.yaml` (the transcription service `myworld-stt`, which only plan calls) is applied after the other services, and the script waits for it. Its image holds the model and is never pulled (`imagePullPolicy: Never`), so on a cluster where the image was not imported the pod cannot start: the script prints a warning, goes on, and exits 1 at the end. Import it first with `--only myworld-stt`. To build with another model, add `--build-arg MODEL_NAME=<name> --build-arg MODEL_SHA256=<sha256>` (values in `myworld-stt/MODELS.md`); `--build-arg` is accepted only together with `--only` naming one image. What is pinned, the request format, and the order of a first rollout are in [`docs/reference/services/stt.md`](../../../docs/reference/services/stt.md).
5. **Stop and confirm with the user.** Say what restarts with which image.
6. Roll out and wait.

   ```bash
   ssh myworld-srv 'sudo k3s kubectl -n myworld rollout restart deployment/<name>'
   ssh myworld-srv 'sudo k3s kubectl -n myworld rollout status deployment/<name> --timeout=420s'
   ```

   When you deploy a screen, record the time and response code of every request together with when the old pod started terminating and when it was gone. The `preStop` wait in the screen manifests (applied by `--apply`, not by a restart) targets a suspected cause of failed requests, not a confirmed one.

   Server manifests wait 10 seconds with `lifecycle.preStop.sleep` (most Go images have no shell or `sleep` command; needs Kubernetes 1.30 or later) and set `terminationGracePeriodSeconds`. Both reach the cluster only through an apply, not a restart, and the first rollout after that apply still ends an old pod without them, so measure from the next one.

   yuunnmy sets `terminationGracePeriodSeconds` to 1800 so the old pod has time to finish the drafts it is writing. It is normal for the old pod to stay `Terminating` for up to 30 minutes. Do not force-delete it. Until the code that finishes drafts (T-131) ships, drafts are cancelled right away and the old pod ends in about a minute; if it stays longer than a minute then, read the logs.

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

The notify Windows app does not go to the cluster. A tag releases it on GitHub: see "데스크톱 앱 릴리스" in [`docs/reference/services/notify.md`](../../../docs/reference/services/notify.md).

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
| `myworld-files` | plan day photos (`plan/day-photos/...`), gift vouchers (`plan/gifticons/...`), and auth app icons (`icons/...`), through `myworld-storage-secret` | Anonymous `GetObject` under `icons/` only. plan serves photos itself after a membership check | Empty: plan and auth point at it, nothing has been uploaded yet. Versioning off. Leave it in place |

Services send path-style requests.

- `myworld-minio-secret` holds the root user (`MINIO_ROOT_USER`, `MINIO_ROOT_PASSWORD`). Generate it on the server, never in the repository. Only the MinIO pod reads it.
- Apps never use the root key. Each uses an access key whose policy covers only its own bucket. The `myworld-files` bucket policy lets anonymous users `GetObject` under `icons/*` and nothing else. Set it with a trailing slash, `mc anonymous set download <alias>/myworld-files/icons/`: without the slash the resource becomes `myworld-files/icons*` and keys such as `icons-private/...` turn public too. `yuunnmy-review` has no anonymous policy.
- Run `mc` inside the pod (`ssh myworld-srv 'sudo k3s kubectl -n myworld exec statefulset/myworld-minio -- sh -c "..."'`) and never leave an alias there. `HOME` is `/tmp`, so a plain `mc alias set` writes the keys to `/tmp/.mc/config.json`, which stays until the pod restarts. Inside one `sh -c`: `export MC_CONFIG_DIR=/tmp/mc-$$`, make that folder, set `trap 'rm -rf "$MC_CONFIG_DIR"' EXIT` and `trap 'exit 1' INT TERM HUP PIPE` so it is removed even when the reader of the output goes away first, pass the two keys from the pod's own environment to `mc alias set <alias> http://localhost:9000` on standard input (two lines, so they are not command arguments), run the commands. `k8s/minio-buckets.sh` does exactly this, and removes a folder that an earlier killed run left behind. Never print a key, and never print object names of real photos: counts and sizes only.
- The data is on the server's main disk. A CronJob copies every bucket to the server's second disk each day ("Daily backup to the second disk" below). There is no backup off the server yet. The PVC lives on the same disk as everything else, so it is not a backup by itself. Deleting the PVC deletes the data (`local-path` reclaim policy is `Delete`): never delete the PVC or the namespace without checking that the last backup succeeded. To copy by hand to the PC, open `ssh -L 9000:localhost:9000 myworld-srv 'sudo k3s kubectl -n myworld port-forward svc/myworld-minio 9000:9000'` and run `mc mirror` from the PC into a local folder.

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

### Daily backup to the second disk (T-61b)

CronJob `myworld-minio-backup` copies every bucket and the server's DB dumps to the server's second disk once a day. It protects against a failed main disk and a deleted MinIO volume. It does not protect against losing the server (below).

| | |
|---|---|
| When | Every day 04:30 KST (`k8s/34-minio-backup.yaml`). Clear of the 03:30 jobs (auth icon cleanup, the nightly CI run), MinIO's lifecycle scan at 09:00 KST, and deploy hours |
| What | Every bucket MinIO lists, current objects only, plus `~/backups` on the server (DB dumps, manifest copies) |
| Where | The folder `myworld-backup` on the second disk, mounted at `/mnt/myworld-disk2`. Nothing else on that disk is read or written |
| Logic | `k8s/minio-backup.sh`, carried in ConfigMap `myworld-minio-backup-script`. `k8s/minio-backup.test.sh` tests it with a fake `mc` (`bash k8s/minio-backup.test.sh`, no network; slow on Windows, about 35 minutes), and `k8s/minio-buckets.test.sh` tests the backup key commands the same way |
| Key | `myworld-minio-backup-secret`: MinIO user `myworld-backup` with policy `myworld-backup-read` (get and list on all buckets, no write, no delete, no admin, and a Deny so the key cannot make access keys of its own or change its own secret). It also reads noncurrent versions and deleted objects of versioned buckets: on this MinIO that cannot be taken away from a read-only key alone |
| Tool | `mc` from the MinIO image already on the server, driven by the script. No new image, nothing installed on the server |

Inside `myworld-backup`:

| Path | Holds |
|---|---|
| `.myworld-backup-disk` | Marker file the owner made when mounting. Without it the script writes nothing and fails |
| `buckets/<bucket>/data/<key>` | The same objects as the bucket's current ones |
| `buckets/<bucket>/deleted/<key>` | Objects that disappeared from the bucket, waiting 30 days to be removed |
| `buckets/<bucket>/state/` | `etags.tsv` (what was copied), `deleted.tsv` (when each object was moved to `deleted/`) |
| `db-dumps/` | Copy of the server's `~/backups`. Nothing is ever removed from this copy: the repository defines no retention rule for dumps |
| `state/` | `last-success`, `last-failure`, `history.log` (one line a run: time, object count and bytes of source and copy per bucket), `lock/`, `clock` (the time of the last run whose clock was trusted), `clock.pending` |

What a run does and how it fails:

- **All buckets.** The bucket list is read from MinIO each run and the key's policy covers `arn:aws:s3:::*`, so a new bucket is backed up without a change here.
- **Current versions only.** `yuunnmy-review` is versioned, but noncurrent versions are not copied. An object whose latest version is a delete marker counts as deleted. When an object is overwritten, the copy is overwritten too and the old content is not kept on the second disk (MinIO's versioning keeps it for 30 days on the main disk).
- **Deleted objects stay 30 days.** An object missing from the bucket is moved from `data/` to `deleted/` on the first run that sees it missing, and removed from `deleted/` on the first run 30 days after that move (`RETAIN_DAYS` in the script; the script does this, not a feature of `mc`). The 30 days are counted from that run, not from the moment of the delete, and by the wall clock, whether or not the backup ran in between. If the same key comes back within the 30 days, `data/` gets the new content and the old content stays in `deleted/` until its own date. If it is deleted again, the newer content replaces the older one in `deleted/` and the 30 days start again. **So a photo deleted by a user, or by the cleanup after a withdrawal, is gone from the copy too about 30 days later, and until then it exists on the second disk.**
- **A wrong clock never removes.** `state/clock` holds the time of the last run that trusted its clock, and it never goes back. A run whose clock is earlier than that removes nothing from `deleted/` and stamps what it moves with `state/clock`. A run whose clock is more than 3 days ahead of it (`CLOCK_JUMP_DAYS`: a long pause, or a wrong clock) removes nothing either and only notes the time in `clock.pending`. A run at least 12 hours later (`CLOCK_SETTLE_SECONDS`) that continues from there trusts the clock again, so after a long pause removal starts one run late. A closer rerun, such as the Job's retry the same night, trusts nothing and leaves `clock.pending` as it was. A recorded move time is never replaced by an earlier one. Such a run still succeeds, prints a `주의:` line, and its success line carries `지우기건너뜀=시계`: if that shows on two runs in a row, check the server's clock and tell the owner. Known limits: a wrong future clock that lasts through two runs more than 12 hours apart is trusted, a clock up to 3 days ahead removes that much early, and an object moved during a run with a future clock waits until 30 days after that future time.
- **The listing is read twice.** A bucket's listing is trusted only when two reads in a row are the same (a third read is tried once). Otherwise nothing in that bucket's copy is moved and the run fails, so a listing cut short with exit code 0 does not send live objects to `deleted/`. Known limit: a listing that is cut at the same place every time is not caught. Its objects go to `deleted/`, not away, and come back to `data/` on the next good run.
- **Keys are checked before a path is built.** A key with an empty segment, a `.` or `..` segment, a leading or trailing `/`, a backslash, a control character, a segment over 255 bytes, or a JSON escape the script cannot decode is never written, and the run fails: one such object makes that bucket's backup fail every day until the object is renamed or removed, so tell the owner. A listing line that does not match the exact field order `mc ls --json` prints fails the bucket before anything is moved.
- **NTFS.** The disk is mounted with ntfs-3g without `windows_names`, so a key with a character Windows forbids (`: * ? " < > |`, a trailing dot or space, a reserved name such as `NUL`) is stored as it is, readable from Linux and not from Windows. Keys that differ only in case are both stored (ntfs-3g is case-sensitive). The log counts both kinds. A key that is a file and also a folder of other keys cannot be stored and fails the run. The script relies on no owner, mode, or link inside the disk, and it never writes through a symbolic link placed in the copy: if the target or a folder above it is a link, that write is refused and the run fails. On 2026-12-25 production had none of these keys.
- **Partial failure is failure.** If a listing, a read, a write, or the final count and byte comparison of any bucket or of the dumps fails, the run still does the rest, then exits non-zero and writes no success record. A bucket that lists as empty while its copy holds 10 or more objects (`EMPTY_GUARD_MIN`) is not touched and fails the run: a bucket that was lost and recreated empty must not empty the copy. If the bucket was emptied on purpose, what happens to its copy is the owner's decision.
- **No names in the log.** Counts and bytes only. Object and dump file names never appear in pod logs.

Why two containers, and why root: the disk is mounted root-only (`uid=0,gid=0,umask=077`; NTFS has no owners, so one folder cannot be opened to another user and `fsGroup` does nothing on `hostPath`), so the `backup` container runs as uid 0 with every capability dropped, no privilege escalation, a read-only root file system, no host network or PID, and no service account token. Its only host path is the backup folder. A root without capabilities cannot read another user's `600` files, and the dumps are exactly that, so the init container `stage-dumps` runs as the server account's uid, reads `~/backups` read-only, and copies it into an `emptyDir` with mode `644`. `DAC_READ_SEARCH` would have let root read them directly, but it also opens `open_by_handle_at`, a known way out of a container, so it is not given. The account's home, uid, and gid are read from the server when the manifest is applied and are not in the repository.

When the disk is missing: it is mounted `nofail`, so a boot without it is silent. The only signals are the `hostPath` type `Directory` (the pod stays in `ContainerCreating` with a `FailedMount` event and the Job fails after 2 hours) and the marker file check. The empty mount point is locked with `chattr +i`, so nothing can be written to the main disk in its place. The disk's SATA link reset 14 times in the 15 days before 2026-12-25, recovering within a second each time: a run that hits one fails and is retried once (`backoffLimit: 1`). If failures repeat, tell the owner. Never create the folder or the marker by hand.

A missing Secret shows as `CreateContainerConfigError` and fails the same way after 2 hours.

What this does not protect against:

- **Losing the server**: fire, theft, a power surge that takes both disks, the machine itself failing. Both copies are in one machine. A copy off the server is later work.
- A compromised server or cluster: anything that can run a root pod can reach the copy.
- Content overwritten in place (kept only by versioning on the main disk), and anything uploaded after the last run.
- MinIO's own users, policies, and bucket settings. They are not in the copy: recreate them with `k8s/minio-buckets.sh` and the app-key procedure.
- The databases. They are not on this server, and `db-dumps/` only holds the dumps someone took by hand before deploys. The daily database backup is a separate CronJob ("Daily database backup" below).

Deleting the PVC still deletes MinIO's data at once (`local-path` reclaim policy `Delete`). The copy makes that recoverable up to the last run, not harmless.

#### Check that the backup is running

Part of every deploy check. The last success must be less than two days old:

```bash
last=$(ssh myworld-srv "sudo k3s kubectl -n myworld get cronjob myworld-minio-backup -o jsonpath='{.status.lastSuccessfulTime}'")
if [ -n "$last" ] && [ $(( $(date -u +%s) - $(date -u -d "$last" +%s) )) -lt 172800 ]; then echo "backup ok: last success $last"; else echo "BACKUP NEEDS A LOOK: last success ${last:-never}"; fi
ssh myworld-srv 'sudo k3s kubectl -n myworld get jobs -l app=myworld-minio-backup'
ssh myworld-srv 'sudo k3s kubectl -n myworld logs job/<job name> --all-containers --tail=40'
ssh myworld-srv 'sudo k3s kubectl -n myworld exec -i statefulset/myworld-minio -- sh -s -- backup-key-status' < k8s/minio-buckets.sh
```

A good run ends with a line starting `백업 성공:` in which every bucket has the same count and bytes for `원본` (source) and `사본` (copy). A failed run prints `✗` lines that say what failed, without names. `backup-key-status` must end with "확인 통과": it also fails when a key exists under the backup user, and then the key is rotated as below. A successful Job made by hand also updates `lastSuccessfulTime`, so to see that the schedule runs, look for the scheduled runs in the Job list. Sending a failure to the notify service as a system notification is later work: until then this check is the alarm.

#### Install (once), and rotate the key

The owner mounts the disk as root first (`/mnt/myworld-disk2`, the folder `myworld-backup`, the marker file). **If a step fails or its output is not what the step says, stop there.**

1. Read the state: `findmnt` shows the mount, and `status` gives the object counts to compare later.

   ```bash
   ssh myworld-srv 'findmnt -no FSTYPE,OPTIONS /mnt/myworld-disk2'
   ssh myworld-srv 'sudo k3s kubectl -n myworld exec -i statefulset/myworld-minio -- sh -s -- status' < k8s/minio-buckets.sh
   ```

2. **Stop and confirm with the user**: what will be created (a MinIO user, a Secret, a ConfigMap, a CronJob) and that the first run copies every object to the second disk.
3. Make the key. `backup-key` creates the user and the policy, withdraws every temporary key under the user, checks with the new key that listing and reading work and that a write, a delete, admin commands, making or listing a service account, and changing its own secret are refused, then prints the two `KEY=value` lines on standard output only. They go straight into the Secret on the server and never reach the PC's screen. Take the whole standard error output: it says which checks passed.

   ```bash
   ssh myworld-srv 'sudo k3s kubectl -n myworld delete secret myworld-minio-backup-secret --ignore-not-found'
   ssh myworld-srv 'keys=$(sudo k3s kubectl -n myworld exec -i statefulset/myworld-minio -- sh -s -- backup-key) && printf "%s\n" "$keys" | sudo k3s kubectl -n myworld create secret generic myworld-minio-backup-secret --from-env-file=/dev/stdin' < k8s/minio-buckets.sh
   ssh myworld-srv 'sudo k3s kubectl -n myworld describe secret myworld-minio-backup-secret'
   ssh myworld-srv 'sudo k3s kubectl -n myworld exec -i statefulset/myworld-minio -- sh -s -- backup-key-status' < k8s/minio-buckets.sh
   ```

   The first command must end with "백업 전용 키 확인 통과" and `secret/myworld-minio-backup-secret created`. `describe` must show `BACKUP_ACCESS_KEY: 14 bytes` and `BACKUP_SECRET_KEY: 40 bytes` (it prints sizes, not values). Never run `backup-key` without the pipe into `kubectl create secret`, and never print the Secret's data. Running these four commands again rotates the key: `backup-key` sets a new secret key each time, so the old Secret must be deleted first, as the first line does. `backup-key-status` also fails when the user has a service account or a temporary key under it (there must be none). If it does, tell the owner and run these four commands again: `backup-key` withdraws the temporary keys and sets a new secret. If it still fails, run `backup-key-remove` (it withdraws them and removes the user with every key under it) and make the key again. **To change the backup key's secret, or when the key may have leaked, never change it with `mc` directly: always use `backup-key`, which withdraws the keys under the user before it issues the new one.** A temporary key made with that key can live as long as 365 days, so after changing the secret with `mc` alone, a temporary key made earlier can keep reading for that long. MinIO's policy cannot stop keys from being issued under the user, so they are withdrawn when the key is issued again or removed, and `backup-key-status` detects them.
4. Preview, then apply the ConfigMap and the CronJob. `kubectl diff` exits 1 when there is a difference, which is expected the first time.

   ```bash
   ./k8s/minio-backup-apply.sh --remote myworld-srv --render | ssh myworld-srv 'sudo k3s kubectl diff -f -'
   ./k8s/minio-backup-apply.sh --remote myworld-srv
   ssh myworld-srv 'sudo k3s kubectl -n myworld get cronjob myworld-minio-backup'
   ```

   Never paste the `--render` output into a PR, a document, or a report: it holds the server account's home path and uid. From then on `./k8s/deploy.sh --remote myworld-srv --apply` runs the same apply as its last step, so a changed script reaches the cluster with the next full deploy. Without the Secret it skips with one line.
5. Run the first backup by hand and read its whole log.

   ```bash
   ssh myworld-srv 'sudo k3s kubectl -n myworld create job --from=cronjob/myworld-minio-backup myworld-minio-backup-first'
   ssh myworld-srv 'sudo k3s kubectl -n myworld wait --for=condition=complete job/myworld-minio-backup-first --timeout=3600s'
   ssh myworld-srv 'sudo k3s kubectl -n myworld logs job/myworld-minio-backup-first --all-containers'
   ```

   It must end with `백업 성공:`. For each bucket `원본` and `사본` must be equal, and the counts must match step 1's `status` (unless a user uploaded or deleted in between). `stage-dumps` must say how many dump files it staged and `db-dumps` must show the same number. On every install also look for these two in the logs: the init container reads the `600` dumps as the server account, and the root container without capabilities writes to the `hostPath` (a FUSE mount). If `wait` times out, `kubectl -n myworld describe job` and `describe pod` say why (a missing disk or Secret shows there).
6. Restore test (below).
7. The next day, run the check above: the scheduled run must have succeeded. Put the three results (first backup, restore test, next day's run) in the deploy report.

#### Restore test

A made-up object goes through the whole path: upload, backup with the backup key, restore from the copy, compare, clean up. No real photo is read. It runs as a Job with the MinIO root credentials, because the backup key cannot write.

```bash
./k8s/minio-backup-apply.sh --remote myworld-srv --restore-job restore-test | ssh myworld-srv 'sudo k3s kubectl apply -f -'
ssh myworld-srv 'sudo k3s kubectl -n myworld wait --for=condition=complete job/myworld-minio-restore --timeout=3600s'
ssh myworld-srv 'sudo k3s kubectl -n myworld logs job/myworld-minio-restore'
ssh myworld-srv 'sudo k3s kubectl -n myworld delete job myworld-minio-restore'
```

It uploads `ops-restore-test/backup-probe-<n>.txt` to `yuunnmy-review`, runs the bucket backup, checks the copy's sha256, uploads the copy to `ops-restore-test/restored-<n>.txt`, reads it back and checks the sha256 again, then removes every version and delete marker under `ops-restore-test/` and the test files in the copy. It must end with "복구 시험 통과: 개수가 시작과 같다", with the same object, version, and copy counts at the start and the end. `purge-versions` is never part of this. If the Job was killed halfway, run `clean-test` from `k8s/minio-buckets.sh`, then run the restore test again: it removes what the earlier test left in the copy. Always delete the Job after reading its log (a forgotten one removes itself after 7 days, `ttlSecondsAfterFinished`).

#### Restore after a loss

For a lost or emptied bucket. The copy is as old as the last successful run.

1. **Suspend the CronJob first**, so no run sees the damaged bucket:

   ```bash
   ssh myworld-srv "sudo k3s kubectl -n myworld patch cronjob myworld-minio-backup -p '{\"spec\":{\"suspend\":true}}'"
   ```

2. **Stop and confirm with the user.** Say which bucket, how old the copy is (`history.log`'s last line is in the last Job's log), and that objects uploaded after it are lost.
3. Bring MinIO back if the volume was lost (apply `k8s/26-minio.yaml`), then recreate what the copy does not hold: the bucket with versioning and rules (`apply yuunnmy-review` of `k8s/minio-buckets.sh`; for `myworld-files`, `mc mb` and the `icons/` anonymous policy above), the app keys, and the backup key (Install step 3).
4. Count, then restore. The first run prints how many objects are in the copy and not in the bucket and changes nothing. The second, with that number at the end, uploads exactly those. It never overwrites an object the bucket already has, and it does not take anything from `deleted/`.

   ```bash
   ./k8s/minio-backup-apply.sh --remote myworld-srv --restore-job restore yuunnmy-review | ssh myworld-srv 'sudo k3s kubectl apply -f -'
   ssh myworld-srv 'sudo k3s kubectl -n myworld wait --for=condition=complete job/myworld-minio-restore --timeout=3600s'
   ssh myworld-srv 'sudo k3s kubectl -n myworld logs job/myworld-minio-restore'
   ssh myworld-srv 'sudo k3s kubectl -n myworld delete job myworld-minio-restore'
   ./k8s/minio-backup-apply.sh --remote myworld-srv --restore-job restore yuunnmy-review <count> | ssh myworld-srv 'sudo k3s kubectl apply -f -'
   ```

   Wait, read the log, and delete the Job again. It must end with "사본에서 <count> 개를 버킷 yuunnmy-review 에 올렸다".
5. Check the service with a test account (open a photo), compare `status` with the copy's counts, then resume the CronJob (`"suspend":false`) and run one backup by hand. That run reads every restored object again (a restored object gets a different ETag), which is expected.

An object deleted less than 30 days ago is in `deleted/`, not `data/`. Putting one back is the owner's decision (it may be a photo a user deleted on purpose) and needs root on the server to move the file from `deleted/` to `data/` before a restore. Dumps in `db-dumps/` are read the same way, by root on the server.

#### Remove

```bash
ssh myworld-srv 'sudo k3s kubectl -n myworld delete cronjob myworld-minio-backup'
ssh myworld-srv 'sudo k3s kubectl -n myworld delete configmap myworld-minio-backup-script'
ssh myworld-srv 'sudo k3s kubectl -n myworld exec -i statefulset/myworld-minio -- sh -s -- backup-key-remove' < k8s/minio-buckets.sh
ssh myworld-srv 'sudo k3s kubectl -n myworld delete secret myworld-minio-backup-secret'
```

With the Secret gone, `deploy.sh --apply` skips the backup again. The copy stays on the disk until the owner removes the folder as root. Confirm with the user before any of this.

Verified on a local MinIO from the production image (one container, every capability dropped, read-only root file system): `run`, the 30-day removal with shifted dates, `restore-test`, `restore`, the empty-bucket guard, a refused key, a missing marker as uid 0, `stage-dumps` as another uid reading `600` files that root without capabilities could not read, and `backup-key`, `backup-key-status`, `backup-key-remove`, a key rotation, that the key cannot make a service account or change its own secret (without the Deny it could), and that `backup-key` and `backup-key-remove` withdraw the keys under the user. Known limit: a downloaded object is compared with the listing by size only, not by hash. Verified on production: a root without capabilities writing to the `hostPath`, the init container reading the `600` dumps, that the dumps fit in the 4Gi `emptyDir`, the schedule with `timeZone` (it really started at 04:30 KST and finished in 9 seconds, on a day with no new photo to copy), the first full backup in 56 seconds (about 1 GB), a restore test of one made-up object, that a Job made by hand also updates `lastSuccessfulTime`, and making the Secret from standard input with `kubectl create secret --from-env-file=/dev/stdin`. Not seen yet: the delayed removal and the retry, whether ntfs-3g stores names with forbidden characters (the container test was not on NTFS; if it does not, the count comparison fails the run), and keys that differ only in case.

### Daily database backup (T-166)

CronJob `myworld-db-backup` dumps the database of every service once a day, encrypts each dump, and keeps it on the second disk. It brings back plans, investments, blog posts, reviews, and accounts up to the last run. Like the photo copy, it does not protect against losing the server.

| | |
|---|---|
| When | Every day 03:00 KST (`k8s/36-db-backup.yaml`). The Job is failed at 04:10 at the latest, before auth's cleanup (04:20) and the photo backup (04:30) |
| What | `pg_dump -Fc` of auth, portfolio, invest, plan, blog, yuunnmy, and notify, one by one, with each service's own ConfigMap and Secret. Roles are not in it: an app account cannot dump them |
| Where | `db-daily/<service>/<service>-YYYYMMDD-HHMMSS.dump.gpg` (KST) in the folder `myworld-backup`, with a `.sha256` beside it. `db-dumps/` and the photo copy are never read or changed |
| Kept | Per service: the last 14 days that have a backup, plus the first backup of each of the last 6 months. **So data a user deleted, or that a withdrawal removed, stays in the encrypted dumps for up to about 6 months** |
| Encryption | `gpg` with a public key in ConfigMap `myworld-db-backup-public-key`. The private key is never on the server: without it nobody can read a backup, the server included |
| Logic | `k8s/db-backup.sh` in ConfigMap `myworld-db-backup-script`. `k8s/db-backup.test.sh` tests its rules with a fake `pg_dump`, and `k8s/db-backup-restore.test.sh` runs the real manifest in a temporary kind cluster in CI (`db-backup` workflow): dump, encrypt, decrypt, restore into a new server, compare every row. `k8s/db-backup-ntfs.test.sh` runs `store` on an NTFS disk like the second one |
| Image | The official `postgres:14-bookworm`, pinned by digest. It has `pg_dump` of the server's version and `gpg`, so no image is built |

How it works:

- **Two containers.** `dump` (not root) has the database passwords and never sees the disk. `store` (uid 0 without capabilities, because the disk is root-only) sees only encrypted files. A NetworkPolicy lets the pod reach the database and the cluster DNS, nothing else, and nothing reaches the pod.
- **No plain dump is ever a file.** `pg_dump` is piped into `gpg`, and `pg_restore` reads the same stream (`--list` and from start to end). Encrypted files wait in an `emptyDir` (4Gi at most) that goes away with the pod. If the encrypted dumps outgrow it, the pod is evicted and the Job fails: raise `sizeLimit`.
- **A half-written file never looks whole.** It is written as `.incoming`, flushed, its hash is checked, and only then is it renamed.
- **One failure does not stop the rest.** Each failed service is a `✗` line, the others are still stored, and the Job ends as failed. A table or sequence the account cannot read, a database without tables, a missing Secret, and a dump longer than 8 minutes all count as failures. A dump that hangs is not waited for: after 8 minutes it is logged as `시간 초과` (timed out), the next service starts, and a result that comes late is never stored. The Job is retried once, from the start, so a day can have two files.
- **Old files go only after a new one is stored**, per service, at most 3 a run, counted by days that exist and not by age. A wrong clock or a long pause cannot remove them in bulk. When a file with a later date than the new one exists, nothing is removed and a `주의:` line says so on every run: check the clock, then the owner removes the wrongly dated file as root. Files with other names are not counted or removed.
- **A backup that suddenly shrank is a failure.** When the new file is smaller than half of the largest daily backup still kept for that service, the new file stays, nothing of that service is removed, and the Job fails every day until someone looks. Tables that are there but empty look like this. Files kept only as the first of a month are not compared. Known limit: when a database is small, most of its dump is structure, so losing its rows may not halve it. A slow loss, a little every day, is not caught either: a new file is compared only with the daily ones still kept.
- **Marker and lock.** The marker file `.myworld-backup-disk` is shared with the photo backup and only read. The lock is its own (`db-daily/state/lock`), because the two never write the same folder. It is a kernel file lock (`flock`), so it is gone the moment a run dies, however it dies, and a wrong clock does not matter. The empty file `lock` always stays.
- **The log** has service names, sizes, times, the failed step, and the fingerprint of the public key. `last-success` and `history.log` have the fingerprint too, so it is known which key opens which backup.

#### Make the key (once, on the owner's PC)

In Git Bash, which has `gpg`. The first line makes a new folder for `gpg`, so the default `gpg` folder's settings do not matter. Use a passphrase. The key must not expire: an expired key stops the backup.

```bash
mkdir -p ~/myworld-db-key/gnupg && cd ~/myworld-db-key && export GNUPGHOME=~/myworld-db-key/gnupg
gpg --quick-generate-key 'myworld db backup' default default never
gpg --fingerprint 'myworld db backup'
gpg --armor --export 'myworld db backup' > myworld-db-backup.pub.asc
gpg --armor --export-secret-keys 'myworld db backup' > myworld-db-backup.sec.asc
```

Keep `myworld-db-backup.sec.asc` and its passphrase in two places that are not the server, then delete the file from `~/myworld-db-key`. The folder `gnupg` there keeps one more copy of the key, locked with the passphrase: run `gpg --decrypt` with the same `GNUPGHOME` when restoring. **If every copy or the passphrase is lost, no backup can be opened.** Only `myworld-db-backup.pub.asc` goes to whoever applies it. Neither file is committed. When the key is changed, keep the old private key until every backup made with it is gone (about 6 months).

#### Install, change, check

1. Confirm with the user, then preview and apply. The script reads the database address from the services' ConfigMaps, refuses a file with a private key, and prints the key's fingerprint: compare it with the one above. Never paste the `--render` output anywhere: it has the address.

   ```bash
   ./k8s/db-backup-apply.sh --remote myworld-srv --render | ssh myworld-srv 'sudo k3s kubectl diff -f -'
   ./k8s/db-backup-apply.sh --remote myworld-srv --public-key myworld-db-backup.pub.asc
   ```

2. Run the first backup by hand and read its whole log. It must end with `DB 백업 성공:` and `서비스=7`, and `키지문=` must be the fingerprint of the key the owner made (`gpg --fingerprint` prints it with spaces).

   ```bash
   ssh myworld-srv 'sudo k3s kubectl -n myworld create job --from=cronjob/myworld-db-backup myworld-db-backup-first'
   ssh myworld-srv 'sudo k3s kubectl -n myworld wait --for=condition=complete job/myworld-db-backup-first --timeout=4200s'
   ssh myworld-srv 'sudo k3s kubectl -n myworld logs job/myworld-db-backup-first --all-containers'
   ```

3. Restore one service into an empty database that is not production (below), and look at the next day's scheduled run.

`deploy.sh` does not apply this. After `k8s/db-backup.sh` or `k8s/36-db-backup.yaml` changes, or the database address changes, run the script again without `--public-key`. A new service with a database must be added to the two scripts and the manifest: `k8s/db-backup.test.sh` fails until it is.

Part of the morning check. The last success must be less than two days old:

```bash
last=$(ssh myworld-srv "sudo k3s kubectl -n myworld get cronjob myworld-db-backup -o jsonpath='{.status.lastSuccessfulTime}'")
if [ -n "$last" ] && [ $(( $(date -u +%s) - $(date -u -d "$last" +%s) )) -lt 172800 ]; then echo "db backup ok: last success $last"; else echo "DB BACKUP NEEDS A LOOK: last success ${last:-never}"; fi
ssh myworld-srv 'sudo k3s kubectl -n myworld get jobs -l app=myworld-db-backup'
ssh myworld-srv 'sudo k3s kubectl -n myworld logs job/<job name> --all-containers --tail=40'
```

- Do not only look at whether the Job ended: find the `DB 백업 성공:` line.
- When a `주의:` line about `BACKUP_ACCEPT_SMALLER` appears, fix or remove the value.
- `키지문=` in the last line must be the fingerprint of the key the owner made.
- **"절반보다 작다" (smaller than half)**: first find out why. Count the rows of the service's main tables. If data was lost, stop the service and restore: the older backups are all still there. If the data was reduced on purpose, name the service and the first day of the smaller backups. Backups before that day are no longer compared, and the next run removes old files as usual:

  ```bash
  ssh myworld-srv 'sudo k3s kubectl -n myworld set env cronjob/myworld-db-backup -c store BACKUP_ACCEPT_SMALLER=<service>=<YYYYMMDD>'
  ```

  For several services, quote them with a space between. If that day also has a large file, use the next day. A day that does not exist or is later than tomorrow (KST) is not used: a `주의:` line says so and the sizes are still compared. The value can stay: a further drop after that day is still caught. The next `db-backup-apply.sh` empties it, which is fine once the larger backups are gone (about two weeks); if they are not, the Job fails again and the value is set again.
- Avoid deploys with a migration around 03:00: an `ALTER TABLE` waits until the running dump of that service ends.

#### Restore a database

**Stop and confirm with the user first**: which service, which backup, and that everything written after it is lost. Restore into a new empty database, never over the damaged one.

1. Suspend the CronJob (`"suspend":true`, as for the photo backup) and stop the service (`scale deploy/myworld-<service> --replicas=0`).
2. As root on the server, copy the chosen file and its `.sha256` out of `db-daily/<service>/`, bring them to the PC that has the private key, and check them: `sha256sum -c <file>.sha256`.
3. As the database administrator, make what the dump does not have: the service's login role with its password (only if the server was lost), and an empty database it owns.

   ```sql
   CREATE ROLE <account> LOGIN PASSWORD '<password>';
   CREATE DATABASE <new database> OWNER <account> ENCODING 'UTF8' TEMPLATE template0;
   ```

   The dump does not have the database's encoding or settings made with `ALTER DATABASE ... SET` and `ALTER ROLE ... SET`. If there were any, set them again.

4. Decrypt and restore as that account, with `pg_restore` 14 or later. The plain dump never becomes a file. `--single-transaction` leaves the database empty if anything fails. Do not add `-j`: it cannot read from a pipe. With `pipefail` the command also fails when only `gpg` failed: check `echo $?` is 0. `GNUPGHOME` is the folder the key was made in. On another PC, make an empty one the same way and put the kept key in it first: `gpg --import myworld-db-backup.sec.asc`.

   ```bash
   set -o pipefail
   export GNUPGHOME=~/myworld-db-key/gnupg
   gpg --decrypt <file> | pg_restore --no-owner --no-privileges --exit-on-error --single-transaction -h <host> -p <port> -U <account> -d <new database>
   ```

   `--no-owner --no-privileges` makes the account own everything, which is what the services need. Rights given to any other role must be given again.
5. Compare row counts of the main tables with what is expected, then point the service at the new database: rename the databases, or change the ConfigMap.
6. **plan: match the database and the storage before starting it.** plan's cleanup runs as soon as it starts and deletes the sources of event extractions (`plan/extractions/`) that are older than a day and have no row. With an older database, every source uploaded after the dump is one of those. Before starting plan, copy the newer files somewhere else, or bring the bucket to the same time as the dump ("Restore after a loss" above). Day photos and gifticons uploaded after the dump are not deleted, but no row points to them, so nobody sees them. Photos deleted after the dump have rows and no file: look in `deleted/` of the photo copy. The same goes for yuunnmy's review photos.
7. Accounts that withdrew after the dump are back in it. List them for the owner before opening the service: their data has to be deleted again.
8. Start the service, check it with a test account, resume the CronJob, and run one backup by hand.

If all databases were lost, restore auth first.

#### Remove

```bash
ssh myworld-srv 'sudo k3s kubectl -n myworld delete cronjob/myworld-db-backup networkpolicy/myworld-db-backup configmap/myworld-db-backup-script configmap/myworld-db-backup-public-key'
```

The files stay on the disk until the owner removes `db-daily/` as root. Confirm with the user before any of this.

## Secrets

- Production secrets live only in the server's cluster, with a backup in the owner's password manager. Manage them with `~/myworld/myworld-secrets.sh` on the server (`status` shows which keys are filled without printing values, `set` asks for external keys, `rotate` regenerates internal keys). Never print a value into the chat.
- `k8s/01-secrets.example.yaml` is an empty template that lists every key. `deploy.sh --apply` applies `k8s/01-secrets.local.yaml` (ignored by git) only when it exists and otherwise leaves cluster secrets alone.
- No secret, password, key, or remote host goes into code or a default value (`${VAR:default}`, `|| 'default'`). Defaults point at the local stack or are empty.
- Mail secrets (`myworld-mail-secret`) follow [`docs/how-to/send-email.md`](../../../docs/how-to/send-email.md).
- Install the self-hosted runner with `./scripts/setup-runner.sh <GitHub PAT>`. Keep the PAT out of shell history.
