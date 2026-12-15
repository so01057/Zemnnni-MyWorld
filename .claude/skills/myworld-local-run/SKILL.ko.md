<!-- source: .claude/skills/myworld-local-run/SKILL.md sha256:31c184fa26aa -->
---
name: myworld-local-run
description: myworld 백엔드 서비스와 프론트엔드 앱을 로컬에서 띄운다. 기능을 실제로 호출하거나 화면을 열어 확인해야 할 때 쓴다.
---

# myworld local run

변경을 증명하려면 바뀐 서비스와 그 앞의 게이트웨이를 띄워 실제로 호출한다. 이 스킬은 띄우는 법까지다. 반복해서 쓰는 증명(스모크 흐름과 스크린샷)은 `verify-myworld` 스킬이다.

## 포트

| 구분 | 모듈 | 포트 |
|---|---|---|
| 게이트웨이 | `myworld-gateway` | 8080 |
| 인증 | `myworld-auth` | 8081 |
| 포트폴리오 | `myworld-portfolio` | 8082 |
| 투자 | `myworld-invest` | 8083 |
| 일정 | `myworld-plan` | 8084 |
| 인증 웹 | `apps/myworld-auth-ui-web` | 5173 (vite 기본값) |
| 어드민 웹 | `apps/myworld-admin-ui-web` | 5178 |
| 포트폴리오 웹 | `apps/myworld-portfolio-ui-web` | 5174 |
| 투자 웹 | `apps/myworld-invest-ui-web` | 5175 |
| 일정 웹 | `apps/myworld-plan-ui-web` | 5176 |
| 홈 | `apps/myworld-home-web` | 5180 |

원본은 각 모듈의 `application.yml` `server.port`와 앱 `package.json`의 `dev` 스크립트다. 표와 다르면 원본을 믿고 표를 고친다.

## 준비

- Java 17 이상, Node 20.
- `playwright`는 루트 `devDependencies`에 있어 `npm ci`만으로 설치된다. 따로 설치하지 않는다. 브라우저는 내려받지 않으므로 브라우저가 없는 기기에서는 `npx playwright install chromium`을 한 번 돌린다.
- 기본은 로컬 스택이다. `npm run stack:up`이 Postgres, Redis, 모든 백엔드 서비스를 로컬 DB로 띄운다(`verify-myworld` 스킬 참고). 오프라인과 클라우드 세션에서도 된다.
- 원격 개발 DB는 사용자 본인의 세션에서만 쓴다. 각 서비스의 `spring.datasource`가 환경 변수로 읽는다. 비밀번호를 명령, 문서, 커밋에 쓰지 않는다.

## 백엔드

```bash
npm run stack:up                       # 모든 서비스, 로컬 DB
bash scripts/dev-stack.sh up plan      # 일부 서비스만
bash scripts/dev-stack.sh env plan     # 서비스 하나를 손으로 띄울 때 쓸 환경 변수
```

- 서비스 하나를 IDE나 `./gradlew :<모듈>:bootRun`으로 띄우려면 스택으로 인프라를 먼저 띄우고 `bash scripts/dev-stack.sh env <서비스>`의 환경 변수를 export한다. 로그에 `Started ...Application`이 나오면 준비된 것이다.
- 게이트웨이는 DB 없이 뜬다. `GatewayApplication`이 `DataSourceAutoConfiguration`을 제외한다.
- auth는 Flyway(`myworld-auth/src/main/resources/db/migration`)로 스키마를 만들고, Hibernate는 맞는지만 확인한다. 테이블을 바꿀 때는 새 `V<번호>__<설명>.sql`을 추가하고, 이미 적용된 파일은 고치지 않는다.
- Go 서비스(portfolio, invest, plan, blog)는 기동할 때 goose로 스스로 마이그레이션한다(`myworld-<서비스>/migrations/<다섯 자리 번호>_<설명>.sql`, 첫 줄 `-- +goose Up`). 다음 번호로 추가하고, 이미 적용된 파일은 고치지 않는다. 로그에 `[main] listening`이 나오면 준비된 것이다.
- 확인은 게이트웨이(8080)를 거쳐 호출한다. 게이트웨이가 JWT를 검증하고 `X-User-Id`를 넣어 주므로, 내부 서비스 포트를 직접 부르면 인증 동작이 다르다.

## 프론트엔드

```bash
npm ci
npm run dev --workspace=<앱 이름>
```

자주 쓰는 앱은 루트 스크립트가 있다. `npm run auth:dev`, `admin:dev`, `portfolio:dev`, `plan:dev`.

화면 확인은 Playwright로 열어 스크린샷을 남긴다. 라이트, 다크, 모바일 폭을 모두 본다.

## 정리

`npm run stack:down`은 스택이 띄운 것을 끈다. 그 밖에는 내가 띄운 프로세스만 끈다. 프로세스 이름으로 일괄 종료하지 않는다. 사용자가 이미 띄워 둔 인스턴스가 있으면 같은 포트에 겹쳐 띄우지 않는다.

PASS든 FAIL이든 끝나면 띄운 것을 모두 끄고(dev 서버, `go run`, java와 gradle, node, Playwright 브라우저, `kubectl port-forward`), 만든 컨테이너, 이미지, buildx builder는 내보낸 뒤 지운다. `npm run stack:clean`이 이 체크아웃의 스택, 라벨 붙은 컨테이너, 포트 점유 프로세스를 한 번에 끈다(`--dry-run`이면 목록만). Docker Desktop은 같이 쓴다: Docker 차례를 맡은 쪽(Orca 팀 작업에서는 `myworld-verifier`)에게 "스택 반납"을 알리고, 그쪽이 끄라고 할 때만 끈다. 전체 규칙은 `CLAUDE.md`의 "확인이 끝나면 정리한다"에 있다.
