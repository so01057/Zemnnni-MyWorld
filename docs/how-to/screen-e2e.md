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
| `node scripts/e2e-screens.mjs --self-test` | 고르기 규칙과 묶음 나누기, 처리 안 된 예외 세기를 스택 없이 확인한다(예외는 브라우저로 본다). `verify:e2e`가 화면 앞에 돌린다 |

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

## 로그인 길 장면 (`login`)

보통 장면은 주소에 토큰을 붙여(`?accessToken=`) 연다. 첫 그리기부터 로그인 상태라, 운영 사용자가 지나는 "로그인 확인 중 → 로그인됨"을 지나지 않는다. 이 순간에만 나는 오류(이른 return 뒤의 훅처럼 훅 수가 달라지는 것)는 보통 장면으로 볼 수 없다. 그래서 auth를 뺀 앱마다 두 장면을 둔다.

| 장면 | 여는 법 | 통과 조건 |
|---|---|---|
| `silent-login` (`login: 'silent'`) | 토큰 없이. 브라우저에 로그인 쿠키만 있다 | "로그인 확인 중"이 먼저 보이고, silent 응답이 200이고, 그 뒤 본문(`main`)에 글이 있고, 처리 안 된 예외와 콘솔 오류(React 오류 포함)가 0건 |
| `login-none` (`login: 'none'`) | 토큰도 쿠키도 없이 | 로그인 화면(`http://localhost:5173`)으로 가고 `redirect_uri`가 그 앱의 주소다 |

- 쿠키는 진짜다. 장면마다 시험 사용자로 로그인해 auth가 내린 `refreshToken` 쿠키를 같은 속성(`Secure`, `HttpOnly`, `SameSite=Strict`)으로 넣는다. 로컬은 앱과 게이트웨이의 포트가 다르지만 쿠키와 same-site 판정은 포트를 가리지 않고, Chromium은 `http://localhost`에 `Secure` 쿠키를 보내므로 앱의 silent 요청에 쿠키가 실린다.
- 로컬에서는 silent 응답이 빨라 "로그인 확인 중"이 그려졌는지 볼 수 없다. 그 글이 보일 때까지 silent 요청을 붙잡아 두었다가 놓아 준다. 요청과 응답은 바꾸지 않는다.
- home은 로그인 없이 보는 화면이라 확인 중에도 본문이 보이고 로그인 화면으로 보내지 않는다. `silent-login`은 더보기에 로그아웃이 생기는지, `login-none`은 본문에 머무르고 로그아웃이 없는지 본다. blog는 로그인이 필요한 `/manage`를 연다.
- 로그인 화면 앱은 그 묶음에 떠 있지 않을 수 있어 지어낸 빈 화면으로 답한다. 어디로 갔는지만 본다.
- 한 장씩(데스크톱 라이트)만 찍고 스크린샷은 견주지 않는다.
- 새 앱을 `APPS`에 넣으면 두 장면도 넣는다. 빠지면 `--self-test`가 떨어진다. 어떻게 나눠도(`--shard`) 이 장면이 모두 들어가는지도 함께 본다.

처리 안 된 예외는 화면이 연 새 창에서 난 것까지 한 번씩 세고(`context.on('weberror')`), 일부러 오류를 만든 장면(`mock`, `mockAll`, `fulfill`)에서도 실패다. 그런 장면에서 세지 않는 것은 콘솔 오류와 실패한 요청뿐이다.

## 로그인 화면 앱(auth) 장면

로그인 화면과 소셜 로그인 흐름은 `APPS.auth`의 장면이 본다. `apps/myworld-auth-ui-web/`이나 이 장면이 바뀌면 돈다.

| 장면 | 보는 것 | 응답 |
|---|---|---|
| `login`, `register`, `login-empty`, `login-error` | 로그인·가입 화면, 빈 값과 틀린 값 안내 | 로컬 스택 |
| `login-success` | 로그인하면 주소에 토큰 없이 앱으로 돌아가고, 브라우저에 남은 쿠키로 silent 로그인이 된다 | 로컬 스택. 돌아간 앱의 화면만 지어낸다 |
| `login-outside-redirect` | 허용 목록 밖의 `redirect_uri`를 줘도 로그인하면 기본 도착 화면으로 간다 | 로컬 스택. 도착 화면과 바깥 화면은 지어낸다 |
| `social-both`, `social-google-only`, `social-none` | 켜진 제공자의 버튼만 보이고, 없으면 "또는" 구분선도 없다 | 제공자 목록을 지어낸다 |
| `social-google-start`, `social-kakao-start` | 버튼이 게이트웨이의 `/oauth2/authorization/<제공자>`로 간다 | 그 주소도 지어낸 화면으로 답해 실제 제공자에는 가지 않는다 |
| `oauth-confirm`, `oauth-link`, `oauth-register`, `oauth-register-empty`, `oauth-expired` | 소셜 대기 화면, 닉네임 빈칸 안내, 만료 안내 | 대기 정보를 지어낸다 |

- 캡처에서 값이 든 아이디 칸은 회색으로 가려 찍는다(`APPS.auth.mask`).
- 바깥 글꼴을 제한 시간(6초씩 두 번) 안에 받지 못하면 한 줄 알리고 기본 글꼴로 이어 찍는다.
- `login-success`의 계정은 `{ signIn: true }` 조작이 로컬 스택에 그때 만든다. 계정 값은 코드에도 출력에도 없다.
- 다른 앱처럼 운영 도메인 요청이 1건이라도 나가려 하면 실패한다.

## 장면 묶음과 큐

예상 장 수(장면마다 4장, `only: 'mobile'`이면 2장, `login` 장면은 1장)가 30장을 넘는 앱은 장면을 순서대로 2~3묶음으로 고르게 나눈다. 큐는 예상 장 수가 큰 순서이고 worker 3개가 하나씩 꺼낸다. 묶음 1은 앱 포트를, 나머지 묶음은 5190부터 차례로 vite 포트를 쓴다(`SPLIT_PORT_BASE`, 다른 앱 포트 5173~5180과 겹치지 않는다). 로컬 게이트웨이 CORS가 `http://localhost:*`를 허용해 어느 포트든 된다.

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
