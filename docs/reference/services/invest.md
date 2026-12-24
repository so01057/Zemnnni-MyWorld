# invest

어느 봇이든 invest를 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 서비스: `myworld-invest/` (Go, `go.work`에 포함, 마이그레이션은 `myworld-invest/migrations/`). 2026-12-15 10:48 KST부터 운영도 Go다(PR #51).
- 화면: `apps/myworld-invest-ui-web/`
  - 대시보드 실시간 스트림: `GET /api/v1/invest/dashboard/stream?interval=<초>`를 `EventSource`가 아니라 fetch로 읽는다(`src/dashboard/dashboardStream.js`, 줄 파서는 `src/dashboard/sseParser.js`). 토큰은 `Authorization` 헤더로만 보내고 주소에 싣지 않는다. 게이트웨이도 주소의 `?access_token=`을 받지 않아(T-58b), 쿼리 토큰만 붙인 요청은 401이다. 끊기면 1초에서 두 배씩, 최대 30초 간격으로 다시 붙고 그때의 최신 토큰을 쓴다(이벤트를 받으면 간격은 1초로 돌아간다). 401이면 공용 세션 갱신(`useAuthSession`의 `refresh`)을 한 번 거쳐 다시 붙고, 그래도 401이거나 다른 4xx(408·429 제외)면 멈춘다. 첫 데이터 전에 실패하면 REST(`GET /api/v1/invest/dashboard`)로 한 번 받아 본다. 서버가 보낸 `event:error`는 연결을 유지한 채 문구만 보인다. 토큰이 갱신돼도 붙어 있는 연결은 다시 열지 않는다.
  - 대시보드 오류 표시: 오류·실패 안내는 앰버(`--mw-color-warning`)와 ! 아이콘, `ALL_BROKERS_FAILED`는 실패 목록 상자 하나로 보인다.
  - 다크 테마의 상승·하락 색은 #ff6b6b / #58a6ff(작은 글자 AA). 라이트는 #D02B2B / #2463D1(흰·#f6f8fa·#eff2f5 위 4.5:1 이상).
  - LIVE 표시는 --color-live(라이트 #1a7f37, 다크 #2F9E44).
  - 주문 결과 오류는 앰버+!, 시장 배지는 라이트·다크 모두 4.5:1 이상.
- 테이블: `inv_`

## 지켜야 할 것

- 증권사 키·카카오 토큰은 `INVEST_ENCRYPTION_KEY`로 암호화해 저장한다. 키를 바꾸거나 암호화 방식을 바꾸는 변경은 기존 데이터 복호화를 깨므로 주인 확인을 받는다.
- DB가 필요한 테스트는 `internal/app/app_integration_test.go`에 있고 `verify:e2e`에서만 돈다(verifier 단계). 로직을 바꾸면 옆에 단위 테스트를 더한다.
- 증권사 호출 실패 로그는 kind/detail만 남긴다. `httpx.StatusError`를 `"err"`로 그대로 로그에 넣지 않는다(`Error()`가 응답 본문을 붙인다).
- 토스 호출 명세의 출처는 공개 문서다: https://developers.tossinvest.com/llms.txt 가 가리키는 `https://openapi.tossinvest.com/openapi-docs/overview.md`, `.../openapi-docs/latest/openapi.json`(기준), `.../openapi-docs/faq.md`. 키 없이 읽는다(자동 도구의 기본 User-Agent는 403이라 보통 브라우저 User-Agent를 줘서 받는다). 2026-12-25에 견준 결과 토큰 발급(`POST /oauth2/token`, `application/x-www-form-urlencoded`, 본문 `grant_type=client_credentials`·`client_id`·`client_secret`, Basic 헤더 아님)과 계좌(`GET /api/v1/accounts`)·보유종목(`GET /api/v1/holdings`)·주문내역(`GET /api/v1/orders?status=CLOSED&from&to&limit`, limit 최대 100) 요청은 명세와 같다. 보유종목·주문내역은 `X-Tossinvest-Account`(계좌의 `accountSeq`, 정수)가 필수다. 저장된 계좌번호가 있으면 그 값을 그대로 이 헤더에 싣으므로, 토스 키의 계좌번호 칸에는 `accountSeq`를 넣거나 비워 둔다(비우면 첫 계좌를 찾아 쓴다).
- 증권사 호출(`broker.callMap`)은 모두 `User-Agent: myworld-invest/1.0`(`httpx.UserAgent`)과 `Accept: application/json`을 싣는다. 브라우저인 척하는 값은 쓰지 않는다.
- 증권사 실패 로그 읽는 법: `[TossInvestClient] 증권사 호출 실패`(KIS·키움도 같음) 줄에 `step`·`kind`·`detail`이 있고, 증권사가 4xx·5xx를 줬으면 `status`(HTTP 상태), `contentType`(응답 종류), `bodyLen`(본문 바이트 수), `code`가 더 붙는다. 실패 응답 본문은 64KB(`httpx.FailBodyMax`)까지만 읽으므로 `bodyLen`은 65536을 넘지 않고, 그보다 긴 JSON은 잘려서 `non-json`이 된다. `contentType`은 파라미터를 뗀 `type/subtype` 꼴(소문자, 64자까지)일 때만 남고 헤더가 없거나 그 꼴이 아니면 `other`다. `code`는 본문 JSON의 `error`(글자열이거나 그 안의 `code`)·`code`·`errorCode`·`error_code`·`msg_cd` 중 처음 나오는 오류 코드 꼴 값이고, 본문이 JSON 객체가 아니면 `non-json`, 그런 값이 없으면 `none`이다. 오류 코드 꼴은 영문·숫자·`_`·`-`만으로 된 40자 이하이고 영문자가 하나 이상 있는 값이다. 숫자뿐인 값과 40자를 넘는 값은 `none`이고(자르지 않는다), 32자 이상이면 토큰이나 키일 수 있으므로 낱말 꼴(`_`나 `-`가 있고, 대소문자가 섞이지 않고, 16진수 글자만은 아님)일 때만 남긴다. 본문 원문·메시지 글·키·토큰·계좌번호는 남기지 않는다. 토스 값 뜻(공식 overview의 에러 표):
  - 토큰 발급 401 `invalid_client`: 앱 키나 시크릿이 틀렸거나 클라이언트가 꺼져 있다. 허용 IP와는 무관하다.
  - 토큰 발급 403 `access_denied`: 호출한 공인 IP가 그 키의 허용 IP 목록에 없다(토스증권 WTS 설정 > Open API > 허용 IP 관리).
  - 토큰 발급 400 `invalid_request`: 값이 아니라 요청 모양이 틀렸다(파라미터 빠짐 등).
  - 403 `edge-blocked`: 토스 앞단이 요청 모양을 막았다(키 자리에 다른 글자열이 들어갔는지 본다). 403인데 `non-json`이면 토스 API가 아니라 그 앞의 방화벽이 답한 것이다.
  - 그 밖의 호출 403 `ip-not-allowed`(허용 IP)·`forbidden`(권한), 401 `invalid-token`·`expired-token`·`token-revoked`(토큰. 한 번 재발급해 다시 부른다).
- 토스 토큰 발급이 AUTH로 거절되면 같은 앱 키·시크릿으로는 60초 동안 토스를 다시 부르지 않고 같은 실패를 돌려준다(`[TossInvestClient] 토큰 발급 거절, 같은 키로는 잠시 다시 시도하지 않음` 줄이 한 번 찍힌다). 대시보드가 5초마다 불러도 `[TossInvestClient]` 실패 줄은 분당 한 줄이다. 시크릿을 고쳐 다시 등록하면 바로 새로 시도하고, 토스 쪽에서 허용 IP만 고쳤으면 길게는 60초 뒤에 풀린다. 5xx·연결 실패는 멈추지 않는다.
- 거절된 키는 같은 앱 키·시크릿으로 다시 등록해도 최대 60초 뒤에 다시 확인된다(등록을 되풀이해 멈춤을 건너뛰지 못하게 멈춤 기록은 지우지 않는다).
- 대시보드 쪽 실패 줄도 되풀이하지 않는다. `[DashboardService] 데이터 수집 실패`는 같은 계좌(`keyId`)·같은 `kind`(증권사 실패의 AUTH·ACCOUNT·UNAVAILABLE·RESPONSE, 그 밖의 오류는 OTHER)로 60초에 한 줄, `[DashboardController] SSE 모든 계좌 실패`는 같은 사용자로 60초에 한 줄만 남는다. 그 사이에 찍지 않은 건수는 다음 줄의 `repeated`에 실린다(0이면 칸이 없다). `kind`가 바뀌거나 한 번 성공했다가 다시 실패하면 60초를 기다리지 않고 바로 남긴다. 화면으로 가는 응답(`failedBrokers`, SSE `event:error`)은 줄이지 않고 매번 그대로 나간다. 이 기억은 프로세스 안에만 있어 다시 뜨면 처음부터 센다.
- HTTP 403으로 거절된 인증 실패의 화면 문구는 "증권사가 요청을 거절했습니다. 키 상태와 허용 IP를 확인해 주세요."이고, 401 등 나머지 인증 실패는 "증권사 인증에 실패했습니다. 등록한 증권사 키(앱 키·시크릿)를 확인해 주세요."다(`broker.UserMessage`).
- KIS는 만료·무효 토큰을 HTTP 200 `rt_cd=1`뿐 아니라 HTTP 5xx + `msg_cd` `EGW00123`/`EGW00121`로도 준다. 둘 다 토큰 거부(AUTH)로 보고 한 번 재발급한다(1분 재발급 간격은 그대로).
- 증권사 토큰 캐시는 등록한 키 한 벌(앱키+시크릿)마다 따로 둔다(`internal/broker/values.go`의 `tokenCache`, 토스·KIS·키움 공통). 캐시 키는 `sha256(appKey + NUL + appSecret)`이고 앱키·시크릿·토큰 원문을 캐시 키나 로그에 넣지 않는다. 키의 앱키·시크릿을 고치거나 키를 지우면 그 한 벌의 토큰을 버린다. 앱키나 사용자로 묶는 캐시·맵을 새로 만들 때도 같은 규칙을 쓴다.

## 운영 사실

- 운영 `INVEST_ENCRYPTION_KEY`는 2026-12-08에 새로 만들었다. 그 전에 저장된 증권사 키 2건과 카카오 토큰 1건은 복호화되지 않는다(대시보드 500, 로그 `[crypto] 복호화 실패`).
- 2026-12-15 주인 결정: 옛 키는 없다. 주인이 나중에 증권사 키와 카카오 연결을 다시 등록한다. 지금은 고치지 않는다.
- 2026-12-25 운영에서 토스 토큰 발급이 HTTP 403으로 거절됐다(T-71). 키 저장·복호화는 정상이었고, 5초마다 다시 불러 실패 줄이 77줄 넘게 쌓였다. ops가 지어낸 키로 서버와 PC에서 User-Agent 셋(curl, Go 기본, 브라우저 꼴)으로 불러 보니 여섯 번 모두 401 JSON이었으므로 User-Agent나 방화벽이 아니라 주인 키의 허용 IP·키 상태 쪽이다. T-73이 실패 줄에 `code`를 더했으니 배포 뒤 그 값으로 까닭을 가린다(`access_denied`면 허용 IP).
- 되돌리기: Java 이미지 태그 `java-20261215`, DB 덤프 `~/myworld/backup/invest-db-20261215-before-go.dump`. 결과 문서는 deploy-plan-blog 워크스페이스의 `deploy-invest-go-result.md`.
