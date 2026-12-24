# auth · gateway

어느 봇이든 auth나 gateway를 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 서비스: `myworld-auth/`, `myworld-gateway/` (Spring Boot, Java)
- 공통 라이브러리: `myworld-common/` (Java). 쓰는 서비스: auth, gateway. invest는 Go로 바뀌어 `settings.gradle`에서 빠졌다.
- 화면: `apps/myworld-auth-ui-web/`, `apps/myworld-admin-ui-web/`
- 테이블: `auth_`, `portal_`. 스키마는 Flyway로 관리하고 Hibernate는 검증만 한다(B-8).

## 지켜야 할 것

- auth와 gateway는 Spring으로 남는다. Go 전환 대상이 아니다(2026-12-11 주인 결정).
- JWT 검증은 gateway에서만 한다(lint `jwt-verify-only-in-gateway`). 플랫폼 멤버십과 서비스별 멤버십은 다르다(zstack `principle-gateway-trust`).
- 이 영역 PR은 모두 CODEOWNERS 경로라 `needs-owner`가 붙고, verifier의 보안 점검을 거친다. 통과하면 첫 줄이 정확히 `보안 점검 통과: <점검한 head SHA 40자>`인 코멘트와 `security-ok`, `automerge`로 자동 머지되고, 걸리면 주인이 확인한다. spec에 `Sensitive: yes`.
- `myworld-common/`을 바꾸면 그 라이브러리를 쓰는 서비스 전부의 verify를 통과해야 한다.
- 보안·인증 정책 판단은 그 단계의 봇이 Needs you로 주인에게 묻는다.
- gateway의 `INVEST_OWNER_USER_ID`는 시크릿 `myworld-invest-owner-secret`에서 읽는다(optional). 없거나 비면 invest API는 모든 사용자에게 403이다. 값은 서버에만 두고 저장소에 올리지 않는다.
- yuunnmy API(`/api/v1/yuunnmy/**`)는 yuunnmy 정회원만 쓴다(Claude 하루 호출 한도를 아무 가입자나 쓰지 못하게). 정회원은 사용 신청과 관리자 승인으로만 된다([yuunnmy.md](yuunnmy.md) "사용 신청과 승인"). 운영은 그 앞에서 gateway 허용 사용자 검사도 켠다(허용 목록 두 명, 2026-12-19 주인 요청). 목록 밖 사용자는 404를 받는다. 아래 "yuunnmy 허용 사용자 검사"를 본다.
- 운영 gateway의 yuunnmy 값: `YUUNNMY_SERVICE_URL`(`http://myworld-yuunnmy-service:8086`)과 `YUUNNMY_ALLOWED_CHECK_ENABLED`(`true`)는 ConfigMap `myworld-gateway-config`, `YUUNNMY_ALLOWED_USER_IDS`는 시크릿 `myworld-yuunnmy-allowed-secret`(optional)에서 읽는다(`k8s/03-gateway.yaml`). 이 시크릿에 쓸 계정의 user ID를 넣는다(주인 ID 포함). 시크릿이 없거나 비면 yuunnmy API는 모든 사용자에게 404다. 사용자 ID라 값은 서버에만 두고 저장소에 올리지 않는다.
- CORS 기본 Origin 목록에 `https://yuunnmy.zemnnni.com`과 `https://notify.zemnnni.com`이 있다(`CorsConfigurationTest`). 이 목록은 ConfigMap이 아니라 이미지 안 `application.yml`의 기본값이다(운영에 `CORS_ALLOWED_ORIGINS` 값이 없다). Origin을 더하면 gateway 이미지를 새로 빌드해 내보내야 운영에 반영된다.
- 운영 gateway Deployment는 `revisionHistoryLimit`이 0이라 `rollout undo`가 안 된다. 되돌릴 때는 배포 전에 단 이미지 백업 태그를 되살리고, 배포 전에 뽑아 둔 옛 매니페스트를 apply한다.

## 로그인 뒤 돌려보내기와 refresh 쿠키 (T-58c)

- auth-ui는 로그인 뒤 `redirect_uri`로 돌려보낼 때 주소에 access token을 붙이지 않는다. 앱은 돌아온 뒤 refresh 쿠키로 `POST /api/v1/auth/silent`를 불러 토큰을 받는다. 흐름, silent가 되는 조건, 고리 막기는 [jwt-security.md](../../explanation/jwt-security.md) 4.4에 있다. `redirect_uri` 허용 목록 검사(`apps/myworld-auth-ui-web/src/redirect.js`)는 그대로다. 이제 토큰 유출이 아니라 오픈 리다이렉트를 막는다. 로그인 화면의 "돌아가기" 버튼도 이 검사를 통과한 주소로만 가고, 통과하지 못하면 버튼이 없다(전에는 검사 없이 `redirect_uri`를 그대로 썼다. `javascript:` 주소가 로그인 화면 출처에서 돌 수 있었다).
- 그래서 auth-ui에서 gateway로 가는 요청 중 refresh 쿠키를 받거나 보내는 것(`auth/silent`, `auth/login`, `auth/oauth/confirm/{token}`, `auth/oauth/register`)은 모두 `credentials: 'include'`여야 한다. 다른 출처 요청이라 이 값이 없으면 브라우저가 응답의 `Set-Cookie`를 버린다.
- 소셜 로그인 뒤 refresh 쿠키가 저장되지 않던 문제(2026-12-23 고침): `oauth/confirm`, `oauth/register` 두 fetch에 `credentials: 'include'`가 없어, 서버가 보낸 refresh 쿠키가 저장되지 않았다. 소셜 로그인 사용자는 주소의 토큰으로만 들어갔고 access token이 만료되면(기본 60분) 다시 로그인해야 했다. 화면의 두 요청만 고쳤고 서버와 gateway는 그대로다. `oauth/pending/{token}` 조회는 쿠키가 필요 없어 그대로 둔다.
- 앱의 출처가 gateway CORS 허용 목록에 없으면 그 앱은 silent가 되지 않아 로그인할 수 없다(전에는 주소의 토큰으로 들어간 뒤 API 호출에서 막혔다). 새 화면 앱을 더할 때 CORS Origin을 함께 더한다.

## 포털 서비스 목록 (`portal_services`)

- 홈 화면(`apps/myworld-home-web`)은 `GET /api/v1/portal/services`(공개)로 보이는 줄(`visible_yn` 'Y')을 `sort_order`, `name` 순서로 받아 카드로 그린다. 고정 카드는 없다. 목록에 있는 줄만 보인다.
- 줄은 auth 마이그레이션 시드로 들어가 로컬과 운영이 같다. V2가 invest, portfolio, auth, admin 넷을, V6이 plan, blog, notify 셋을 넣는다(T-57p). yuunnmy는 두 사람만 쓰는 서비스라 넣지 않는다(주인 결정).
- 시드는 `ON CONFLICT (service_key) DO NOTHING`이다. 이미 있는 줄은 고치지 않는다. 그래서 이름·설명·순서 같은 글은 관리자 화면(`apps/myworld-admin-ui-web`)의 서비스 탭에서 고치고, 그렇게 고친 값은 뒤의 마이그레이션이 덮어쓰지 않는다. 새 서비스를 목록에 더할 때는 새 마이그레이션 파일로 넣는다. 이미 적용된 파일은 고치지 않는다.
- 홈 화면은 줄을 `category`로 묶어 보인다. 묶음 순서는 정하는 코드가 따로 없고, 목록에서 그 값이 처음 나온 순서다. 시드 그대로면 금융 · 투자(Invest) / 커리어(Portfolio, Blog) / 시스템(ID, Admin, 알림) / 생활(Plan)이고, 묶음 안은 `sort_order` 순서다.
- 묶음 이름표는 화면의 `CATEGORY_LABEL`에 있다(`finance`, `career`, `dev`, `system`, `life`). 여기 없는 `category` 값은 그 글자 그대로 묶음 제목이 된다. 새 값을 쓰려면 이름표를 먼저(또는 함께) 내보낸다. `PortalServiceSeedMigrationTest`가 시드의 `category`가 이 목록 안에 있는지 본다.

## 라우트 (`myworld-gateway/src/main/resources/application.yml`)

| 경로 | 서비스(기본 주소) | 환경변수 | 인증 |
|---|---|---|---|
| `/api/v1/auth/**`, `/api/v1/users/**`, `/api/v1/portal/**`, `/oauth2/**`, `/login/oauth2/**` | auth (`localhost:8081`) | `AUTH_SERVICE_URL` | 로그인·가입 등 일부 공개 |
| `/api/v1/portfolios/**`, `/api/v1/portfolio/**`, `/api/v1/membership/**`, `/api/v1/tech-stacks/**`, `/api/v1/codes/**` | portfolio (`localhost:8082`) | `PORTFOLIO_SERVICE_URL` | tech-stacks·codes 조회만 공개 |
| `/api/v1/invest/**` | invest (`localhost:8083`) | `INVEST_SERVICE_URL` | JWT + invest 주인 검사 |
| `/api/v1/plan/**` | plan (`localhost:8084`) | `PLAN_SERVICE_URL` | JWT |
| `/api/v1/blog/**` | blog (`localhost:8085`) | `BLOG_SERVICE_URL` | 공개(토큰이 있으면 헤더를 붙인다) |
| `/api/v1/yuunnmy/**` | yuunnmy (`localhost:8086`) | `YUUNNMY_SERVICE_URL` | JWT (+ yuunnmy 허용 사용자 검사, 목록 밖은 404. 운영은 켬·로컬은 끔). 정회원 검사는 yuunnmy가 한다 |
| `/api/v1/notify/**` | notify (`localhost:8087`) | `NOTIFY_SERVICE_URL` | JWT. 로그인한 사용자 누구나(허용 목록 없음). 토큰은 `Authorization` 헤더로만 받는다 |
| `/<서비스>/health` | 각 서비스의 `/health`로 RewritePath | 위와 같음 | 공개 |

## 게이트웨이가 서비스에 넘기는 헤더

인증된 요청(서명·만료·로그아웃 검사를 지난 토큰)에 `JwtAuthorizationFilter`가 넷을 붙인다. 서비스는 JWT를 보지 않고 이 헤더만 믿는다.

| 헤더 | 값 | 이름을 둔 곳 |
|---|---|---|
| `X-User-Id` | 토큰의 `sub`(사용자 ULID) | `AuthConstants.HEADER_USER_ID` |
| `X-User-Role` | 토큰의 `role` | `AuthConstants.HEADER_USER_ROLE` |
| `X-User-Token-Iat` | 토큰 발급 시각 `iat`. 초 단위 유닉스 시각, 숫자만 | `JwtAuthorizationFilter.HEADER_USER_TOKEN_IAT` |
| `X-User-Token-Exp` | 토큰 만료 시각 `exp`. 초 단위 유닉스 시각, 숫자만 | `JwtAuthorizationFilter.HEADER_USER_TOKEN_EXP` |

- 밖에서 이 이름으로 보낸 헤더는 `HeaderSanitizerFilter`가 맨 앞에서 모두 지운다. 토큰이 없거나 틀린 요청, 공개 경로도 같다. 이름의 대소문자가 다르거나 같은 이름이 여러 번 와도 지워진다(`HttpHeaders`는 이름의 대소문자를 가리지 않고 `remove`는 그 이름의 값을 전부 지운다). 인증된 요청에서는 `JwtAuthorizationFilter`가 값을 하나로 덮어쓰고, 토큰에 `iat`나 `exp`가 없으면 그 헤더를 지운다. 그래서 서비스에는 헤더마다 값이 하나이거나 없다.
- 발급·만료 시각은 오래 열려 있는 연결(SSE)을 받는 서비스가 쓴다. 게이트웨이는 연결을 열 때 한 번만 토큰을 검사하므로, 서비스가 만료 시각에 맞춰 연결을 끊고 발급 시각을 로그아웃 시각과 비교해야 만료되거나 로그아웃된 토큰으로 연 연결이 남지 않는다(T-57n). 단위에 주의한다: 헤더는 초, Redis의 로그아웃 시각(`auth:logout:{userId}`)은 밀리초다. JJWT가 `iat`를 초로 적어서 게이트웨이의 비교(`iat` 밀리초 값 <= 로그아웃 시각)는 초 아래를 버린 값으로 한다. 서비스도 `헤더 값 * 1000 <= 로그아웃 시각`이면 끊는다.
- Go 서비스는 `go-common/authheader`의 `TokenIssuedAt(r)`, `TokenExpiresAt(r)`로 읽는다. 둘 다 `(time.Time, bool)`을 돌려주고, 헤더가 없거나 여러 번 왔거나 숫자만으로 된 양수가 아니면 `false`("모름")다. 오류를 내지 않는다. 모를 때 어떻게 할지(예: 연결을 받지 않거나 짧게만 연다)는 읽는 서비스가 정한다. 게이트웨이를 거친 로그인 요청이면 늘 값이 있다.
- 값은 비밀이 아니지만 로그에 남기지 않는다.
- 테스트: `JwtAuthorizationFilterTest`(토큰의 값과 같은지, 위조 값이 바뀌는지, 공개 경로에서 지워지는지), `NotifyRouteTest`(게이트웨이를 실제로 띄우고 소켓에 헤더 줄을 그대로 써서 대소문자·중복 변형이 notify에 닿지 않는지).

## notify 라우트와 오래 열린 연결(SSE)

- notify는 게이트웨이가 넣는 `X-User-Id`를 그대로 믿는다. 그래서 `/api/v1/notify/**`를 `JwtAuthorizationFilter`의 공개 경로에 넣지 않는다. 로그인 없이 여는 것은 `/notify/health` 하나다. `NotifyRouteTest`가 게이트웨이를 실제로 띄워 토큰 없는 요청 401, 밖에서 보낸 `X-User-Id`·`X-User-Role`이 토큰의 값으로 바뀌는 것, `;x=1`·`%2F`·퍼센트 인코딩·`//`·`..` 변형으로 토큰 없이 notify에 닿지 못하는 것을 본다.
- 토큰은 `Authorization` 헤더로만 받는다(T-58b). `JwtAuthorizationFilter`는 주소의 `?access_token=` 쿼리를 읽지 않는다. 주소는 접근 로그, 브라우저 기록, Referer에 남기 때문이다. notify만이 아니라 invest, yuunnmy, plan을 포함한 모든 경로가 같다(전에는 notify만 예외로 쿼리 토큰을 받지 않았다).
  - 헤더 없이 쿼리 토큰만 온 요청은 보호 경로에서 401이고, 공개 경로에서는 토큰 없는 요청으로 지나간다(`X-User-*` 헤더가 붙지 않는다). 헤더와 쿼리가 함께 오면 헤더의 토큰만 본다. 쿼리 값은 게이트웨이 로그에 남지 않는다(로그의 `path`는 쿼리를 뺀 경로다).
  - 그래서 실시간 연결(SSE)은 브라우저 `EventSource`(헤더를 못 붙인다)가 아니라 `fetch`로 스트림을 읽는다. invest 대시보드 스트림은 T-58a에서 바꿨다.
  - 이 배포 전에 열어 둔 옛 invest 화면 탭(`EventSource`에 쿼리 토큰을 쓰던 화면)은 실시간 갱신이 401로 멈춘다. 자료는 보통 요청(헤더 토큰)으로 계속 보이고, 새로 고침하면 새 화면이 된다.
  - 테스트: `JwtAuthorizationFilterTest`(쿼리 토큰만으로는 invest·yuunnmy·notify·plan·portfolio 어디도 401, 공개 경로는 사용자 헤더 없이 통과, 헤더가 있으면 헤더로 판단), `NotifyRouteTest`(게이트웨이를 띄워 경로 변형까지).
- 응답 시간 제한: `spring.cloud.gateway.httpclient.response-timeout`과 라우트별 `response-timeout` 메타데이터를 두지 않았다. 값이 없으면 Spring Cloud Gateway(2023.0.1)는 응답 시간 제한을 걸지 않아, 이벤트가 없는 조용한 연결도 게이트웨이가 끊지 않는다. `NotifyRouteConfigurationTest`가 이 값이 없는지 본다. 이 값을 전체에 넣으면 SSE가 그 시간마다 끊긴다. 넣어야 하면 notify 라우트는 메타데이터 `response-timeout: -1`로 뺀다.
- 응답 흘려 보내기: `text/event-stream` 응답은 게이트웨이가 모으지 않고 조각마다 바로 보낸다. `NotifyRouteTest`가 2초 간격의 이벤트 둘 중 첫 이벤트가 둘째를 보내기 전에 도착하는지 본다. notify 라우트에는 응답을 읽거나 바꾸는 필터(`ModifyResponseBody` 등)를 붙이지 않는다.
- 게이트웨이 밖은 확인하지 않았다. 운영 Traefik ingress(`k8s/10-ingress-prod.yaml`)에는 https 리다이렉트 미들웨어뿐이고 시간 제한이나 Buffering 미들웨어가 없다. Traefik 자체의 기본 시간 제한과 중간 프록시가 조용한 연결을 끊는지는 SSE를 배포할 때 운영에서 본다. 서버가 주기적으로 주석 줄(`: ping`)을 보내면 안전하다.
- 운영 값(T-57i): `NOTIFY_SERVICE_URL`은 `http://myworld-notify-service:8087`이고 ConfigMap `myworld-gateway-config`에서 읽는다(`k8s/03-gateway.yaml`). ConfigMap을 먼저 apply하고 gateway를 내보낸다. 키가 없으면 새 gateway 파드가 뜨지 못하고, 값이 비면 notify 라우트가 `localhost:8087`로 가서 500이다(다른 라우트는 영향이 없고 토큰 없는 요청은 그대로 401). notify 서비스 8087은 ClusterIP뿐이고 ingress에 없다. CORS 기본 Origin 목록에 `https://notify.zemnnni.com`이 있다. 운영에 올리는 순서와 확인은 [notify.md](notify.md) "운영 배포"에 있다.
- 조용한 SSE 연결이 운영 Traefik에서 끊기는지는 재지 않았다(Traefik에 시간 제한·Buffering 미들웨어가 없다. 로컬에서는 3초 간격 이벤트가 하나씩 흘러가는 것만 봤다). 실시간 연결을 운영에 내보낸 뒤 잰다.

## invest 주인 검사와 yuunnmy 허용 사용자 검사

둘 다 `JwtAuthorizationFilter`가 JWT 검증과 로그아웃 확인 뒤에 한다. 모양이 같다.

- 대상 경로: 디코드한 경로(`getURI().getPath()`)와 라우트 술어가 맞추는 경로(`;` 매개변수를 떼고 조각마다 디코드한 값) 중 하나라도 `/api/v1/invest`(또는 `/api/v1/yuunnmy`) 자신이거나 그 아래면 검사한다(fail-closed). `;x=1`, `%2F`, 퍼센트 인코딩된 글자, `//`, 끝 슬래시로 우회되지 않는다. 대소문자가 다른 경로(`/API/...`)는 라우트에 맞지 않아 서비스로 가지 않는다.
- 막을 때: invest는 403 `COMMON403`, yuunnmy는 서비스가 있는지도 드러나지 않게 404 `COMMON404` ProblemDetail이다(2026-12-19 주인 요청). 이것은 yuunnmy API 응답 기준이다. 공개 경로 `/yuunnmy/health`와 CORS Origin 목록의 `https://yuunnmy.zemnnni.com`은 그대로 있고, 라우트가 없는 경로의 404(Spring 기본 오류)와는 본문 모양이 다르다. 로그는 `[JwtAuthorizationFilter] ... 차단 userId={} path={}`(사용자 ID와 경로만 남긴다). 토큰이 없으면 둘 다 지금처럼 401이다. `sub`가 없는 토큰도 같은 코드(invest 403, yuunnmy 404)다.
- ADMIN 역할도 예외가 아니다. 공개 경로(`/<서비스>/health`, invest의 카카오 콜백)와 CORS preflight는 검사하지 않는다.
- 로컬 프로필(`application-local.yml`)은 e2e가 실행마다 새 사용자를 만들므로 두 검사를 모두 끈다. 켜서 확인하려면 아래 환경변수로 gateway를 띄운다.

| 환경변수 | 기본값(운영) | 로컬 프로필 | 뜻 |
|---|---|---|---|
| `INVEST_OWNER_CHECK_ENABLED` | `true` | `false` | invest 주인 검사 |
| `INVEST_OWNER_USER_ID` | 비어 있음(모두 403) | | invest 주인 한 명의 ULID |
| `YUUNNMY_SERVICE_URL` | `http://localhost:8086` | | yuunnmy 서비스 주소 |
| `YUUNNMY_ALLOWED_CHECK_ENABLED` | `true` (운영 ConfigMap도 `true`) | `false` | yuunnmy 허용 사용자 검사 |
| `YUUNNMY_ALLOWED_USER_IDS` | 비어 있음(모두 404, 시작할 때 경고 로그) | | 쉼표로 구분한 ULID 목록. 앞뒤 공백과 빈 칸은 버린다. yuunnmy 관리자 API를 쓰려면 주인 ID도 넣는다 |

- 시작할 때 검사가 꺼져 있거나 목록이 비면 경고 로그를 남기고, 켜져 있으면 허용 사용자 수만 남긴다(ID는 남기지 않는다).
- yuunnmy 접근은 사용 신청과 관리자 승인으로 정회원을 막는다(T-40j, [yuunnmy.md](yuunnmy.md) "사용 신청과 승인"). 운영은 그 앞에서 이 허용 검사도 켠다(`YUUNNMY_ALLOWED_CHECK_ENABLED=true`, `k8s/02-configmaps.yaml`, 2026-12-19부터). 목록 밖 사용자는 ADMIN이라도 404 `COMMON404`를 받아 서비스가 있는지도 드러나지 않는다. 토큰이 없으면 지금처럼 401이다. 사용 신청과 관리자 승인은 목록 안 사람의 정회원 관리로만 쓴다. 허용 목록 secret `YUUNNMY_ALLOWED_USER_IDS`에 쓸 계정의 user ID를 넣는다(주인 ID 포함, 값은 서버에만). secretKeyRef는 optional 그대로다. 기본값(`application.yml`의 `true`)도 그대로다.
- 배포 순서: 허용 목록 secret `myworld-yuunnmy-allowed-secret`에 값을 먼저 넣고, 그 뒤 ConfigMap `myworld-gateway-config`를 apply하고 gateway를 다시 띄운다. 검사가 켜진 채 secret이 비면 주인도 yuunnmy API에서 404로 막힌다. gateway는 시작할 때 목록을 읽으므로 secret을 바꾼 뒤에도 gateway를 다시 띄운다.
- 사진 업로드(요청 하나에 여러 장, 장당 20MB)는 게이트웨이가 본문을 모으지 않고 흘려 보낸다. yuunnmy 라우트에는 본문을 읽는 필터(`ModifyRequestBody`, `CacheRequestBody` 등)를 붙이지 않는다. `YuunnmyUploadStreamingTest`가 25MB 한 장과 20MB 세 장이 지나가는지 본다. 운영 Traefik ingress(`k8s/10-ingress-prod.yaml`)에는 본문 크기를 제한하는 미들웨어(Buffering)가 없어 따로 한도가 없다. 화면은 사진을 한 장씩(요청 하나에 20MB 이하) 올린다.

## Redis (`k8s/23-redis.yaml`)

auth와 gateway가 로그아웃 시각(`auth:logout:{userId}`, TTL은 토큰 최대 수명)을 두는 Redis다. 서비스 간 이벤트 스트림(`myworld:events:user-withdrawn`, `myworld:events:notification`)과 소비자 그룹도 같은 Redis에 있다.

- 운영은 AOF(`--appendonly yes`, `--appendfsync everysec`)와 PVC `myworld-redis-data`(`local-path`, 1Gi)를 쓴다. 파드가 새로 떠도 스트림, 소비자 그룹, 로그아웃 기록이 남는다. 노드가 갑자기 꺼지면 마지막 1초 안의 쓰기는 잃을 수 있다.
- 그래도 알림 스트림은 `MAXLEN ~ 10000`으로 잘린다. 받는 쪽이 10000건 넘게 밀리면 오래된 알림부터 사라진다. 재시작과는 상관없는 상한이다.
- `MAXLEN` 상한은 알림 스트림(`myworld:events:notification`)에만 있다. 탈퇴 스트림(`myworld:events:user-withdrawn`)에는 상한이 없다. 탈퇴 이벤트는 잘리면 안 되고, 받는 서비스가 지우지 않아 탈퇴 건수만큼 계속 남는다.
- AOF 파일에는 Redis에 쓴 값이 암호화 없이 노드 디스크에 남는다: 사용자 ID와 로그아웃 시각, 탈퇴 스트림의 `userId`, 알림 제목과 내용. 지운 메시지나 TTL이 지난 키도 AOF를 다시 쓸 때(파일이 커지면 Redis가 스스로 다시 쓴다)까지는 파일에 남는다. 보호 수준은 DB와 같다. 따로 암호화하지 않고 노드 접근 권한으로 지킨다. 그래서 알림에 넣어도 되는 내용을 계약([`../notification-events.md`](../notification-events.md) "넣어도 되는 내용")이 정한다.
- 영속 볼륨을 처음 적용할 때는 새 PVC가 비어 있어서 Redis가 한 번 비워진다(스트림, 소비자 그룹, 로그아웃 기록). 적용 직전에 스트림마다 `XINFO GROUPS <스트림>`으로 그룹의 `pending`과 `lag`이 0인지 본다. 적용 전 1시간 안에 로그아웃한 사용자의 옛 토큰은 만료(최대 1시간)까지 다시 통한다. 소비자 그룹은 받는 서비스가 `NOGROUP`을 보고 다시 만든다. 이것은 Go 쪽(go-common `withdrawal`, notify의 알림 소비자) 이야기다. Java `UserWithdrawalConsumer`(`myworld-common`)는 처음 한 번만 그룹을 만들고(`groupReady`) `NOGROUP`을 봐도 다시 만들지 않아, 서비스를 다시 띄워야 한다. 지금은 이 클래스를 쓰는 서비스가 없다.
- 되돌릴 때는 옛 매니페스트를 apply한다. Redis가 다시 한 번 비워지고, PVC와 그 안의 AOF는 남아서 새 매니페스트를 다시 apply하면 되돌리기 직전 상태에서 이어진다.

  ```bash
  git show 92fe79d2^:k8s/23-redis.yaml | ssh myworld-srv 'sudo k3s kubectl apply -f -'
  ```
- 볼륨이 ReadWriteOnce라 Deployment 전략은 `Recreate`다. 파드를 바꾸는 동안 수 초~수십 초 Redis가 없다.
- `local-path`의 회수 정책은 `Delete`다. PVC를 지우면 데이터도 사라진다. 매니페스트를 되돌릴 때도 PVC는 지우지 않는다. PVC는 서버 디스크에 있으므로 그 자체로 백업은 아니다.
- 메모리 한도는 192Mi다. `maxmemory`는 두지 않았고, 스트림 크기는 보내는 쪽의 `MAXLEN`이 막는다.
- 로컬 스택(`scripts/dev-stack.sh`)과 e2e의 Redis는 운영과 다르게 휘발성(`--appendonly no`, 볼륨 없음)이다. 재시작 뒤 스트림이 남는지는 로컬에서 확인할 수 없다.

## 이력

- 2026-12-23 T-58c: auth-ui가 로그인 뒤 주소에 access token을 붙이지 않는다. 소셜 로그인 확인·가입 요청에 `credentials: 'include'`를 넣어 refresh 쿠키가 저장된다. 서버와 gateway는 고치지 않았다.
- 2026-12-14 모바일 앱 `apps/myworld-auth-ui-mobile`은 PR #62로 지웠다. 나중에 다시 설계한다.
