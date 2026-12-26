---
name: myworld-orca-orchestrate
description: Split a myworld task across parallel agents with Orca orchestration (one worktree, one agent, one PR each) and supervise them. Use when the user asks to run work in parallel, fan out to several agents, or use Orca to coordinate, instead of doing it with subagents in one session.
---

# myworld Orca orchestration

You are the coordinator. Workers are coding agents that Orca starts, each in its own worktree. `orca.yaml` prepares every new worktree (`npm ci`, Java compile, Go modules), so a worker can run `npm run verify` as soon as it starts. Orca's own guide: `orca skills get orchestration --full`.

## Before you start

- Use the CLI named in `ORCA_CLI_COMMAND` if it is set (Orca sets it in WSL sessions), otherwise `orca`. Run `orca status --json`. If it fails or the command is missing, stop and tell the user to open Orca and run Settings → Install CLI & Skills.
- Orchestration is experimental: it must be on under Settings → Experimental. If `orca orchestration` commands are refused, say so and stop.
- You run inside an Orca worktree on a branch of your own. Coordinate only. Do not write the code yourself.

## Split the work

| Rule | Why |
|---|---|
| One task = one area (one service under `myworld-*/` or one app under `apps/`) = one PR | Parallel PRs merge independently |
| Sensitive paths (`.github/CODEOWNERS`: auth, gateway, `db/` and SQL, `application*.yml`, `k8s/`, `.github/`, agent settings) get their own task | Their PR merges only after the verifier's security check or the owner; the rest merges on its own |
| Two tasks never edit the same file. Shared files (`CLAUDE.md` and its translation, `scripts/lint-baseline.json`, root `package.json` and `package-lock.json`, `settings.gradle`, `go.work`) belong to exactly one task | Avoids merge conflicts between workers |
| A task that depends on another (a new API and the screen that calls it) waits for the first PR to merge | Workers branch from `main` |
| Up to 3 workers at a time: two developer workers and one verifier worker | Each runs Gradle, Vite, and an agent. The desktop's memory is shared. Only the verifier uses Docker, and only for what GitHub cannot check, so the one Docker Desktop never has two users |

## Worker spec

Give each task a spec that stands alone. The worker sees only it and the repository.

```
Goal: <one sentence>
Scope: <files or modules this task owns. Do not edit anything else>
Done when: npm run verify passes. Do not use Docker or the local stack (no stack:up, no verify:e2e);
  CI runs the full check on the PR and the verifier worker judges it. Add a unit test next to any logic you change.
Clean up: stop every process you started (dev servers, go run, java and gradle, node) and list them
  in the final report (worker_done).
Deliver: commit as type(scope): subject, push the branch, open a PR to main. Do not add the automerge
  label; the verifier adds it after PASS. Never merge and never push to main. Put the PR URL in worker_done.
```

## Verifier worker

When a developer worker's PR is open, start a new worker that wrote none of the code. It does not rerun `verify:e2e` locally when CI passed `verify:full` on the same head commit: it reads that run and looks at the `verify-evidence*` screenshots itself, checks what CI cannot show through a throwaway `verify/pr-<number>` branch on GitHub or, only if GitHub cannot do it, with local Docker (the "워커와 Docker" section of [`docs/how-to/orca-bot-team.md`](../../../docs/how-to/orca-bot-team.md), which also has the rest rule). A passing CI run alone is not a `PASS`: it confirms that the behavior this PR changed was actually tested, and if it was not, adds a test and checks it. Then it comments `PASS`, `PASS+NOTES` or `FAIL` with evidence on the PR. After `PASS` it adds the `automerge` label. For a `needs-owner` PR it first runs the security check with Opus (CLAUDE.md "Merging"); if it passes, it leaves a comment whose first line is exactly `보안 점검 통과: <checked head SHA, all 40 characters>`, adds `security-ok`, then `automerge`; if anything fails or is unclear, it adds no label and reports `[확인]` to the owner. On `FAIL`, start a developer worker on the same branch with the comment. Either way it then cleans up as in CLAUDE.md "Clean up after checking": `npm run stack:clean`, removes only the containers, images, and buildx builders it made (never `docker image prune`), ends every process it started, and tells the coordinator "스택 반납". Stop Docker Desktop only when the coordinator says to. Bot roles and the full flow: [`docs/how-to/orca-bot-team.md`](../../../docs/how-to/orca-bot-team.md).

## Loop

```bash
orca orchestration run-create --objective "<the user's goal>" --json
orca orchestration task-create --spec "<spec>" --task-title "<short title>" --json
orca orchestration worker-start --task <taskId> --worktree new-child --name <kebab-name> --agent claude --setup run --json
```

- Start every ready worker, then end your turn. Orca wakes you when a worker reports, asks, or stops.
- On a wake, run `orca orchestration check --run <runId>` until it prints `No messages.`
- Answer questions yourself when the repository's rules answer them. Ask the user only for product decisions, and for anything that touches production (`myworld-deploy`).
- A worker that reports `failed` gets one retry with what it learned. Twice failed → report it to the user.
- When a dependent task's prerequisite PR is merged, start that task.
- After a worker is done, release it with `orca orchestration worker-release`. Never close its terminal to clean up.

## Finish

CI merges, not you. Report to the user: each task, its PR, CI status (`verify`, `owner-gate`), and which `needs-owner` PRs passed the security check (`security-ok`) or wait for the owner's `[확인]`. If a task taught something, the worker that did it leaves a blog draft as a PR comment (`myworld-blog-post`), not you; the owner's session registers it with `node e2e/blog-draft.mjs --prod`.
