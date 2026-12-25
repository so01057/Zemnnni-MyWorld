<!-- source: .claude/skills/myworld-orca-orchestrate/SKILL.md sha256:d23a2148369c -->
---
name: myworld-orca-orchestrate
description: myworld 작업을 Orca 오케스트레이션으로 여러 에이전트에 나눠 맡기고(작업마다 워크트리 하나, 에이전트 하나, PR 하나) 감독한다. 사용자가 작업을 병렬로 돌리거나, 여러 에이전트에 나누거나, 한 세션의 서브에이전트 대신 Orca로 조율하자고 할 때 쓴다.
---

# myworld Orca 오케스트레이션

너는 코디네이터다. 워커는 Orca가 각자의 워크트리에서 띄우는 코딩 에이전트다. `orca.yaml`이 새 워크트리마다 준비를 해 두므로(`npm ci`, Java 컴파일, Go 모듈) 워커는 시작하자마자 `npm run verify`를 돌릴 수 있다. Orca 자체 가이드: `orca skills get orchestration --full`.

## 시작 전

- `ORCA_CLI_COMMAND`가 있으면 그 명령을 쓰고(Orca가 WSL 세션에 넣어 준다), 없으면 `orca`를 쓴다. `orca status --json`을 실행한다. 실패하거나 명령이 없으면 멈추고, 사용자에게 Orca를 열어 Settings → Install CLI & Skills를 실행하라고 알린다.
- 오케스트레이션은 실험 기능이다. Settings → Experimental에서 켜져 있어야 한다. `orca orchestration` 명령이 거부되면 그렇게 말하고 멈춘다.
- 너는 Orca 워크트리 안, 네 브랜치에서 돈다. 조율만 한다. 코드는 직접 쓰지 않는다.

## 작업 나누기

| 규칙 | 이유 |
|---|---|
| 작업 하나 = 영역 하나(`myworld-*/` 서비스 하나 또는 `apps/` 앱 하나) = PR 하나 | 병렬 PR이 서로 기다리지 않고 머지된다 |
| 민감한 경로(`.github/CODEOWNERS`: auth, gateway, `db/`와 SQL, `application*.yml`, `k8s/`, `.github/`, 에이전트 설정)는 따로 작업을 만든다 | 그 PR은 verifier 보안 점검이나 소유자를 거쳐야 머지되고, 나머지는 알아서 머지된다 |
| 두 작업이 같은 파일을 고치지 않는다. 공유 파일(`CLAUDE.md`와 번역, `scripts/lint-baseline.json`, 루트 `package.json`과 `package-lock.json`, `settings.gradle`, `go.work`)은 딱 한 작업이 맡는다 | 워커끼리 머지 충돌을 피한다 |
| 다른 작업에 기대는 작업(새 API와 그것을 부르는 화면)은 앞 PR이 머지될 때까지 기다린다 | 워커는 `main`에서 브랜치를 딴다 |
| 동시에 워커 3개까지: 개발 워커 2개와 검증 워커 1개 | 각자 Gradle, Vite, 에이전트를 돌린다. 데스크탑 메모리는 같이 쓴다. Docker는 검증 워커만, GitHub에서 확인할 수 없는 것에만 써서 하나뿐인 Docker Desktop을 두 워커가 같이 쓰지 않는다 |

## 워커 명세

작업마다 그것만 읽어도 되는 명세를 준다. 워커는 명세와 저장소만 본다.

```
Goal: <한 문장>
Scope: <이 작업이 맡은 파일이나 모듈. 그 밖은 고치지 않는다>
Done when: npm run verify passes. Do not use Docker or the local stack (no stack:up, no verify:e2e);
  CI runs the full check on the PR and the verifier worker judges it. Add a unit test next to any logic you change.
Clean up: 띄운 프로세스(개발 서버, go run, java·gradle, node)를 모두 끄고 끝 보고(worker_done)에 적는다.
Deliver: commit as type(scope): subject, push the branch, open a PR to main. Do not add the automerge
  label; the verifier adds it after PASS. Never merge and never push to main. Put the PR URL in worker_done.
```

## 검증 워커

개발 워커의 PR이 열리면 코드를 한 줄도 쓰지 않은 새 워커를 띄운다. CI가 같은 head 커밋에서 `verify:full`을 통과했으면 검증 워커는 로컬에서 `verify:e2e`를 다시 돌리지 않는다. 그 실행 기록과 `verify-evidence*` 스크린샷을 직접 보고, CI로 볼 수 없는 것은 버리는 브랜치 `verify/pr-<번호>`로 GitHub에서, GitHub에서 할 수 없을 때만 로컬 Docker로 확인한 뒤([`docs/how-to/orca-bot-team.md`](../../../docs/how-to/orca-bot-team.md)의 "워커와 Docker" 절. 쉬는 규칙도 거기 있다). CI 통과만으로 `PASS`하지 않는다. 이 PR이 바꾼 동작이 실제로 시험됐는지 확인하고, 아니면 시험을 더해 본다. 그런 뒤 PR에 `PASS`, `PASS+NOTES`, `FAIL`과 증거를 코멘트로 남긴다. `PASS`면 `automerge` 라벨을 붙인다. `needs-owner` PR이면 먼저 Opus로 보안 점검을 하고(CLAUDE.md "머지"), 통과하면 첫 줄이 정확히 `보안 점검 통과: <점검한 head SHA 40자>`인 코멘트를 남기고 `security-ok`, 이어서 `automerge`를 붙인다. 걸리거나 애매하면 라벨을 붙이지 않고 주인에게 `[확인]`을 보고한다. `FAIL`이면 그 코멘트를 담아 같은 브랜치에 개발 워커를 띄운다. 결과와 상관없이 끝나면 CLAUDE.md "확인이 끝나면 정리한다"대로 정리한다: `npm run stack:clean`을 돌리고, 자기가 만든 컨테이너·이미지·buildx builder만 지우고(`docker image prune` 금지), 띄운 프로세스를 모두 끝내고, coordinator에게 "스택 반납"을 알린다. Docker Desktop은 coordinator가 끄라고 할 때만 끈다. 봇 역할과 전체 흐름: [`docs/how-to/orca-bot-team.md`](../../../docs/how-to/orca-bot-team.md).

## 루프

```bash
orca orchestration run-create --objective "<사용자의 목표>" --json
orca orchestration task-create --spec "<명세>" --task-title "<짧은 제목>" --json
orca orchestration worker-start --task <taskId> --worktree new-child --name <kebab-name> --agent claude --setup run --json
```

- 준비된 워커를 모두 띄운 뒤 턴을 끝낸다. 워커가 보고하거나, 묻거나, 멈추면 Orca가 너를 깨운다.
- 깨어나면 `No messages.`가 나올 때까지 `orca orchestration check --run <runId>`를 실행한다.
- 저장소 규칙으로 답할 수 있는 질문은 직접 답한다. 사용자에게는 제품 결정과 운영에 닿는 일(`myworld-deploy`)만 묻는다.
- `failed`로 보고한 워커는 알아낸 것을 담아 한 번 다시 시킨다. 두 번 실패하면 사용자에게 알린다.
- 기대던 PR이 머지되면 그 다음 작업을 시작한다.
- 끝난 워커는 `orca orchestration worker-release`로 놓아준다. 터미널을 닫아서 정리하지 않는다.

## 마무리

머지는 네가 아니라 CI가 한다. 사용자에게 작업마다 PR, CI 상태(`verify`, `owner-gate`), `needs-owner` PR 중 보안 점검을 통과한 것(`security-ok`)과 주인의 `[확인]`을 기다리는 것을 알린다. 배운 것이 있는 작업은 그 작업을 한 워커가 블로그 초안을 PR 코멘트로 남긴다(`myworld-blog-post`). 네가 쓰지 않는다. 운영 등록은 주인 세션이 `node e2e/blog-draft.mjs --prod`로 한다.
