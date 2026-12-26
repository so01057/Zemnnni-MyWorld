# 화면 e2e: 바뀐 앱 고르기와 장면 묶음

`npm run verify:e2e`의 마지막 단계는 `scripts/e2e-screens.mjs`다. 웹앱을 로컬 스택에 붙여 화면마다 데스크톱·휴대폰 폭과 라이트·다크 테마로 찍는다. 전체를 돌면 400장이 넘어(가장 큰 yuunnmy만 270장 넘게) PR마다 다 돌리지 않고, 바뀐 앱만 돈다. 놓친 회귀는 main에 머지된 뒤 전체 실행이 잡는다.

## 명령

| 명령 | 하는 일 |
|---|---|
| `node scripts/e2e-screens.mjs --changed` | main에 머지하면 바뀌는 앱만. `verify:e2e`가 이것을 부른다 |
| `node scripts/e2e-screens.mjs --all` | 모든 앱 강제 실행 |
| `E2E_SCREENS_ALL=1 npm run verify:e2e` | `verify:e2e`를 모든 앱으로 |
| `node scripts/e2e-screens.mjs <앱>` | 그 앱의 모든 화면 |
| `node scripts/e2e-screens.mjs <앱> <경로>` | 그 앱의 한 경로 |
| `... --changed --shard 2/4`, `... --all --shard 2/4` | 고른 장면을 넷으로 나눈 것 가운데 둘째만. CI의 화면 job이 쓴다 |
| `... --changed --plan` | 찍지 않고 고른 장 수와 화면 job 개수만 정한다 |
| `... --changed --dry-run`, `... --all --dry-run` | 스택·브라우저 없이 고른 앱과 큐(묶음, 포트)만 찍는다 |
| `node scripts/e2e-screens.mjs --self-test` | 고르기 규칙과 묶음 나누기를 스택 없이 확인한다. `verify:e2e`가 화면 앞에 돌린다 |

## 바뀐 앱 고르기

`origin/main`(없으면 `main`) 끝과 거기에 `HEAD`를 머지한 결과의 차이를 본다. merge-base부터 읽지 않으므로 main보다 뒤처진 브랜치에서도 main 쪽 변경은 세지 않는다. 커밋하지 않은 변경과 추적 안 된 새 파일도 센다. `E2E_SCREENS_BASE`를 주면 머지하지 않고 그 커밋부터 작업 트리까지를 본다.

| 바뀐 파일 | 고르는 앱 |
|---|---|
| `apps/myworld-<앱>-ui-web/`, `apps/myworld-<앱>-web/` | 그 앱 |
| `scripts/e2e-screens.mjs`의 `APPS.<앱>` 장면, 그 앱 장면만 쓰는 지어낸 값(`FAKE_…`, `…_FULFILL` 등) | 그 앱 |
| `scripts/e2e-screens.mjs`의 실행기(`runApp`, `act`, `main` 등)나 여러 앱이 같이 쓰는 값 | 전체 |
| `apps/myworld-ui-common/`(공통 컴포넌트, 디자인 토큰, 테마) | 전체 |
| 루트 `package.json`, `package-lock.json`, `.npmrc` | 전체 |
| `scripts/e2e-prod-guard.mjs`, `scripts/verify.sh`, `scripts/dev-stack.sh`, `.github/workflows/verify.yml` | 전체 |
| `apps/` 아래이지만 화면 목록(`APPS`)의 어느 앱인지 정할 수 없는 경로(새 앱 등) | 전체 |
| `apps/myworld-yuunnmy-autopost/`, 서비스(`myworld-*/`), 문서, 그 밖의 스크립트 | 없음: 이유를 찍고 건너뛴다(종료 코드 0) |

애매하면 전체 쪽으로 둔다. 목록은 `scripts/e2e-screens.mjs`의 `FULL_RUN_PATHS`, `NO_SCREEN_APPS`, `screensScriptOwners`다.

다음 경우에는 기준을 보지 않고 전체를 돈다.

- `E2E_SCREENS_ALL=1`
- CI의 `push`(main 머지 뒤), `schedule`, `workflow_dispatch` 실행(`GITHUB_EVENT_NAME`)
- 기준 커밋을 찾지 못했거나(얕은 clone 등) main과 충돌할 때

예:

- yuunnmy 화면과 그 장면만 바뀐 PR → `고른 앱: yuunnmy`
- `apps/myworld-ui-common/`이 바뀐 PR → `고른 앱: 전체`
- yuunnmy 서비스(`myworld-yuunnmy/`)와 문서만 바뀐 PR → `고른 앱: 없음`, `- 화면 e2e 건너뜀`

지난 PR로 규칙을 시험하려면 기준과 끝 커밋을 준다. 이때는 작업 트리를 보지 않는다.

```bash
E2E_SCREENS_BASE=<머지커밋>^1 E2E_SCREENS_HEAD=<머지커밋> node scripts/e2e-screens.mjs --changed --dry-run
```

## 장면 묶음과 큐

예상 장 수(장면마다 4장, `only: 'mobile'`이면 2장)가 30장을 넘는 앱은 장면을 순서대로 2~3묶음으로 고르게 나눈다. 큐는 예상 장 수가 큰 순서이고 worker 3개가 하나씩 꺼낸다. 묶음 1은 앱 포트를, 나머지 묶음은 5190부터 차례로 vite 포트를 쓴다(`SPLIT_PORT_BASE`, 다른 앱 포트 5173~5180과 겹치지 않는다). 로컬 게이트웨이 CORS가 `http://localhost:*`를 허용해 어느 포트든 된다.

묶음마다 사용자를 새로 만든다(시드 사용자 포함). 그래서 한 장면은 같은 묶음 안의 앞 장면이 남긴 데이터만 본다. 장면은 서로에게 기대지 않게 쓴다.

출력은 묶음 단위다.

```
  ▶ yuunnmy 묶음 1/3 시작 (예상 62장)
  ■ yuunnmy 묶음 1/3 끝: 62장, 170초
  📸 yuunnmy: 180장
```

`📸` 줄은 묶음을 합친 앱별 장 수다.

## CI에서 여러 job으로 나누기

CI(`.github/workflows/verify.yml`)는 고른 장 수로 화면 job을 1~4개 띄운다. 90장마다 하나이고(`SHARD_SHOTS`, `SHARD_MAX`), 화면이 안 바뀌면 없다. job마다 자기 스택을 띄우고 `--shard i/n`으로 제 몫만 찍는다.

- 60장(`SHARD_WHOLE`) 이하인 앱은 한 job에 통째로 넣고, 그보다 큰 앱은 장면을 하나씩 예상 장 수가 가장 적은 job에 넣는다. 기다림이 긴 장면이 한 job에 몰리지 않는다.
- 1~4개로 나눈 것을 합치면 원래 장면과 같은지 `--self-test`가 전체, 앱 하나씩, 작은 앱만으로 확인한다.
- job 개수를 정한 `verify-plan`이 센 전체 장 수를 `E2E_SCREENS_EXPECT`로 받아, 제가 고른 전체 장 수와 다르면 찍지 않고 실패한다. 다 찍은 뒤에는 `verify`가 찍은 장 수의 합을 한 번 더 견준다.
- 증거는 `verify-evidence-screens-<i>`에 있고, 폴더 이름 끝이 `-shard-<i>-of-<n>`이다.

## 예산

전체 예산은 `E2E_SCREENS_BUDGET_MIN`(기본 15분)이고, 프로세스 시작부터 잰 벽시계다. 넘기면 장면 사이에서 남은 화면을 건너뛰고 `전체 예산 15분을 넘겨 … 건너뛰었다` 오류로 종료 코드 1이다.
