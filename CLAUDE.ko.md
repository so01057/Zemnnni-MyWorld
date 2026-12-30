<!-- source: CLAUDE.md sha256:82b22dd18aa4 -->
# CLAUDE.md

myworld는 계정 하나로 인증, 포트폴리오, 투자, 일정 서비스를 쓰는 플랫폼이다. Spring Boot 마이크로서비스(Gradle 멀티모듈)와 React 웹앱(npm workspaces)이 이 저장소에 있고, 소유자의 k3s 클러스터에 배포된다.

`/zstack:zemnnni-mode`로 zstack 방식에 따라 일한다. 공통 원칙, 플레이북, 언어 팩, pstack 스킬은 모두 `.claude/settings.json`에 자동 업데이트로 선언한 zstack 플러그인에 있다. 이 파일에는 이 저장소의 사실과 규칙 표만 둔다. 이 파일은 `CLAUDE.md`의 한국어 번역이다. zstack은 컴퓨터마다 한 번 설치한다:

```bash
/plugin marketplace add so01057/AI-REPO
/plugin install zstack@zstack
```

## 스택 팩

| 언어 | 위치 | lint 팩 | 컨벤션 스킬 |
|---|---|---|---|
| Java / Spring Boot | `myworld-*/` | `scripts/lint/packs/spring.mjs` | `zstack:spring-conventions` |
| React / Vite | `apps/` | `scripts/lint/packs/react.mjs` | `zstack:react-conventions`, `zstack:design-system` |

## 끝내기 전에

```bash
npm run verify          # lint + main 이후 바뀐 단위의 Java·Go·웹·오토 포스팅 검사(전부는 VERIFY_ALL=1)
npm run verify:lint     # 컨벤션 + React 훅 순서(npm ci 필요) + 로컬 운영 DB 가드 자기 점검, 네트워크·Docker 안 씀, 몇 초
npm run verify:e2e      # 로컬 스택 + 게이트웨이 스모크 흐름 + 바뀐 Go 모듈과 auth의 통합 테스트 + main 이후 바뀐 웹앱의 데스크톱·휴대폰 폭, 라이트·다크 화면(모든 앱은 E2E_SCREENS_ALL=1), 스택이 떠 있으면 몇 분
npm run verify:full     # verify + verify:e2e: 무인 실행의 완료 조건
```

- verify 출력 없이 "완료"라고 하지 않는다. API, 인증, 데이터, 화면 동작이 바뀌었으면 머지 전에 `npm run verify:e2e` 증거(`verify-myworld` 스킬)가 있어야 한다. 혼자 일할 때는 직접 돌린다. Orca 팀으로 돌 때([`docs/how-to/orca-bot-team.md`](docs/how-to/orca-bot-team.md))는 개발 워커가 `npm run verify`까지만 하고 Docker를 쓰지 않으며, 별도 검증 워커가 같은 head 커밋의 CI `verify:full` 실행과 `verify-evidence*` 아티팩트로 판정해 PR에 그 링크를 남기고, 로컬 Docker는 GitHub에서 확인할 수 없는 것에만 쓴다. CI 통과만으로 `PASS`하지 않는다. 새 엔드포인트에는 스모크 단계를 더한다.
- verify는 브랜치를 머지하면 `origin/main`에서 바뀌는 것만 검사하고(`origin/main` 끝과 거기에 `HEAD`를 머지한 결과의 차이에, 커밋 안 한 파일과 추적 안 된 파일을 더한 것), 무엇을 골랐고 무엇을 건너뛰었으며 왜인지를 첫머리에 찍는다. 옮기거나 지운 파일은 떠난 단위에도 바뀐 것으로 센다. `main`보다 뒤처진 브랜치와 merge-base가 둘 이상인 브랜치(교차 merge)도 같은 방식으로 고르고, `main`과 충돌하는 브랜치는 전부 돈다. CI의 PR 실행은 GitHub가 주는 merge 커밋을 믿지 않는다. 그 커밋은 옛 `main`에 합친 것일 수 있다. `verify-plan` job이 `origin/main`을 fetch해 그 위에 PR head를 합치고, 나뉜 job이 모두 그 같은 트리를 검사한다. 충돌하면 실행이 실패한다. 고르는 것은 `scripts/verify-scope.mjs`다: Go 서비스나 Gradle 모듈 폴더는 그 모듈, 앱 폴더는 그 앱, 공통 코드(`go-common`, `go.work`, `myworld-common`, 루트 Gradle 파일, `apps/myworld-ui-common`, 루트 npm 파일)는 그 언어 전부를 돈다. `.github/`, `scripts/`(스모크·화면 스크립트 제외), 규칙이 모르는 경로는 전부 돈다. 문서, `k8s/`, `myworld-stt/`(우리 코드 없이 이미지만 만드는 폴더다. 그 폴더가 바뀐 PR에서 `.github/workflows/stt-image.yml`이 빌드하고 시험한다)만 바뀌면 lint만 돈다. lint는 늘 저장소 전체를 본다. 스택과 게이트웨이 스모크는 서비스·화면·스모크 스크립트 가운데 하나라도 바뀌면 전체 서비스로 돈다. 전부 돌리려면 `VERIFY_ALL=1 npm run verify`(또는 `verify:full`), 고른 결과만 보려면 `node scripts/verify-scope.mjs`.
- 로컬 스택(`npm run stack:up`)은 모든 것을 로컬 DB로 돌린다. 원격 DB나 운영 도메인에 닿지 않는다.
- 컨벤션 위반은 Stop 훅과 pre-commit이 막는다. 메시지대로 고친다.
- Go 서비스는 DB가 필요한 테스트를 `internal/app/app_integration_test.go`에 두고, `verify:e2e`가 돌린다. auth(Java)는 태그 `postgres`를 붙인 시험에 두고, `verify:e2e`가 Gradle 작업 `postgresTest`로 돌린다. 고치는 로직에는 단위 테스트를 함께 둔다.
- 오토 포스팅 앱(`apps/myworld-yuunnmy-autopost`)이 바뀌었으면 `npm run verify`는 그 pytest도 임시 venv에서 돌리고, Python 3이 없으면 한 줄 안내 후 건너뛴다. CI는 그 앱 폴더가 바뀐 PR에서만 `autopost` job으로, 프로세스 4개로 나눠 돌린다.
- 빌드 결과물(`apps/*/dist`)은 커밋하지 않는다. 앱 Dockerfile이 소스에서 빌드하고, verify는 임시 폴더로 빌드한다.

## 확인이 끝나면 정리한다

로컬 확인과 운영 이미지 빌드가 끝나면 PASS든 FAIL이든 바로 정리한다. 이 컴퓨터의 Docker Desktop은 여러 에이전트가 같이 쓴다.

1. `npm run stack:down`, 그다음 `docker ps`로 myworld 컨테이너가 남지 않았는지 확인한다.
2. 확인·빌드용으로 만든 컨테이너, 이미지, buildx builder는 내보낸 뒤 지운다. 그런 컨테이너에는 `--label myworld.checkout=$PWD`를 붙여 `stack:clean`이 찾게 한다.
3. 띄운 프로세스를 모두 끈다: dev 서버, `go run`, java와 gradle, node, Playwright 브라우저, `kubectl port-forward`.
4. 정리를 마치면 Docker 차례를 맡은 쪽(Orca 팀 작업에서는 `myworld-verifier`)에게 "스택 반납"을 알린다. Docker Desktop은 그쪽이 끄라고 답할 때만 끈다(`docker desktop stop`, 안 되면 Docker Desktop 프로세스 종료).
5. 워커는 끝 보고에 정리한 내용을 적는다.

`npm run stack:clean`이 이 체크아웃의 1~3단계를 한 번에 한다: `stack:down`을 돌리고, 이 스택의 컨테이너와 이 체크아웃 라벨이 붙은 컨테이너를 지우고, 스택·앱 포트를 점유한 이 체크아웃의 프로세스를 끈다. 끌 것을 먼저 출력하고, `--dry-run`이면 출력만 한다. 다른 체크아웃의 스택, myworld와 무관한 컨테이너, Docker 자체 프로세스, Docker Desktop은 건드리지 않는다. 포트로 찾을 수 없는 프로세스, 이미지, builder는 여전히 직접 끈다.

## 병렬 워크트리 (Orca)

`orca.yaml`이 새 워크트리를 준비하고(`scripts/orca/setup.sh`: `npm ci`, Java 컴파일, Go 모듈), 지우기 전에 그 워크트리의 로컬 스택을 내린다(`scripts/orca/archive.sh`). 로컬 스택은 포트가 고정이라 한 번에 한 체크아웃만 띄운다. `dev-stack.sh`가 주인을 적어 두고, 다른 체크아웃의 스택이 떠 있으면 `up`을 거부한다. 주인 쪽에서 먼저 `npm run stack:down`을 한다. Gradle 빌드 캐시(`gradle.properties`)는 워크트리끼리 공유한다.

## 머지

머지는 코드를 쓴 에이전트가 아니라 CI가 정한다. 이 저장소는 공개 저장소다. `main`의 브랜치 보호는 PR과 `verify`·`secret-scan` 통과를 요구하고 관리자에게도 적용되므로, 소유자 토큰으로도 `main`에 푸시할 수 없다. 어떤 PR을 머지할지는 아래 규칙이 정한다.

- PR을 직접 머지하지 않고 `main`에 푸시하지 않는다. 작업 브랜치에서 PR을 연다.
- 머지를 요청하려면 `automerge` 라벨을 붙인다. `verify` 워크플로가 바뀐 단위로 `bash scripts/verify.sh full`을 동시에 도는 여러 job으로 나눠(로컬의 `npm run verify:full`이 돌리는 것. CI는 스크립트를 직접 불러서, `package.json`의 `verify` 줄을 고쳐도 CI가 돌리는 것은 바뀌지 않는다. PR이 검사를 비우는 길은 하나 더 남아 있다. `npm ci`가 `prepare` 같은 `package.json` lifecycle 스크립트를 돌리고, 그 스크립트가 `scripts/verify.sh`를 덮어쓸 수 있다. 그 job들이 읽기 권한뿐이고 secret이 없는 동안은 설치 스크립트를 막지 않기로 했다. 둘 가운데 하나라도 주게 되면 같은 변경에서 `--ignore-scripts`를 함께 넣는다) 돌리고, 통과하고 PR이 `.github/CODEOWNERS`에 적힌 경로를 건드리지 않았거나 유효한 `security-ok`가 있을 때만 머지한다. 머지 직전에 `automerge` job이 PR head, base 브랜치 이름, base 끝 커밋을 다시 읽는다. `owner-gate`, `verify`, `autopost-changes`가 판정한 것과 하나라도 다르면 머지하지 않고 실패하며 PR에 코멘트를 남긴다. 기다리는 실행이 없으면 `automerge` 라벨을 뗐다 다시 붙이면 지금 `main`으로 다시 판정한다(실패한 job만 다시 돌리면 옛 판정을 쓴다). 그 조회와 머지 사이에 남는 몇 초의 틈은 [`docs/how-to/orca-bot-team.md`](docs/how-to/orca-bot-team.md)에 적었다.
- 적힌 경로(인증, 게이트웨이, SQL과 `db/`, `application*.yml`, `k8s/`, `myworld-stt/`, `.github/`, 머지 게이트 `scripts/owner-gate*.mjs`, 검증 스크립트 `scripts/verify.sh`·`scripts/verify-scope.mjs`·`scripts/verify-reuse.mjs`와 그 시험·`scripts/verify-testrepo.mjs`, 운영을 막는 가드 `scripts/e2e-prod-guard.mjs`·`scripts/k8s-local-guard.mjs`, 훅 순서 검사 `eslint.config.mjs`·`scripts/lint-hooks*.mjs`, 에이전트 설정)를 건드린 PR은 `needs-owner` 라벨이 붙는다. 게이트는 두 파일 목록의 합집합으로 판정한다. 하나는 PR을 머지하면 base 브랜치에서 바뀌는 파일(방금 fetch한 `origin/<base>` 끝과 거기에 PR head를 머지한 결과의 차이), 다른 하나는 모든 merge-base부터 PR head까지 바뀐 파일이다. 그래서 `main`에 이미 있는 것과 똑같은 민감한 변경을 담은 PR도 민감이고, 문서만 더한 교차 merge도 민감이다(놓치지 않고 과하게 잡는 쪽). 게이트는 경로의 대소문자를 가리지 않으며, 머지가 충돌하거나 얕은 clone이면 판정 없이 실패한다. 그 밖의 lint 스크립트와 `scripts/lint-baseline.json`, `scripts/dev-stack.sh`, 스모크·화면 스크립트, `package.json`은 기능 PR이 자주 고쳐서 일부러 넣지 않는다. 이 파일들이 약해져도 게이트는 알리지 않으니, 검증과 검토가 잡아야 한다. `PASS`(화면 PR이면 reviewer `REVIEW OK`까지) 뒤 verifier가 Opus로 보안 점검을 한다: 비밀값·실데이터, 인증·인가 약화, 마이그레이션 down·파괴, k8s·워크플로 권한, XSS·주입, 원격 이미지 불러오기 금지. 통과하면 verifier가 첫 줄이 정확히 `보안 점검 통과: <점검한 head SHA 40자>`인 코멘트를 남기고 `security-ok`, 이어서 `automerge`를 붙이고, CI가 머지한다. 걸리거나 애매하면 머지하지 않고 verifier가 주인에게 `[확인]`을 Needs you로 올린다. CI는 write 이상 권한자가 붙인 `security-ok`이고 write 이상 권한자의 코멘트 첫 줄이 지금 head SHA로 그 형식과 정확히 같을 때만 믿는다. 새 push가 오면 `security-ok`와 `automerge`가 떨어진다. 포크 PR은 자동 머지되지 않는다. CI는 PR 쪽이 아니라 base 브랜치 쪽 게이트 스크립트와 경로 목록으로 판정한다. 경로는 `node scripts/owner-gate.mjs origin/main`으로 직접 확인한다.
- 필수 check인 `verify`는 결과를 모으기만 한다. `verify-plan`이 검사할 `main` 커밋과 화면 job 개수를 정하고, `verify-units`가 화면을 뺀 전부를 돌고, `verify-screens`가 화면을 최대 4개 job으로 나눠 찍는다(예상 90장마다 하나, 화면이 안 바뀌면 없음). 화면 job은 저마다 자기 스택을 띄운다. `verify`는 늘 돌고 아무것도 checkout하지 않으며, 필요한 job이 모두 성공했고 모두 같은 `main`과 PR head를 봤고 찍은 장 수의 합이 고른 장 수와 같을 때만 통과한다. 하나라도 실패하거나 취소되거나 건너뛰면 안 될 때 건너뛰었으면 실패한다.
- 라벨을 붙였다고 같은 커밋을 두 번 검증하지 않는다. 라벨 이벤트로 워크플로가 뜨면 `verify-plan` job이 같은 head SHA로 `verify` job이 통과한 앞선 실행을 찾아 그 결과를 다시 쓴다(lint만 다시 돌고 화면 job은 뜨지 않는다). 그 뒤 `main`이 이 PR이 고른 단위나 공통 코드를 바꿨거나, 앞선 실행이 검증한 커밋이 `main`의 조상이 아니면 다시 쓰지 않는다. 여기서 "`main`"은 job이 방금 fetch한 `origin/main` 커밋이고, checkout한 merge 커밋의 첫 부모가 아니다. 전체 검증을 한 실행은 자기가 검사한 `origin/main`을 남긴다. 앞선 실행이 취소됐거나 실패했거나 없거나, 조회에 실패하거나, `origin/main`을 읽지 못하거나, 트리가 `origin/main`에 PR head를 합친 것이 아니면 처음부터 돈다. `verify` job을 건너뛰는 일은 없다. GitHub가 건너뛴 필수 check를 통과로 치기 때문이다. 라벨 이벤트는 진행 중인 실행을 취소하지 않고 끝나기를 기다린다. 그러니 라벨은 실행이 끝난 뒤에 붙이고, 도는 중에 붙였다면 줄 선 실행이 끝날 때까지 건드리지 않는다.
- PR 실행은 바뀐 단위만 보므로, `main` 전체는 매일 새벽(03:30 KST, `schedule`)과 `workflow_dispatch`에서 `VERIFY_ALL=1`로 검사한다. 오토 포스팅 pytest도 돈다. 이 실행은 아무것도 머지하지 않는다.
- 민감한 변경은 따로 PR로 나눠서, 나머지가 기다리지 않고 머지되게 한다.
- PR 열기, 라벨 붙이기, CI 확인은 이 저장소에 로그인한 GitHub CLI(`gh`)로 한다. 클라우드 세션에는 이미 있다. 로컬에서는 첫 PR 전에 `gh auth status`로 확인하고, `gh`가 없으면 설치한 뒤(Windows: `winget install --id GitHub.cli`) 소유자에게 `gh auth login`을 부탁한다. `git push`만으로는 PR이 열리지 않는다.

## 규칙 표

규칙과 그것을 강제하는 수단의 짝이다(pstack `/correct`). "판단" 규칙이 두 번 어겨지면 한 단계 위(아키텍처 → 타입 → lint → 테스트)로 올리고 이 표를 고친다. 실수가 더는 생길 수 없게 되면 줄을 지운다.

| 규칙 | 강제 수단 |
|---|---|
| Java `//` 라인 주석 금지 | lint `java-no-line-comment` (spring 팩) |
| `@RequiredArgsConstructor` 금지 | lint `java-no-required-args-constructor` (spring 팩) |
| `src/main`에서 `@Autowired` 금지 | lint `java-no-autowired-in-main` (spring 팩) |
| 로그는 `[클래스명]`으로 시작 | lint `java-log-class-prefix` (spring 팩) |
| 컨트롤러는 DAO를 쓰지 않음 | lint `java-controller-no-dao` (spring 팩) |
| 계층은 한 방향으로만 의존(데이터 계층은 컨트롤러·서비스를, 서비스는 서블릿·웹 바인딩 타입을 import하지 않음) | lint `java-layer-direction` (project) |
| Lombok `@Data` 금지 | lint `java-no-lombok-data` (project) |
| 빈 `catch` 금지 | lint `java-no-empty-catch` (project) |
| `BOOLEAN` 컬럼 금지 | lint `sql-no-boolean` (spring 팩) |
| 커밋 제목은 `type(scope): 제목` | `commit-msg` 훅 (`.githooks/`) |
| Dockerfile에 `npx vite` 금지 | lint `docker-no-npx-vite` (react 팩) |
| Vite 앱은 `workspaces`에 등록 | lint `web-workspace-registered` (react 팩) |
| Vite 앱은 PWA 파일을 가짐 | lint `web-pwa-files` (react 팩) |
| 날짜는 공통 `DatePicker` | lint `web-use-common-datepicker` (프로젝트) |
| React 훅은 그릴 때마다 같은 순서, 예외 목록 없음 | 루트 `eslint.config.mjs` (`react-hooks/rules-of-hooks`, `verify.sh lint`가 `scripts/lint-hooks.mjs`로 돌린다. `apps/`에 검사하지 못하는 소스가 있어도 떨어진다) |
| 모든 앱은 실제 로그인 길(silent 로그인, 로그인 안 함)로도 열어 본다 | `scripts/e2e-screens.mjs`의 `silent-login`·`login-none` 장면, 빠졌는지는 `--self-test` |
| 번역은 원본과 일치 | lint `doc-translation-in-sync` (zstack 엔진) |
| 코드, 설정, 기본값, 히스토리에 비밀 금지 | lint `secret-no-literal`, `secret-no-k8s-data`, `secret-no-key-files` (zstack 엔진) + CI `secret-scan` |
| 머지는 CI만, 민감한 경로는 verifier 보안 점검(`security-ok`)이나 소유자를 거쳐야 머지 | `main` 브랜치 보호 + CI `verify` 워크플로 + `owner-gate` (`.github/CODEOWNERS`) |
| verify는 바뀐 단위를 돌고, 라벨은 같은 커밋을 다시 검증하지도 건너뛰지도 않는다 | `scripts/verify-scope.mjs`, `scripts/verify-reuse.mjs`와 그 시험(lint가 돌린다) + 매일 전체 실행 |
| 나뉜 CI job은 하나로 센다: 하나라도 실패·취소·건너뜀이면 `verify`가 실패 | `.github/workflows/verify.yml`의 `Collect split results`, 시험은 `scripts/owner-gate.test.mjs`. shard를 합치면 장면 전부: `scripts/e2e-screens.mjs --self-test` |
| 로직 위치, 객체 전달 방식 | 판단: zstack `principle-three-layer-flow` |
| JWT는 게이트웨이만 검증 | lint `jwt-verify-only-in-gateway` (프로젝트), zstack `principle-gateway-trust` |
| 포맷과 계산은 응답에서 | 판단: zstack `principle-thin-client` |
| 코드성 값은 code 테이블 | 판단: zstack `principle-codes-in-tables` |
| ULID 키, Y/N, 테이블 접두사, 제약 이름 | 판단: zstack `principle-data-identity` |
| 공통 UI는 `@myworld/ui-common`에서 | 판단: [`apps/myworld-ui-common/README.md`](apps/myworld-ui-common/README.md) |
| 배운 것이 있는 PR은 블로그 초안을 PR 코멘트로 남기고, 머지되면 blog 서비스가 초안으로 저장하며 발행은 주인이 `/manage`에서 한다 | 판단: `myworld-blog-post` 스킬 |

lint 규칙은 `node scripts/lint-conventions.mjs --list`로 본다. 기존 위반은 `scripts/lint-baseline.json`에 있다. 고친 파일이 baseline에 남으면 lint가 실패하므로 목록은 줄어들기만 한다. `scripts/lint/` 아래 엔진과 팩 규칙은 사본이다. 손으로 고치지 말고 `/zstack:sync`로 갱신한다. 저장소 전용 규칙은 `scripts/lint/project-rules.mjs`에 둔다.

## 테이블 접두사

| 서비스 | 접두사 |
|---|---|
| `myworld-auth` | `auth_`, `portal_` |
| `myworld-portfolio` | `pf_` |
| `myworld-invest` | `inv_` |
| `myworld-plan` | `pl_` |
| `myworld-blog` | `bl_` |
| `myworld-yuunnmy` | `yu_` |
| `myworld-notify` | `nt_` |

새 서비스는 테이블을 만들기 전에 여기에 접두사를 추가한다.

## 프로젝트 스킬 (`.claude/skills/`)

| 스킬 | 쓰는 때 |
|---|---|
| `verify-myworld` | 변경을 끝까지 증명할 때: 로컬 스택, 스모크 흐름, 스크린샷, 증거. 무인 실행의 완료 조건 |
| `myworld-local-run` | 개발하면서 서비스와 앱을 로컬에서 띄울 때. 포트 표가 있다 |
| `myworld-new-service` | 백엔드 서비스나 프론트엔드 앱을 추가할 때 |
| `myworld-deploy` | k3s 배포, 운영 확인, 도메인 변경. 롤아웃 전에 사용자에게 확인한다 |
| `myworld-blog-post` | 배운 것이 있는 PR을 열거나 긴 작업을 마칠 때: 개발 블로그 글로 정리 |
| `myworld-orca-orchestrate` | 작업을 Orca에서 병렬 에이전트로 돌릴 때: 영역마다 워크트리와 PR 하나로 나누고 워커를 감독한다 |

스킬마다 옆에 한국어 `SKILL.ko.md`가 있다. 사람이 읽는 설계 문서는 한국어로 [`docs/`](docs/README.md)에 있다.
