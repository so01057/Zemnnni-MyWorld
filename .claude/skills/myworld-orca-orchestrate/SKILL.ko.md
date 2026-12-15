<!-- source: .claude/skills/myworld-orca-orchestrate/SKILL.md sha256:5fabad15ec0a -->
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
| 민감한 경로(`.github/CODEOWNERS`: auth, gateway, `db/`와 SQL, `application*.yml`, `k8s/`, `.github/`, 에이전트 설정)는 따로 작업을 만든다 | 그 PR은 소유자를 기다리고, 나머지는 알아서 머지된다 |
| 두 작업이 같은 파일을 고치지 않는다. 공유 파일(`CLAUDE.md`와 번역, `scripts/lint-baseline.json`, 루트 `package.json`과 `package-lock.json`, `settings.gradle`, `go.work`)은 딱 한 작업이 맡는다 | 워커끼리 머지 충돌을 피한다 |
| 다른 작업에 기대는 작업(새 API와 그것을 부르는 화면)은 앞 PR이 머지될 때까지 기다린다 | 워커는 `main`에서 브랜치를 딴다 |
| 동시에 워커 3개까지 | 각자 Gradle, Vite, 에이전트를 돌린다. 데스크탑 메모리는 같이 쓴다 |

## 워커 명세

작업마다 그것만 읽어도 되는 명세를 준다. 워커는 명세와 저장소만 본다.

```
Goal: <한 문장>
Scope: <이 작업이 맡은 파일이나 모듈. 그 밖은 고치지 않는다>
Done when: npm run verify passes; for API, auth, data or screen changes also npm run verify:e2e.
Local stack: one checkout runs it at a time. If stack:up refuses because another checkout owns it,
  ask the coordinator (orca orchestration ask). Never stop another checkout's stack.
Clean up: 확인과 이미지 빌드가 끝나면 PASS든 FAIL이든 npm run stack:clean을 돌리고, 만든 컨테이너·이미지·
  buildx builder는 내보낸 뒤 지우고, 띄운 프로세스를 모두 끄고, coordinator에게 "스택 반납"을 알린다.
  Docker Desktop은 coordinator가 끄라고 할 때만 끈다. 끝 보고(worker_done)에 정리한 내용을 적는다.
Deliver: commit as type(scope): subject, push the branch, open a PR to main, add the automerge label.
  Never merge and never push to main. Put the PR URL in worker_done.
```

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

머지는 네가 아니라 CI가 한다. 사용자에게 작업마다 PR, CI 상태(`verify`, `owner-gate`), 소유자를 기다리는 PR(`needs-owner`)을 알린다. 배운 것이 있는 작업은 그 작업을 한 워커가 글을 쓴다(`myworld-blog-post`). 네가 쓰지 않는다.
