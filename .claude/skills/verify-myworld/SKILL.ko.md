<!-- source: .claude/skills/verify-myworld/SKILL.md sha256:8c7cb015a754 -->
---
name: verify-myworld
description: myworld 변경이 사용자가 보는 그대로 동작하는지 증명한다. 플랫폼 전체(Postgres, Redis, 게이트웨이, auth, portfolio, invest, plan)를 로컬에 띄우고, 게이트웨이를 거친 실제 흐름을 돌리고, 웹앱 스크린샷을 증거로 남긴다. API, 인증, 데이터, 화면 변경을 완료라고 하기 전과 무인 실행의 완료 조건으로 쓴다.
---

# verify myworld

여기 있는 것은 모두 이 컴퓨터에서 로컬 DB를 상대로 돈다. 원격 DB나 운영 도메인에 닿지 않으므로 클라우드 세션과 무인 실행에서도 안전하다. 그것을 어떻게 지키고 확인하는지는 [운영은 건드리지 않는다](#운영은-건드리지-않는다)에 있다.

## 운영은 건드리지 않는다

로컬 확인은 운영 도메인(`zemnnni.com`과 모든 `*.zemnnni.com`)으로 요청을 보내지 않는다. 2026-12-15에 두 번 그런 일이 있었다. 서비스 워커가 Playwright의 `route`를 비켜 가 로컬 토큰을 단 invest 대시보드 요청 약 98건을 `api.zemnnni.com`으로 재시도했고, Dockerfile로 구운 portfolio 이미지가 `.env.production`을 읽어 로컬 토큰을 운영으로 보냈다. 게이트웨이가 모두 401로 거부했지만, 애초에 이 컴퓨터를 떠나지 말았어야 했다.

- 운영 토큰이나 운영 API로 검증하지 않는다. 운영 확인은 `myworld-deploy` 절차이고 `myworld-ops`만 한다.
- 로컬 확인용 앱 이미지는 로컬 게이트웨이를 보게 굽는다.

  ```bash
  docker build -f apps/<앱 폴더>/Dockerfile --build-arg VITE_MODE=development --label myworld.checkout=$PWD -t <앱 폴더>:verify .
  docker run --rm <앱 폴더>:verify sh -c "grep -rl 'api\.zemnnni\.com' /usr/share/nginx/html/assets || echo clean"
  ```

  `VITE_MODE=development`면 Vite가 `.env.production` 대신 `.env`와 `.env.development`를 읽어 모든 API 주소가 `http://localhost:8080`(변수가 없을 때 앱이 쓰는 기본값)이 된다. 기본값은 `production` 그대로라 CI와 k3s 이미지는 바뀌지 않는다. 두 번째 명령은 `clean`을 출력해야 한다. 헤더의 `*.zemnnni.com` 링크와 blog의 `llms.txt` `<link rel="alternate">`는 사용자가 누르는 링크지 요청이 아니므로 남아도 된다.
- Playwright로 화면을 열 때는 맨 `browser.newContext` 대신 `scripts/e2e-prod-guard.mjs`의 `newGuardedContext(browser, options, sink)`를 쓴다. 서비스 워커를 막고(`serviceWorkers: 'block'`), 운영 도메인으로 가는 요청을 모두 끊어 `sink`에 넣는다. `fetch`, XHR, `EventSource`, 페이지 리소스, WebSocket(`routeWebSocket`)이 여기에 걸리고, 그래도 route를 비켜 간 요청은 `request` 리스너가 함께 센다. `e2e-screens.mjs`가 이것을 쓰고, `운영 도메인 요청: N건`을 출력하며, N이 0보다 크면 실패한다. 따로 짠 Playwright 스크립트도 똑같이 한다: 1건이라도 있으면 실패다.
- 페이지 밖에서 나가는 요청은 가드가 보지 못한다: `page.request`, `context.request`, Node의 `fetch`, `curl`. 이런 요청은 보내기 전에 `assertLocalUrl(url)`로 주소를 확인하거나 `gateway` 상수(`http://localhost:8080`)를 쓴다. `e2e-smoke.mjs`는 이미 localhost가 아닌 게이트웨이를 거부한다.
- `node scripts/e2e-prod-guard.mjs --self-test`는 운영 도메인 자리에 `.invalid` 도메인을 세워, 운영을 건드리지 않고 가드를 확인한다. `verify:e2e`가 화면 확인 전에 돌린다.
- 결과에 `운영 도메인 요청: 0건`과 그 숫자의 출처를 적는다. 0보다 크면 확인은 실패다. 앱을 구운 주소를 고치고, 그대로 다시 돌리지 않는다.
- 예외는 `e2e/blog-draft.mjs --prod` 하나다: 주인 세션에서 주인이 로그인해 블로그 초안 하나를 올린다. 검증·무인 실행은 이것을 쓰지 않고, `--local`만 쓴다. 허용 목록은 [`e2e/README.md`](../../../e2e/README.md)에 있다.

### 운영 DB도 건드리지 않는다

로컬 확인은 운영 DB(`k8s/02-configmaps.yaml`의 `DB_URL`·`SPRING_DATASOURCE_URL` 값)에 연결하지 않는다. `npm run stack:up`은 이미 로컬 Postgres만 쓴다: `dev-stack.sh`가 모든 서비스에 `127.0.0.1:55432`와 로컬 계정을 준다. 로컬 클러스터(kind 등)는 그렇지 않다. `k8s/` 매니페스트에 운영 값이 들어 있기 때문이다.

- 로컬 클러스터에는 `scripts/k8s-local-guard.mjs`를 통과한 매니페스트만 올린다. `k8s/02-configmaps.yaml`이나 `k8s/`의 어떤 파일도 그대로 apply하지 않는다.

  ```bash
  node scripts/k8s-local-guard.mjs k8s/                 # 운영 값마다 파일:줄, 종류/이름, 키를 출력하고 실패한다
  OUT=$(node scripts/k8s-local-guard.mjs --rewrite k8s/02-configmaps.yaml k8s/03-gateway.yaml | tail -1)
  kubectl --context kind-<이름> apply -f "$OUT"
  ```

  `--rewrite`는 운영 DB 자리에 로컬 DB(`--local-db`, 기본 `host.docker.internal:55432`)를, 운영 도메인 자리에 `*.localhost`(`--local-domain`)를 넣어 저장소 밖 임시 폴더에 쓰고, 다시 검사한 뒤 그 폴더를 출력한다. 주석을 뺀 모든 값을 보며, base64로 적힌 `Secret` data도 풀어서 본다. `base64` 명령처럼 여러 줄로 감싼 값도 이어 붙여 푼다. 철자는 `jdbc:postgresql://`, `postgres://`, `host= port=`, 그리고 호스트만 따로 둔 값(`PGHOST`, `DB_HOST`)이다. 운영 `Ingress`나 `ClusterIssuer`도 걸린다. 올리면 운영 도메인으로 ACME 확인이 나가기 때문이다. 렌더한 매니페스트를 파이프로 넘길 때는 표준 입력으로 `-`를 준다.

  한계: 가드는 목록에 적힌 이름을 맞춰 보므로 일부러 숨긴 값은 놓친다. 큰따옴표 안의 `\` 줄 이음, `\x2e` 같은 이스케이프, 앞자리 0을 붙인 옥텟, 정수나 16진수로 적은 IP, IP를 품은 DNS 이름(`*.nip.io`)이나 운영 DB를 가리키는 다른 DNS 이름이 그렇다. 그런 이름은 `--prod-db <host[:port]>`(도메인은 `--prod-domain`)로 더하고, 매니페스트를 그런 모양으로 직접 쓰지 않는다.
- 로컬 클러스터에 `k8s/01-secrets.local.yaml`을 올리지 않는다. 운영 저장소·메일·결제 키가 들어 있다. 로컬 클러스터에는 따로 만든 로컬 값을 준다.
- `k8s/deploy.sh --local`은 검증용이 아니다: `k8s/` 매니페스트를 그대로, 그 시크릿 파일이 있으면 함께 적용한다. 검증은 가드를 통과한 매니페스트로 한다.
- `node scripts/k8s-local-guard.mjs --self-test`는 지어낸 주소(`.invalid` 도메인, 문서용 IP `192.0.2.x`)로 가드를 확인한다. 운영에 연결하지 않는다.
- 결과에 `운영 DB 연결 시도: 0건`과 그 숫자의 출처를 적는다: 올린 매니페스트가 가드를 통과했고, 파드 로그(`kubectl logs`)에 운영 DB 호스트가 없다. 0보다 크면 확인은 실패다.

## 기동

```bash
npm run stack:up          # bash scripts/dev-stack.sh up [서비스...]
```

- Postgres를 55432, Redis를 56379에 띄우고(로컬 바이너리, 없으면 Docker), 서비스마다 DB와 계정을 만들고, 서비스 5개를 로컬 전용 설정으로 띄우고, 서비스별 시드 SQL을 적용하고, `/health`를 기다린다.
- `✓ 로컬 스택 준비됨`이 나오면 준비된 것이다. 빈 상태에서 약 40초.
- 다시 돌려도 안전하다. 이미 떠 있는 서비스는 건드리지 않고 다시 빌드하지 않는다. 바꾼 백엔드 코드를 반영하려면 `npm run stack:down` 후 `npm run stack:up`.
- `bash scripts/dev-stack.sh env <서비스>`는 서비스 하나를 손으로(예: IDE에서) 띄울 때 쓸 환경 변수를 출력한다.

## 점검

```bash
npm run stack:status
```

모든 줄이 `up`이나 `healthy`여야 한다. 내려간 서비스가 있으면 `.dev/logs/<서비스>.log`를 읽는다. `/health`가 `401`이면 접근 정책 시드가 들어가지 않은 것이다. 기동 출력의 `시드 적용` 줄을 확인한다.

## 조작

| 무엇 | 명령 | 증명하는 것 |
|---|---|---|
| API 흐름 | `node scripts/e2e-smoke.mjs` | 가입, 로그인, 토큰 없이 401, `X-User-Id`로 본인 조회, 서비스 회원(가입 전 403), 링크가 있는 포트폴리오 생성·목록·삭제, invest 대시보드, plan 캘린더와 일정 기간 조회, 로그아웃이 모든 곳에서 토큰을 무효화 |
| 화면 | `node scripts/e2e-screens.mjs --changed`, `--all`, `<앱>`, `<앱> <경로>` | 웹앱의 주요 화면과 상태(빈 상태, 데이터 있음, 로딩, 오류, 대화상자)가 데스크톱·휴대폰 폭과 라이트·다크 테마로 뜨고, 페이지 예외, 로컬 요청 실패, 찾지 못한 조작, 운영 도메인 요청이 없음 |
| 전부 | `npm run verify:e2e` | 기동, 바뀐 Go 모듈과 auth(Java)의 통합 테스트, 스모크 흐름, main 이후 바뀐 웹앱 화면(모든 앱은 `E2E_SCREENS_ALL=1`) |

`verify:e2e`는 `--changed`로 돈다: 브랜치를 머지하면 main에서 `apps/<앱>/` 폴더나 `APPS.<앱>` 장면이 바뀌는 앱만(커밋 안 한 파일과 추적 안 된 파일도 센다). `apps/myworld-ui-common/`, 루트 npm 파일, 화면 실행기가 바뀌면 모든 앱을 돌고, 화면 파일이 하나도 안 바뀌면 이유를 찍고 종료 코드 0으로 화면을 건너뛴다. CI는 main 머지 뒤 모든 앱을 돈다. CI는 고른 장면을 최대 4개 job으로 나눠 찍는다. 예상 장 수가 30장을 넘는 앱은 장면 2~3묶음으로 나눠 각자 vite 포트로 돌고, 예산은 15분이다. 규칙과 예시는 [`docs/how-to/screen-e2e.md`](../../../docs/how-to/screen-e2e.md)에 있다.

화면 확인은 루트 `devDependencies`의 `playwright`를 쓰므로 새 워크트리는 `npm ci`만 하면 된다. 브라우저는 `npm ci`에 들어 있지 않다. 브라우저가 없는 기기에서는 `npx playwright install chromium`을 한 번 돌린다.

새 엔드포인트를 확인하려면 `scripts/e2e-smoke.mjs`에서 가장 가까운 단계 옆에 단계를 더한다. 실행마다 새 사용자를 만들므로 단계가 남은 데이터에 기대지 않는다.

손으로 호출할 때는 게이트웨이로 로그인해서 토큰을 재사용한다.

```bash
curl -s -X POST localhost:8080/api/v1/users -H 'Content-Type: application/json' -d '{"loginId":"verify-me1","password":"Me-test-1!","nickname":"me"}'
TOKEN=$(curl -s -X POST localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' -d '{"loginId":"verify-me1","password":"Me-test-1!"}' | node -pe 'JSON.parse(require("fs").readFileSync(0)).data.accessToken')
curl -s localhost:8080/api/v1/portfolios -H "Authorization: Bearer $TOKEN"
```

항상 게이트웨이(8080)를 거친다. 게이트웨이가 토큰을 검증하고 `X-User-Id`를 넣는다. 서비스 포트를 직접 부르면 그 과정이 빠져 동작이 다르다.

## 증거

- 스모크는 모든 요청과 응답을 `.dev/evidence/smoke-<시각>.json`에 남긴다.
- 스크린샷은 `.dev/evidence/screens/<시각>/<앱>-<화면>-<desktop|mobile>-<light|dark>.png`에 남는다. 같은 폴더의 `summary.json`에 스크린샷마다 가로 넘침과 24px 미만 터치 대상(WCAG 2.2 2.5.8)을 적는다.
- 화면 목록은 `scripts/e2e-screens.mjs`의 `APPS`다. 앱에 화면을 더하면 여기에도 더한다. 로딩·오류 상태는 브라우저에서 앱의 데이터 요청을 보류하거나 실패시켜 만들므로 서비스는 건드리지 않는다. 관리자 화면은 로컬 auth DB에서만 그 사용자에게 `ROLE_ADMIN`을 준다.
- 증명 기준: 사용자가 게이트웨이를 거쳐 가는 실제 경로를 쓰고, 테스트 전용 엔드포인트는 쓰지 않는다. "컴파일된다"가 아니라 응답 본문이나 스크린샷을 보인다. 쓰기는 API로 다시 읽어 확인한다.
- `⚠ 외부 리소스` 경고는 제한된 네트워크가 막은 CDN 파일(웹 폰트, 카카오 SDK) 목록이다. 실패가 아니다. 운영 도메인은 이 목록에 들어가지 않고 `운영 도메인 요청: N건` 줄에 따로 세며, 1건이라도 있으면 실패다.

## 보고

검증 워커는 결과를 이 형식으로 올린다(사용자에게 보이는 글이므로 한글). Orca 팀 작업에서 CI 결과로 판정할 때는([`docs/how-to/orca-bot-team.md`](../../../docs/how-to/orca-bot-team.md)) `명령`과 `증거`에 CI 실행 URL을 적는다.

```
검증: PASS | FAIL
명령: npm run verify:e2e (실제로 돌린 명령)
증거: .dev/evidence/... (스모크 JSON, 스크린샷 폴더)
운영 도메인 요청: 0건 (e2e-screens 출력 또는 newGuardedContext 집계, 이미지면 번들 grep 결과)
운영 DB 연결 시도: 0건 (dev-stack 은 127.0.0.1:55432 만 쓴다, 로컬 클러스터면 k8s-local-guard 통과 + 파드 로그에 운영 DB 호스트 없음)
정리: stack:down, 지운 컨테이너·이미지·builder, 끈 프로세스
```

`운영 도메인 요청` 줄은 API만 확인할 때도 빼지 않는다. 그때는 `0건 (e2e-smoke 는 localhost 게이트웨이만 받는다)`으로 적는다. `운영 DB 연결 시도` 줄도 빼지 않고, 1건이라도 있으면 실패다.

## 정리

```bash
npm run stack:down
```

이 스택이 띄운 프로세스만 끄고, 그다음 Redis와 Postgres를 끈다. 데이터는 다음 기동을 위해 `.dev/pg`에 남는다. `.dev/evidence/`의 증거는 지우지 않는다. 빈 DB로 시작하려면 `.dev/`를 지운다.

확인이 끝나면 PASS든 FAIL이든 바로 정리한다. Docker Desktop은 여러 에이전트가 같이 쓴다.

1. `npm run stack:down`, 그다음 `docker ps`로 myworld 컨테이너가 남지 않았는지 확인한다.
2. 확인용으로 만든 컨테이너, 이미지, buildx builder는 내보낸 뒤 지운다.
3. 띄운 프로세스를 모두 끈다: dev 서버, `go run`, java와 gradle, node, Playwright 브라우저, `kubectl port-forward`.
4. Docker 차례를 맡은 쪽(Orca 팀 작업에서는 `myworld-verifier`)에게 "스택 반납"을 알린다. Docker Desktop은 그쪽이 끄라고 할 때만 끈다.
5. 워커는 끝 보고에 정리한 내용을 적는다.

`npm run stack:clean`이 이 체크아웃의 1~3단계를 한다: 끌 것을 출력하고 끈다(`--dry-run`이면 출력만 한다). 다른 체크아웃의 스택, 무관한 컨테이너, Docker Desktop은 건드리지 않는다.

## 기능 지도

| 기능 | 사용자 진입점 | 조작 | 증명하는 끝 상태 |
|---|---|---|---|
| 가입과 로그인 | 인증 웹 (5173) | 스모크 2–3단계 | subject가 새 사용자인 `accessToken` |
| 통합 로그아웃 | 아무 앱의 로그아웃 | 스모크 마지막 단계 | 옛 토큰이 모든 서비스에서 401 |
| 서비스 회원 | 앱 첫 방문 | 스모크 회원 단계 | 가입 전 403, 가입 후 200 |
| 링크가 있는 포트폴리오 CRUD | 포트폴리오 웹 (5174) | 스모크 portfolio 단계, `e2e-screens portfolio` | 만든 항목과 링크가 목록에 나오고 삭제됨 |
| plan 캘린더와 일정 | 일정 웹 (5176) | 스모크 plan 단계, `e2e-screens plan` | 새 일정이 기간 조회에 나옴 |
| invest 대시보드 | 투자 웹 (5175) | 스모크 invest 단계, `e2e-screens invest` | 새 사용자에게 `hasKeys=false`로 응답 |

## 주의

- 관리자, OAuth(Google, 카카오), 메일, 푸시, 증권사, 오브젝트 스토리지는 외부 키가 필요해 여기서 다루지 않는다.
- 앱마다 다크 모드를 두는 곳이 다르다(`localStorage` 키, portfolio는 계정 설정). 화면 확인은 브라우저의 색 구성표와 함께 앱이 읽는 그 값을 맞춘다. auth 앱은 다크 화면이 없다.
- Vite 앱은 `dev` 스크립트의 포트를 쓴다. 화면 확인 전에 손으로 띄운 개발 서버는 끈다.
