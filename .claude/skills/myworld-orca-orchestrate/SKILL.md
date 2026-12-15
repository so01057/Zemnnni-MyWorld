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
| Sensitive paths (`.github/CODEOWNERS`: auth, gateway, `db/` and SQL, `application*.yml`, `k8s/`, `.github/`, agent settings) get their own task | Their PR waits for the owner; the rest merges on its own |
| Two tasks never edit the same file. Shared files (`CLAUDE.md` and its translation, `scripts/lint-baseline.json`, root `package.json` and `package-lock.json`, `settings.gradle`, `go.work`) belong to exactly one task | Avoids merge conflicts between workers |
| A task that depends on another (a new API and the screen that calls it) waits for the first PR to merge | Workers branch from `main` |
| Up to 3 workers at a time | Each runs Gradle, Vite, and an agent. The desktop's memory is shared |

## Worker spec

Give each task a spec that stands alone. The worker sees only it and the repository.

```
Goal: <one sentence>
Scope: <files or modules this task owns. Do not edit anything else>
Done when: npm run verify passes; for API, auth, data or screen changes also npm run verify:e2e.
Local stack: one checkout runs it at a time. If stack:up refuses because another checkout owns it,
  ask the coordinator (orca orchestration ask). Never stop another checkout's stack.
Clean up: when checks or image builds end, pass or fail, run npm run stack:clean, export then delete the
  containers, images, and buildx builders you made, stop every process you started, and tell the
  coordinator "스택 반납". Stop Docker Desktop only when the coordinator says to.
  List what you cleaned up in the final report (worker_done).
Deliver: commit as type(scope): subject, push the branch, open a PR to main, add the automerge label.
  Never merge and never push to main. Put the PR URL in worker_done.
```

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

CI merges, not you. Report to the user: each task, its PR, CI status (`verify`, `owner-gate`), and which PRs wait for the owner (`needs-owner`). If a task taught something, the worker that did it writes the post (`myworld-blog-post`), not you.
