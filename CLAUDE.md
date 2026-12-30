# CLAUDE.md

myworld is one platform where a single account uses the auth, portfolio, invest, and plan services. Spring Boot microservices (Gradle multi-module) and React web apps (npm workspaces) live in this repository and deploy to the owner's k3s cluster.

Work the zstack way with `/zstack:zemnnni-mode`. Shared principles, playbooks, language packs, and pstack's skills all live in the zstack plugin, declared in `.claude/settings.json` with auto-update. This file holds only facts about this repository and its rule table. A Korean translation is in `CLAUDE.ko.md`. Install zstack once per machine:

```bash
/plugin marketplace add so01057/AI-REPO
/plugin install zstack@zstack
```

## Stack packs

| Language | Where | Lint pack | Conventions skill |
|---|---|---|---|
| Java / Spring Boot | `myworld-*/` | `scripts/lint/packs/spring.mjs` | `zstack:spring-conventions` |
| React / Vite | `apps/` | `scripts/lint/packs/react.mjs` | `zstack:react-conventions`, `zstack:design-system` |

## Before you finish

```bash
npm run verify          # lint + Java, Go, web, and autopost checks for the units changed since main (VERIFY_ALL=1 for everything)
npm run verify:lint     # conventions + React hook order (needs npm ci) + local production DB guard self-test, no network or Docker, a few seconds
npm run verify:e2e      # local stack + gateway smoke flows + integration tests of the changed Go modules and auth + the web apps changed since main at desktop and phone width, light and dark (E2E_SCREENS_ALL=1 for every app), a few minutes when the stack is up
npm run verify:full     # verify + verify:e2e: the exit condition of unattended runs
```

- Never say "done" without verify output. If an API, auth, data, or screen behavior changed, `npm run verify:e2e` evidence (the `verify-myworld` skill) must exist before merge. Working alone, run it yourself. In an Orca team run ([`docs/how-to/orca-bot-team.md`](docs/how-to/orca-bot-team.md)), the developer worker stops at `npm run verify` and never uses Docker; a separate verifier worker judges from the CI `verify:full` run of the same head commit and its `verify-evidence*` artifacts, links them on the PR, and uses local Docker only for what GitHub cannot check. A passing CI run alone is not a `PASS`. Add a smoke step for a new endpoint.
- verify checks only what merging the branch would change on `origin/main` (the difference between the tip of `origin/main` and the result of merging `HEAD` into it, plus uncommitted and untracked files), and prints what it picked, what it skipped, and why at the top. A moved or deleted file counts for the unit it left as well. A branch behind `main` or with more than one merge-base (a criss-cross merge) is picked the same way, and a branch that conflicts with `main` runs everything. In CI a PR run does not trust the merge commit GitHub hands out, which can be built on an old `main`: the `verify-plan` job fetches `origin/main`, merges the PR head onto it, and every split job checks that same tree. A conflict fails the run. `scripts/verify-scope.mjs` picks: a Go service or Gradle module folder runs that module, an app folder runs that app, and shared code (`go-common`, `go.work`, `myworld-common`, root Gradle files, `apps/myworld-ui-common`, root npm files) runs its whole language. `.github/`, `scripts/` (except the smoke and screen scripts), and any path the rules do not know run everything. Docs, `k8s/`, and `myworld-stt/` (an image folder with no code of ours: `.github/workflows/stt-image.yml` builds and tests it in PRs that change it) alone run lint only. Lint always reads the whole repository. The stack and gateway smoke run for all services whenever a service, screen, or smoke script changed. Run everything with `VERIFY_ALL=1 npm run verify` (or `verify:full`); preview the pick with `node scripts/verify-scope.mjs`.
- The local stack (`npm run stack:up`) runs everything against a local database. It never touches the remote database or production domains.
- Convention violations are blocked by the Stop hook and pre-commit. Fix them the way the message says.
- The Go services keep their database tests in `internal/app/app_integration_test.go`, which `verify:e2e` runs. auth (Java) keeps its own in tests tagged `postgres`, which `verify:e2e` runs with the Gradle task `postgresTest`. Add a unit test next to any logic you change.
- When the autopost app (`apps/myworld-yuunnmy-autopost`) changed, `npm run verify` also runs its pytest in a temporary venv, and skips it with one line when Python 3 is missing. CI runs it in the `autopost` job, on 4 processes, only when that app's folder changes.
- Build output (`apps/*/dist`) is not committed. App Dockerfiles build from source, and verify builds into a temporary folder.

## Clean up after checking

When a local check or a production image build ends, clean up right away, whether it passed or failed. Docker Desktop on this machine is shared by several agents.

1. `npm run stack:down`, then `docker ps` to confirm no myworld container is left.
2. Export the containers, images, and buildx builders you made for checks or builds, then delete them. Give such containers `--label myworld.checkout=$PWD` so `stack:clean` finds them.
3. Stop every process you started: dev servers, `go run`, java and gradle, node, Playwright browsers, `kubectl port-forward`.
4. Tell whoever owns the Docker queue (`myworld-verifier` in an Orca team run) "스택 반납" when done. Stop Docker Desktop only when it says to (`docker desktop stop`, or end the Docker Desktop process if that fails).
5. A worker lists what it cleaned up in its final report.

`npm run stack:clean` does steps 1 to 3 for this checkout in one go: it runs `stack:down`, removes this stack's containers and containers labeled with this checkout, and stops processes on the stack and app ports that belong to this checkout. It prints what it stops first, and `--dry-run` only prints. It never touches another checkout's stack, containers unrelated to myworld, Docker's own processes, or Docker Desktop. Processes it cannot find by port, images, and builders are still yours to stop.

## Parallel worktrees (Orca)

`orca.yaml` prepares each new worktree (`scripts/orca/setup.sh`: `npm ci`, Java compile, Go modules) and stops its local stack before removal (`scripts/orca/archive.sh`). The local stack uses fixed ports, so only one checkout runs it at a time. `dev-stack.sh` records the owner and refuses `up` while another checkout's stack is running. Run `npm run stack:down` in the owner first. Gradle's build cache (`gradle.properties`) is shared between worktrees.

## Merging

CI decides merges, not the agent that wrote the code. This is a public repository. Branch protection on `main` requires a PR and passing `verify` and `secret-scan` checks, and it applies to admins too, so even the owner's token cannot push to `main`. The rules below decide which PRs merge.

- Never merge a PR yourself and never push to `main`. Open the PR from the working branch.
- To ask for a merge, add the `automerge` label. The `verify` workflow runs `bash scripts/verify.sh full`, split into jobs that run at the same time (what `npm run verify:full` runs locally; CI calls the script directly so editing the `verify` line in `package.json` does not change what CI runs. A PR can still empty the check another way: `npm ci` runs the `package.json` lifecycle scripts such as `prepare`, which can overwrite `scripts/verify.sh`. The owner's team decided not to block install scripts while those jobs have read-only permission and no secrets: whoever gives them either adds `--ignore-scripts` in the same change) for the changed units and merges only when it passes and the PR either touches no path listed in `.github/CODEOWNERS` or carries a valid `security-ok`. Right before merging, the `automerge` job reads the PR head, the base branch name, and the base tip again. If any differs from what `owner-gate`, `verify`, and `autopost-changes` judged, it does not merge, fails, and comments on the PR. When no run is waiting, remove and re-add the `automerge` label to have it judged again on the current `main` (re-running only the failed job reuses the old verdict). The few seconds left between that read and the merge are described in [`docs/how-to/orca-bot-team.md`](docs/how-to/orca-bot-team.md).
- A PR that touches a listed path (auth, gateway, SQL and `db/`, `application*.yml`, `k8s/`, `myworld-stt/`, `.github/`, the merge gate `scripts/owner-gate*.mjs`, the verify scripts `scripts/verify.sh`, `scripts/verify-scope.mjs`, and `scripts/verify-reuse.mjs` with their tests and `scripts/verify-testrepo.mjs`, the production guards `scripts/e2e-prod-guard.mjs` and `scripts/k8s-local-guard.mjs`, the hook order check `eslint.config.mjs` and `scripts/lint-hooks*.mjs`, agent settings) gets the `needs-owner` label. The gate judges the union of two file lists: the files that merging the PR would change on the base branch (the tip of the freshly fetched `origin/<base>` against the result of merging the PR head into it), and the files changed from every merge-base to the PR head. So a PR that carries a sensitive change `main` already has is still sensitive, and so is a criss-cross merge that only adds docs (it over-reports rather than misses). The gate compares paths without regard to case, and fails without a verdict when the merge conflicts or the clone is shallow. The other lint scripts and `scripts/lint-baseline.json`, `scripts/dev-stack.sh`, the smoke and screen scripts, and `package.json` are left out on purpose because feature PRs change them often; the gate does not flag a weakened one, so verification and review have to catch it. After `PASS` (and the reviewer's `REVIEW OK` for a screen PR), the verifier runs a security check with Opus: secrets and real data, weakened authentication or authorization, migration down steps and destructive changes, k8s and workflow permissions, XSS and injection, no loading of remote images. If it passes, the verifier leaves a comment whose first line is exactly `보안 점검 통과: <checked head SHA, all 40 characters>`, adds `security-ok`, then `automerge`, and CI merges. If anything fails or is unclear, nothing merges and the verifier asks the owner with `[확인]` in Needs you. CI trusts `security-ok` only when someone with write access or above added it and a comment from someone with write access has that exact first line for the current head SHA; a new push removes `security-ok` and `automerge`. Fork PRs never merge automatically. CI judges with the base branch's gate script and path list, not the PR's. Check the paths yourself with `node scripts/owner-gate.mjs origin/main`.
- The required check `verify` only collects results. `verify-plan` fixes the `main` commit to check and the number of screen jobs, `verify-units` runs everything except screens, and `verify-screens` takes the screenshots in up to 4 jobs (one per 90 expected shots, none when no screen changed), each with its own stack. `verify` always runs, checks out nothing, and passes only when every job it needs succeeded, all of them saw the same `main` and PR head, and the shots taken add up to the shots picked. A failed, cancelled, or wrongly skipped job fails it.
- A label does not verify the same commit twice. When a label event starts the workflow, the `verify-plan` job looks for an earlier run of the same head SHA whose `verify` job passed, and reuses it (only lint runs again, no screen job starts) unless `main` has since changed a unit the PR picked or shared code, or the earlier run checked a commit that is not an ancestor of `main`. "`main`" here is the `origin/main` commit the job just fetched, never the first parent of the checked-out merge commit, and each full run records the `origin/main` it checked. A cancelled, failed, or missing earlier run, a failed lookup, an unreadable `origin/main`, or a tree that is not the PR head merged onto `origin/main` means a full run. The `verify` job is never skipped, because GitHub counts a skipped required check as passing. Label events wait for a run in progress instead of cancelling it, so add the label after the run ends, and if you added it earlier, leave it alone until the waiting run ends.
- PR runs check only changed units, so the whole of `main` is checked with `VERIFY_ALL=1` every night (03:30 KST, `schedule`) and on `workflow_dispatch`, autopost pytest included. Those runs never merge anything.
- Keep sensitive changes in their own PR so the rest can merge without waiting.
- Opening PRs, adding labels, and reading CI use the GitHub CLI (`gh`), signed in to this repository. Cloud sessions have it. On a local machine, check `gh auth status` before the first PR; if `gh` is missing, install it (Windows: `winget install --id GitHub.cli`) and ask the owner to run `gh auth login`. `git push` alone does not open a PR.

## Rule table

Each rule paired with what enforces it (pstack `/correct`). When a "judgment" rule is broken twice, move it up a level (architecture → types → lint → test) and update this table. Drop a row once its mistake can no longer happen.

| Rule | Enforced by |
|---|---|
| No `//` line comments in Java | lint `java-no-line-comment` (spring pack) |
| No `@RequiredArgsConstructor` | lint `java-no-required-args-constructor` (spring pack) |
| No `@Autowired` in `src/main` | lint `java-no-autowired-in-main` (spring pack) |
| Logs start with `[ClassName]` | lint `java-log-class-prefix` (spring pack) |
| Controllers never use DAOs | lint `java-controller-no-dao` (spring pack) |
| Layers depend one way (data never imports controller/service, services never import servlet/web-binding types) | lint `java-layer-direction` (project) |
| No Lombok `@Data` | lint `java-no-lombok-data` (project) |
| No empty `catch` | lint `java-no-empty-catch` (project) |
| No `BOOLEAN` columns | lint `sql-no-boolean` (spring pack) |
| Commit subject is `type(scope): subject` | `commit-msg` hook (`.githooks/`) |
| No `npx vite` in Dockerfiles | lint `docker-no-npx-vite` (react pack) |
| Vite apps are in `workspaces` | lint `web-workspace-registered` (react pack) |
| Vite apps ship PWA files | lint `web-pwa-files` (react pack) |
| Dates use the shared `DatePicker` | lint `web-use-common-datepicker` (project) |
| React hooks run in the same order on every render, no exceptions list | root `eslint.config.mjs` (`react-hooks/rules-of-hooks`, run by `verify.sh lint` through `scripts/lint-hooks.mjs`, which also fails on a source file under `apps/` it cannot check) |
| Every app opens through the real login path (silent login, and no login) | `silent-login` and `login-none` scenes in `scripts/e2e-screens.mjs`, presence checked by `--self-test` |
| Translations match their source | lint `doc-translation-in-sync` (zstack engine) |
| No secrets in code, config, defaults, or history | lint `secret-no-literal`, `secret-no-k8s-data`, `secret-no-key-files` (zstack engine) + CI `secret-scan` |
| Only CI merges, sensitive paths merge only after the verifier's security check (`security-ok`) or the owner | branch protection on `main` + CI `verify` workflow + `owner-gate` (`.github/CODEOWNERS`) |
| verify runs the changed units, a label never re-verifies or skips the same commit | `scripts/verify-scope.mjs`, `scripts/verify-reuse.mjs` and their tests (run by lint) + nightly full run |
| Split CI jobs count as one: any failed, cancelled, or skipped part fails `verify` | `Collect split results` in `.github/workflows/verify.yml`, tested by `scripts/owner-gate.test.mjs`; shards add up to all scenes: `scripts/e2e-screens.mjs --self-test` |
| Where logic lives, how objects pass | judgment: zstack `principle-three-layer-flow` |
| Only the gateway verifies JWTs | lint `jwt-verify-only-in-gateway` (project), zstack `principle-gateway-trust` |
| Format and compute in the response | judgment: zstack `principle-thin-client` |
| Code-like values in code tables | judgment: zstack `principle-codes-in-tables` |
| ULID keys, Y/N, table prefixes, constraint names | judgment: zstack `principle-data-identity` |
| Shared UI comes from `@myworld/ui-common` | judgment: [`apps/myworld-ui-common/README.md`](apps/myworld-ui-common/README.md) |
| A PR that taught something leaves a blog draft as a PR comment; once merged, the blog service saves it as a draft and the owner publishes it in `/manage` | judgment: `myworld-blog-post` skill |

List lint rules with `node scripts/lint-conventions.mjs --list`. Existing violations are in `scripts/lint-baseline.json`. A fixed file left in the baseline fails lint, so the list only shrinks. The engine and pack rules under `scripts/lint/` are vendored. Update them with `/zstack:sync`, never by hand. Repository-only rules go in `scripts/lint/project-rules.mjs`.

## Table prefixes

| Service | Prefix |
|---|---|
| `myworld-auth` | `auth_`, `portal_` |
| `myworld-portfolio` | `pf_` |
| `myworld-invest` | `inv_` |
| `myworld-plan` | `pl_` |
| `myworld-blog` | `bl_` |
| `myworld-yuunnmy` | `yu_` |
| `myworld-notify` | `nt_` |

Add a new service's prefix here before creating its tables.

## Project skills (`.claude/skills/`)

| Skill | Use it when |
|---|---|
| `verify-myworld` | Proving a change end to end: local stack, smoke flows, screenshots, evidence. Exit condition of unattended runs |
| `myworld-local-run` | Starting services and apps locally while developing. Has the port table |
| `myworld-new-service` | Adding a backend service or a frontend app |
| `myworld-deploy` | Deploying to k3s, checking production, changing domains. Confirms with the user before rollout |
| `myworld-blog-post` | Opening a PR or finishing a long task that taught something: write it up as a dev blog post |
| `myworld-orca-orchestrate` | Running a task as parallel agents in Orca: split it into one worktree and one PR per area, supervise the workers |

Each skill has a Korean `SKILL.ko.md` beside it. Human design docs are in Korean under [`docs/`](docs/README.md).
