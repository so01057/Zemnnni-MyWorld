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
npm run verify          # lint + Java compile and tests for every module + Vite app builds, about 20 seconds
npm run verify:lint     # conventions + local production DB guard self-test, no network or Docker, a few seconds
npm run verify:e2e      # local stack + gateway smoke flows + the web apps changed since main at desktop and phone width, light and dark (E2E_SCREENS_ALL=1 for every app), a few minutes when the stack is up
npm run verify:full     # verify + verify:e2e: the exit condition of unattended runs
```

- Never say "done" without verify output. If an API, auth, data, or screen behavior changed, `npm run verify:e2e` evidence (the `verify-myworld` skill) must exist before merge. Working alone, run it yourself. In an Orca team run ([`docs/how-to/orca-bot-team.md`](docs/how-to/orca-bot-team.md)), the developer worker stops at `npm run verify` and never uses Docker; a separate verifier worker runs `verify:e2e` and leaves the evidence on the PR. Add a smoke step for a new endpoint.
- The local stack (`npm run stack:up`) runs everything against a local database. It never touches the remote database or production domains.
- Convention violations are blocked by the Stop hook and pre-commit. Fix them the way the message says.
- The Go services keep their database tests in `internal/app/app_integration_test.go`, which `verify:e2e` runs. Add a unit test next to any logic you change.
- `npm run verify` also runs the autopost app's pytest (`apps/myworld-yuunnmy-autopost`) in a temporary venv, and skips it with one line when Python 3 is missing. CI runs it in the `autopost` job only when that app's folder changes.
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
- To ask for a merge, add the `automerge` label. The `verify` workflow runs `npm run verify:full` and merges only when it passes and the PR either touches no path listed in `.github/CODEOWNERS` or carries a valid `security-ok`.
- A PR that touches a listed path (auth, gateway, SQL and `db/`, `application*.yml`, `k8s/`, `.github/`, the merge gate `scripts/owner-gate*.mjs`, agent settings) gets the `needs-owner` label. After `PASS` (and the reviewer's `REVIEW OK` for a screen PR), the verifier runs a security check with Opus: secrets and real data, weakened authentication or authorization, migration down steps and destructive changes, k8s and workflow permissions, XSS and injection, no loading of remote images. If it passes, the verifier leaves a comment whose first line is exactly `보안 점검 통과: <checked head SHA, all 40 characters>`, adds `security-ok`, then `automerge`, and CI merges. If anything fails or is unclear, nothing merges and the verifier asks the owner with `[확인]` in Needs you. CI trusts `security-ok` only when someone with write access or above added it and a comment from someone with write access has that exact first line for the current head SHA; a new push removes `security-ok` and `automerge`. Fork PRs never merge automatically. CI judges with the base branch's gate script and path list, not the PR's. Check the paths yourself with `node scripts/owner-gate.mjs origin/main`.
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
| Translations match their source | lint `doc-translation-in-sync` (zstack engine) |
| No secrets in code, config, defaults, or history | lint `secret-no-literal`, `secret-no-k8s-data`, `secret-no-key-files` (zstack engine) + CI `secret-scan` |
| Only CI merges, sensitive paths merge only after the verifier's security check (`security-ok`) or the owner | branch protection on `main` + CI `verify` workflow + `owner-gate` (`.github/CODEOWNERS`) |
| Where logic lives, how objects pass | judgment: zstack `principle-three-layer-flow` |
| Only the gateway verifies JWTs | lint `jwt-verify-only-in-gateway` (project), zstack `principle-gateway-trust` |
| Format and compute in the response | judgment: zstack `principle-thin-client` |
| Code-like values in code tables | judgment: zstack `principle-codes-in-tables` |
| ULID keys, Y/N, table prefixes, constraint names | judgment: zstack `principle-data-identity` |
| Shared UI comes from `@myworld/ui-common` | judgment: [`apps/myworld-ui-common/README.md`](apps/myworld-ui-common/README.md) |
| A PR that taught something leaves a blog draft as a PR comment; the owner's session registers it with `e2e/blog-draft.mjs` | judgment: `myworld-blog-post` skill |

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
