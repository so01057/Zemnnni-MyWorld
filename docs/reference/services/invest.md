# invest

어느 봇이든 invest를 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 서비스: `myworld-invest/` (Go, `go.work`에 포함, 마이그레이션은 `myworld-invest/migrations/`). 2026-12-15 10:48 KST부터 운영도 Go다(PR #51).
- 화면: `apps/myworld-invest-ui-web/`
  - 대시보드 실시간 스트림: `GET /api/v1/invest/dashboard/stream?interval=<초>`를 `EventSource`가 아니라 fetch로 읽는다(`src/dashboard/dashboardStream.js`, 줄 파서는 `src/dashboard/sseParser.js`). 토큰은 `Authorization` 헤더로만 보내고 주소에 싣지 않는다. 게이트웨이도 주소의 `?access_token=`을 받지 않아(T-58b), 쿼리 토큰만 붙인 요청은 401이다. 끊기면 1초에서 두 배씩, 최대 30초 간격으로 다시 붙고 그때의 최신 토큰을 쓴다. 간격은 연결이 10초(`STABLE_CONNECTION_MS`) 넘게 이어졌고 이벤트도 받았을 때만 1초로 돌아간다. 하나 주고 바로 닫는 서버에는 1·2·4…30초로 늘어나고, 수명이 다 돼 닫힌 긴 연결은 1초 뒤에 붙는다. 붙는 요청이 응답 머리를 30초(`CONNECT_TIMEOUT_MS`) 안에 받지 못하면 끊고 실패로 센다. 머리를 받은 뒤에는 아래의 무응답 제한만 본다. 401이면 공용 세션 갱신(`useAuthSession`의 `refresh`)을 한 번 거쳐 다시 붙고, 그래도 401이거나 다른 4xx(408·429 제외)면 멈춘다. 첫 데이터 전에 실패하면 REST(`GET /api/v1/invest/dashboard`)로 한 번 받아 본다. 서버가 보낸 `event:error`는 연결을 유지한 채 문구만 보인다. 토큰이 갱신돼도 붙어 있는 연결은 다시 열지 않는다. 머리말의 연결 표시는 연결됨(LIVE)·값이 늦음·재연결 중·끊김 넷이고 `src/dashboard/streamStatus.js`의 `nextStreamStatus` 한 곳에서만 바뀐다. 더 붙지 않게 되는 모든 길(갱신 뒤에도 401, 403 같은 4xx, 화면이 끊음, 로그아웃)에서 끊김이 된다. 끊김이면 본문 맨 위에 안내 한 줄과 `다시 연결`(누를 곳 44px)이 나오고, 누르면 스트림을 새로 열고 포커스를 본문(`main`)으로 옮긴다. 머리말의 표시는 폭 640px 이하에서 숨지만 이 안내 줄은 모든 폭에서 보인다. 연결은 살아 있는데 `event:dashboard`를 `interval`의 3배(최소 60초, `streamLateAfterMs`) 동안 받지 못하면 연결은 두고 LIVE 대신 "값이 늦어지고 있어요"를 보이고, 받으면 되돌린다. 두 시장이 모두 닫혀 있으면(마지막 응답의 `marketState`) 서버가 회차를 60초 넘게 늦추므로(`closedEvery`) 그 주기의 3배로 센다. 시세(`event:quote`)가 없는 것은 늦은 것이 아니다. 폭 640px 이하에서는 다시 붙는 동안이 5초 넘게 이어질 때와 값이 늦을 때 화면 아래에 한 줄이 뜬다(`PhoneStreamNotice`. 떠 있는 줄이라 본문이 밀리지 않는다). 화면 읽기 프로그램에는 늘 있는 숨은 `role="status"` 칸의 글만 바꿔 알린다(`nextStreamAnnouncement`: 끊김, 다시 연결하는 중, 다시 연결됨, 값이 늦어짐, 값을 다시 받음. 상태가 바뀔 때만, 처음 붙을 때는 알리지 않음). 재연결 횟수 제한은 없다. 서버가 내려가 있는 동안 간격은 1·2·4·8·16초를 거쳐 30초(`RECONNECT_MAX_MS`)에서 멈추고, 그 뒤로는 30초마다 다시 붙으며 표시는 재연결 중이다. 서버는 `interval`마다 이벤트를 하나, 그 사이에도 15초마다 주석 줄을 보낸다(아래 "스트림과 연결의 정리"). 주석 줄도 바이트로 세므로, 열린 연결에 `interval`의 3배(최소 30초, 5초 주기면 30초·300초 주기면 15분) 동안 바이트가 하나도 안 오면 화면이 끊고 같은 길로 다시 붙는다. 5초마다 살피며, 살핌이 10초 넘게 늦었으면(숨은 탭의 타이머 지연, 잠든 기기) 끊지 않고 그때부터 다시 잰다. 끝나지 않은 이벤트가 파서에 1MiB(UTF-16 글자 수 1,048,576, `SSE_MAX_PENDING_CHARS`) 넘게 쌓이면 버리고 `console.warn`을 한 번(내용 없이) 남긴 뒤 끊고 다시 붙는다.
  - 대시보드 오류 표시: 오류·실패 안내는 앰버(`--mw-color-warning`)와 ! 아이콘, `ALL_BROKERS_FAILED`는 실패 목록 상자 하나로 보인다.
  - 다크 테마의 상승·하락 색은 #ff6b6b / #58a6ff(작은 글자 AA). 라이트는 #D02B2B / #2463D1(흰·#f6f8fa·#eff2f5 위 4.5:1 이상).
  - LIVE 표시는 --color-live(라이트 #1a7f37, 다크 #2F9E44).
  - 시장 배지는 라이트·다크 모두 4.5:1 이상.
  - 화면 파일: `App.jsx`가 대시보드와 헤더를 그리고, 키 관리 창은 `src/keys/`, 직접 입력 창은 `src/holdings/`, 대시보드 표시 판정과 배지·안내 줄은 `src/dashboard/`, 가이드 단계는 `src/tour/tourSteps.js`에 있다. 판정(입력 검사, 무엇을 보일지)은 `*.js` 순수 함수로 두고 옆에 `*.test.js`(node:test)를 둔다. `App.jsx`에 더 쌓지 않는다.
  - 두 창은 ui-common `Dialog`(포커스 가둠, Escape, 연 자리로 포커스 복귀)를 쓴다. 누를 곳은 44px 이상이고(`src/dialogs.css`의 `.dlg-btn`·`.dlg-input`), 칸 아래 오류는 `Field`가 `aria-describedby`·`aria-invalid`로 칸에 잇는다.
- 테이블: `inv_`

## 지켜야 할 것

- 로그 규칙(모든 로그, DEBUG·오류 줄 포함): 로그만 보고 누가 무슨 종목을 보거나 가졌는지 알 수 없어야 한다. 종목 코드와 이름, 계좌 별명(계좌 묶음·알림 설정처럼 사용자가 지은 이름 모두), 계좌 번호, 메일 주소, 금액, 수량은 적지 않는다. 대신 건수, 나라(KR·US), 소스(`toss`·`naver`·`yahoo`), 오류 종류와 HTTP 상태, 걸린 시간, 키 줄의 내부 번호를 적는다. 오류 값은 `"err"`로 그대로 넣지 않고 `logsafe.Error(err)`로 넣는다(주소, 응답 본문, DB가 거절한 값, 메일 서버가 되풀이한 주소가 글에 섞인다). 남는 값은 `http-<상태>`(증권사 실패 포함), 상태가 없는 증권사 실패의 `broker-<kind>`, `db-<SQLSTATE>`, `smtp-<코드>`, `decrypt`(저장한 값이 복호화되지 않음), `no-rows`, `db-closed`, `canceled`, `dns`, `tls`, `timeout`, `eof`(응답이 중간에 끊김), `connect`, 그 밖은 오류 타입이다. 사용자가 보낸 글은 정해진 값으로 줄여 적는다(`logsafe.Country`, 모르는 값은 `other`). 예상 못 한 오류는 `httpx.Reply`가 주소 대신 라우트 꼴(`/stocks/{stockCode}/chart`)로 적는다. 종목 마스터 동기화처럼 사용자와 상관없는 공개 목록 작업은 코드를 적어도 된다. `TestIntegrationLogsNameNoStockOrAccount`가 지켜보므로, 새 흐름을 더하면 거기에도 더한다.
- 증권사 키·카카오 토큰은 `INVEST_ENCRYPTION_KEY`로 암호화해 저장한다. 키를 바꾸거나 암호화 방식을 바꾸는 변경은 기존 데이터 복호화를 깨므로 주인 확인을 받는다.
- DB가 필요한 테스트는 `internal/app/app_integration_test.go`에 있고 `verify:e2e`에서만 돈다(verifier 단계). 로직을 바꾸면 옆에 단위 테스트를 더한다.
- 증권사 호출 실패 로그는 kind/detail만 남긴다. `httpx.StatusError`를 `"err"`로 그대로 로그에 넣지 않는다(`Error()`가 응답 본문을 붙인다).
- 토스 호출 명세의 출처는 공개 문서다: https://developers.tossinvest.com/llms.txt 가 가리키는 `https://openapi.tossinvest.com/openapi-docs/overview.md`, `.../openapi-docs/latest/openapi.json`(기준), `.../openapi-docs/faq.md`. 키 없이 읽는다(자동 도구의 기본 User-Agent는 403이라 보통 브라우저 User-Agent를 줘서 받는다). 2026-12-25에 견준 결과 토큰 발급(`POST /oauth2/token`, `application/x-www-form-urlencoded`, 본문 `grant_type=client_credentials`·`client_id`·`client_secret`, Basic 헤더 아님)과 계좌(`GET /api/v1/accounts`)·보유종목(`GET /api/v1/holdings`)요청은 명세와 같다. 거래내역은 `GET /api/v1/transactions`로 읽는다(T-76a, 아래 "거래내역". 그 전에는 주문내역 `GET /api/v1/orders?status=CLOSED`였다). 보유종목·거래내역은 `X-Tossinvest-Account`(계좌의 `accountSeq`, 정수)가 필수다. 이 값은 저장된 계좌 칸을 그대로 싣지 않고 계좌 목록에서 고른다(아래 "토스증권 기반"의 계좌 고르기).
- `[StockDetailService] Naver API 호출 실패` 줄은 `source`(`naver`)·`kind`(`http-<상태>`·`timeout`·`connect`·`canceled`·`response`)와, 상태 코드가 있으면 `status`만 남긴다. Naver가 보낸 오류 본문은 남기지 않는다. 같은 `kind`는 60초에 한 줄이고, 그 사이에 찍지 않은 건수는 다음 줄의 `repeated`에 실린다(대시보드 실패 줄과 같은 규칙).
- 카카오 연결(`internal/notification/kakao.go`)의 로그는 값을 적지 않는다. 콜백의 `state`는 있음·없음과 길이만(`statePresent`, `stateLen`), 앱 키·시크릿·redirect URI는 설정됐는지만(`clientIdSet`, `secretSet`, `redirectUriSet`) 남긴다. 카카오가 2xx 아닌 답을 주면 로그의 `error`에는 `http-<상태>`, 오류 문구에는 `HTTP <상태>`만 남기고 본문은 남기지 않는다(본문이 보낸 값을 되풀이할 수 있다). 토큰 교환·발송·토큰 갱신·unlink 줄이 모두 같다.
- 증권사 호출(`broker.callMap`)은 모두 `User-Agent: myworld-invest/1.0`(`httpx.UserAgent`)과 `Accept: application/json`을 싣는다. 브라우저인 척하는 값은 쓰지 않는다.
- 증권사 호출(토스의 토큰 발급과 REST)은 증권사 전용 클라이언트(`httpx.Broker`, `httpx.BrokerCall`)로 나가고 리다이렉트를 따라가지 않는다. 3xx 응답은 다른 2xx 아닌 응답처럼 실패다(`kind=RESPONSE`, `detail="HTTP 302"` 꼴). 키 없이 시세를 받는 곳(네이버·야후·KIND·나스닥)과 카카오 호출은 `httpx.Outbound`를 그대로 쓰고 동작도 그대로다.
- 증권사 실패 로그 읽는 법: `[TossInvestClient] 증권사 호출 실패` 줄에 `step`·`kind`·`detail`이 있고, 증권사가 4xx·5xx를 줬으면 `status`(HTTP 상태), `contentType`(응답 종류), `bodyLen`(본문 바이트 수), `code`가 더 붙는다. 실패 응답 본문은 64KB(`httpx.FailBodyMax`)까지만 읽으므로 `bodyLen`은 65536을 넘지 않고, 그보다 긴 JSON은 잘려서 `non-json`이 된다. `contentType`은 파라미터를 뗀 `type/subtype` 꼴(소문자, 64자까지)일 때만 남고 헤더가 없거나 그 꼴이 아니면 `other`다. `code`는 본문 JSON의 `error`(글자열이거나 그 안의 `code`)·`code`·`errorCode`·`error_code`·`msg_cd` 중 처음 나오는 오류 코드 꼴 값이고, 본문이 JSON 객체가 아니면 `non-json`, 그런 값이 없으면 `none`이다. 오류 코드 꼴은 영문·숫자·`_`·`-`만으로 된 40자 이하이고 영문자가 하나 이상 있는 값이다. 숫자뿐인 값과 40자를 넘는 값은 `none`이고(자르지 않는다), 32자 이상이면 토큰이나 키일 수 있으므로 낱말 꼴(`_`나 `-`가 있고, 대소문자가 섞이지 않고, 16진수 글자만은 아님)일 때만 남긴다. 본문 원문·메시지 글·키·토큰·계좌번호는 남기지 않는다. 토스 값 뜻(공식 overview의 에러 표):
  - 토큰 발급 401 `invalid_client`: 앱 키나 시크릿이 틀렸거나 클라이언트가 꺼져 있다. 허용 IP와는 무관하다.
  - 토큰 발급 403 `access_denied`: 호출한 공인 IP가 그 키의 허용 IP 목록에 없다(토스증권 WTS 설정 > Open API > 허용 IP 관리).
  - 토큰 발급 400 `invalid_request`: 값이 아니라 요청 모양이 틀렸다(파라미터 빠짐 등).
  - 403 `edge-blocked`: 토스 앞단이 요청 모양을 막았다(키 자리에 다른 글자열이 들어갔는지 본다). 403인데 `non-json`이면 토스 API가 아니라 그 앞의 방화벽이 답한 것이다.
  - 그 밖의 호출 403 `ip-not-allowed`(허용 IP)·`forbidden`(권한), 401 `invalid-token`·`expired-token`·`token-revoked`(토큰. 한 번 재발급해 다시 부른다).
- 증권사 실패의 `kind`는 여섯 가지다(`internal/broker/errors.go`): `AUTH`(키·권한), `ACCOUNT`(계좌), `UNAVAILABLE`(5xx·연결 실패·시간 넘김·답 없이 끊긴 연결), `RESPONSE`(읽지 못한 응답), `RATE_LIMITED`(HTTP 429이거나 호출 차례가 너무 멀어 보내지 않음. 어느 증권사·어느 단계든), `CONFIG`(경로 표에 그 API가 없거나, 토큰 발급 경로가 404). 화면 문구는 `RATE_LIMITED`가 "증권사 호출 한도를 넘었습니다. 잠시 후 다시 시도됩니다.", `CONFIG`가 "증권사 연결 설정에 문제가 있습니다. 계속되면 관리자에게 알려 주세요."다. 둘 다 키를 확인하라는 말은 하지 않는다.
- 토스 토큰 발급이 AUTH로 거절되면 같은 앱 키·시크릿으로는 60초 동안 토스를 다시 부르지 않고 같은 실패를 돌려준다(`[TossInvestClient] 토큰 발급 거절, 같은 키로는 잠시 다시 시도하지 않음` 줄이 한 번 찍힌다). 대시보드가 5초마다 불러도 `[TossInvestClient]` 실패 줄은 분당 한 줄이다. 시크릿을 고쳐 다시 등록하면 바로 새로 시도하고, 토스 쪽에서 허용 IP만 고쳤으면 길게는 60초 뒤에 풀린다. 5xx·연결 실패는 멈추지 않는다.
- 토큰 발급 404(`CONFIG`)도 같은 60초 멈춤에 들어간다(경로가 틀렸으면 다시 불러도 같다). 토큰 발급 429는 멈춤이 아니라 `AUTH` 묶음의 쉼이다: `Retry-After`가 있으면 그만큼(60초까지), 없으면 60초 쉰다(아래 "토스 호출 한도").
- 토큰은 받았는데 데이터 호출(보유종목·거래내역·캔들 등)이 거절되면 그 키 한 벌의 그 종류 호출(잔고, 거래내역, 캔들, 계좌 목록 API 각각)도 60초 멈춘다(`TossClient.denied`, `[TossInvestClient] 데이터 호출 거절, 같은 키로는 잠시 다시 시도하지 않음` 한 줄에 `step`과 `status`). 멈춘 동안에는 그 종류의 호출과 그것을 위한 토큰 발급이 나가지 않고 같은 실패가 돌아온다. 종류별로 나눈 까닭은 403이 한 API의 권한만 없는 경우일 수 있어서다(거래내역 권한이 없다고 잔고까지 막지 않는다). 허용 IP처럼 전부 거절되는 경우에는 종류마다 한 번씩 부딪혀 각자 멈춘다. 계좌 목록 API(`GET /broker-keys/{id}/accounts`, `TossClient.Accounts`)도 따로 멈추는 종류라, 그것이 멈춰도 대시보드와 거래내역은 그대로 돌고 반대도 같다. 잔고·거래내역 호출 안에서 읽는 계좌 목록이 거절되면 멈추는 것은 그 잔고·거래내역 종류다. 401이면 토큰이 무효가 된 것이라 한 번 재발급해 다시 불러 보고 그래도 401일 때 멈춘다. 403(허용 IP·권한)은 토큰과 무관하므로 재발급하지 않고 바로 멈춘다(토스는 키마다 토큰이 하나라, 재발급하면 시세 연결이 쓰던 토큰이 무효가 된다). 시세 연결의 토큰(`Token`)은 이 멈춤과 무관하다.
- 거절된 키는 같은 앱 키·시크릿으로 다시 등록해도 최대 60초 뒤에 다시 확인된다(등록을 되풀이해 멈춤을 건너뛰지 못하게 멈춤 기록은 지우지 않는다).
- 대시보드 쪽 실패 줄도 되풀이하지 않는다. `[DashboardService] 데이터 수집 실패`는 같은 계좌(`keyId`)·같은 `kind`(증권사 실패의 AUTH·ACCOUNT·UNAVAILABLE·RESPONSE·RATE_LIMITED·CONFIG, 그 밖의 오류는 OTHER)로 60초에 한 줄, `[DashboardController] SSE 모든 계좌 실패`는 같은 사용자로 60초에 한 줄만 남는다. 그 사이에 찍지 않은 건수는 다음 줄의 `repeated`에 실린다(0이면 칸이 없다). `kind`가 바뀌거나 한 번 성공했다가 다시 실패하면 60초를 기다리지 않고 바로 남긴다. 화면으로 가는 응답(`failedBrokers`, SSE `event:error`)은 줄이지 않고 매번 그대로 나간다. 이 기억은 프로세스 안에만 있어 다시 뜨면 처음부터 센다.
- HTTP 403으로 거절된 인증 실패의 화면 문구는 "증권사가 요청을 거절했습니다. 키 상태와 허용 IP를 확인해 주세요."이고, 401 등 나머지 인증 실패는 "증권사 인증에 실패했습니다. 등록한 증권사 키(앱 키·시크릿)를 확인해 주세요."다(`broker.UserMessage`).
- 증권사 토큰 캐시는 등록한 키 한 벌(앱키+시크릿)마다 따로 둔다(`internal/broker/values.go`의 `tokenCache`). 캐시 키는 `sha256(appKey + NUL + appSecret)`이고 앱키·시크릿·토큰 원문을 캐시 키나 로그에 넣지 않는다. 키의 앱키·시크릿을 고치거나 키를 지우면 그 한 벌의 토큰을 버린다. 새 토큰을 담을 때마다 만료된 토큰을 모두 버리므로 쓰지 않게 된 키의 토큰이 쌓이지 않는다. 앱키나 사용자로 묶는 캐시·맵을 새로 만들 때도 같은 규칙을 쓴다.
- 회차 사이에 남겨 두는 것에는 앱키·시크릿 평문을 넣지 않는다. 스트림이 같이 쓰는 마지막 수집 결과(`dashboard.sharedRound`)는 키를 id와 증권사 코드로만 적고(`keyRef`), 시세 연결에 줄 키는 id(`feedKey`)만 남긴 뒤 회차를 내보낼 때마다 그 키 하나를 DB에서 다시 읽어 복호화한다(`KeyService.DecryptedKey`, 자기 것이고 쓰는 중인 키만). 키가 지워졌으면 빈 값이 나가 시세 연결이 끝난다. 더 불러오기 cursor에도 키 id와 토스 cursor만 들어간다.
- 키가 지워지는 길은 셋이고 모두 그 키 한 벌의 토큰·계좌 목록·마지막 잔고·거래내역 캐시(`Clients.Forget`)와 그 사용자의 수집 결과(`Service.KeysChanged`)를 버린다: 키 삭제, 앱키·시크릿 고치기(`afterWrite`), 탈퇴(`app.Leave`: 줄을 지우기 전에 쓰는 중인 키를 읽어 두었다가 지운 뒤 버린다. 줄이 없어지면 어느 한 벌을 버릴지 알 수 없다). 키가 바뀌는 순간 돌고 있던 수집은 기다리던 스트림에 한 번 나간 뒤 남기지 않는다(`rounds.settle`).

## 토스증권 기반 (2026-12-25 주인 결정)

증권사 키는 토스증권 것만 받는다. 다른 증권사 종목은 "직접 입력한 보유 종목"으로 적는다. KIS·키움 클라이언트와 모의 주문 API는 없다. 주문 API가 쓰던 오류 번호 `INV002`·`INV004`·`INV005`는 다시 쓰지 않는다. 경로 표(`inv_broker_api_config`)의 KIS·키움 줄은 마이그레이션 `00011`이 지운다. 이미 저장된 옛 키 줄은 남아 있고 "지원하지 않음"으로만 보인다. 어느 증권사를 받는지는 `broker.Registrable` 한 곳이 정한다.

- 등록(`POST /api/v1/invest/broker-keys`): `brokerCode`가 `TOSS`(대소문자 무관)가 아니면, 빠진 경우까지 400 `INV015` "지금은 토스증권 키만 등록할 수 있습니다. 다른 증권사 종목은 직접 입력해 주세요."
- 고치기(`PUT /{id}`): 토스가 아닌 키 줄이거나 본문의 `brokerCode`가 토스가 아니면 같은 400 `INV015`. 닉네임만 고치기(`PATCH /{id}/nickname`)와 지우기(`DELETE /{id}`)는 모든 줄에 된다. 지운 키(`use_yn = 'N'`)를 고치거나 닉네임을 바꾸는 요청은 없는 키와 같은 404 `INV001`이고 줄은 그대로다(남의 키는 지웠든 아니든 403).
- 키 목록(`GET /broker-keys`)의 줄마다 `supported`가 붙고, 토스가 아닌 줄은 `false`다.
- 옛 키(토스가 아닌 증권사의 쓰는 줄): 대시보드·스트림·차트·아침 브리핑 어디서도 그 증권사를 부르지 않고, 복호화도 하지 않는다(복호화 실패 로그가 쌓이지 않는다). 대시보드의 `failedBrokers`에 사유 `UNSUPPORTED_BROKER`, 문구 "이 증권사는 더 지원하지 않습니다. 키를 지우고 종목을 직접 입력해 주세요."로 들어간다. 로그는 남기지 않는다.
  - 이 사유는 `ALL_BROKERS_FAILED` 판정에 세지 않는다. 옛 키만 있는 사용자는 합계 0인 대시보드와 `failedBrokers`만 받고 `event:error`는 받지 않는다. 토스 키가 모두 실패했으면 옛 키가 있어도 `ALL_BROKERS_FAILED`가 나간다.
  - `hasKeys`는 옛 키만 있어도 true다(키 줄이 있다는 뜻이고, 화면이 `failedBrokers`의 안내를 보이게 하려는 것).
- 계좌 고르기: 토스 키의 계좌는 저장된 계좌 칸(`accountNo`)을 그대로 쓰지 않고 `GET /api/v1/accounts`가 준 목록에서 고른다. 저장된 값이 어느 계좌의 `accountSeq`(정수)와 같으면 그 계좌, 비었거나 맞는 것이 없으면(옛 키에 계좌번호가 들어 있는 경우 등) 첫 계좌를 쓴다. 저장된 값이 있는데 목록에 없어 첫 계좌로 대신한 키는 대시보드 응답의 `brokerAssets`에서 그 키 줄(`keyId`)에 `accountFallback: true`가 실린다(`broker.Balance.AccountFallback`). 계좌 칸이 빈 키와 직접 입력 묶음은 `false`다. 화면은 이 값으로 계좌를 다시 고르라고 알린다. 잔고를 받지 못한 키는 `brokerAssets`에 줄이 없으므로 이 값도 없다. 키 목록(`GET /broker-keys`)에는 싣지 않는다(토스를 부르지 않는 응답이다). 첫 계좌로 돌아간 것은 목록을 새로 받은 때에만 `[TossInvestClient] 저장된 계좌 값으로 고르지 못해 첫 계좌 사용` 줄에 `kind`(`blank`·`no-match`)와 계좌 수만 남긴다. 계좌 목록은 키 한 벌(앱키+시크릿)마다 10분 동안 다시 쓰고, 앱키·시크릿을 고치거나 키를 지우면 버린다. 계좌가 없으면 캐시하지 않고 ACCOUNT 실패다. 계좌번호 원문은 끝 네 자리만 들고 있는다.
- `GET /api/v1/invest/broker-keys/{id}/accounts`: 자기 토스 키의 계좌 목록을 준다. 한 줄은 `accountSeq`(계좌 칸에 넣을 값), `name`(계좌 종류 이름: 종합매매·해외파생·연금저축·RIA, 모르는 종류는 "계좌"), `tail`(계좌번호 끝 네 자리)뿐이다. 없는 키·지운 키 404 `INV001`, 남의 키 403, 토스가 아닌 키 400 `INV015`, 복호화되지 않는 키 400 `INV016`, 토스가 키 자체를 거절하면 422 `INV025`, 그 밖에 토스가 계좌를 주지 못하면 502 `INV017`에 대시보드와 같은 문구(`broker.UserMessage`). 게이트웨이는 고치지 않았다(`/api/v1/invest/**`).
  - `INV025` "토스증권이 이 키를 받아들이지 않았습니다. App Key와 App Secret을 확인해 주세요."는 토큰 발급이 401 `invalid_client`일 때뿐이다(명세가 "client_id 또는 client_secret이 틀렸거나 꺼진 클라이언트"로 정한 하나뿐인 답). 401·403으로 주지 않는 것은 화면이 그 둘을 MyWorld 로그인 만료로 다루기 때문이다. 까닭이 없는 401, 400(요청 꼴), 403(허용 IP), 429, 5xx, 끊김은 키 탓인지 알 수 없어 `INV017`이다. 담아 둔 토큰이 만료돼 거절된 것은 키 거절이 아니다: 새 토큰으로 한 번 다시 부르고 그 결과로 답한다.
  - 한 번의 요청은 토큰 발급, 호출 차례, 계좌 목록을 모두 합쳐 10초(`accountsMax`)까지다. 넘으면 `INV017`이고, 토스로 나간 요청도 끊는다. 브라우저가 먼저 끊어도 같다. 같은 키의 토큰 발급을 여러 요청이 나눠 기다릴 때는 한 요청의 기한이나 끊김이 발급을 끊지 않는다. 기다리는 요청이 하나도 없을 때만 끊는다(`tokenCache.obtain`).
  - 대시보드와 브리핑의 제한은 아래 "증권사가 늦을 때"에 있다. 거래내역(`GET /transactions`)과 받은 배당 모으기에는 이런 제한이 없고, 호출 하나가 60초(`httpx.Broker`)까지 기다린다.
- 키의 닉네임과 계좌 칸에 NUL 같은 제어 문자가 오면 400 `COMMON400`이다.
- 키 등록·고치기·명칭 바꾸기(옛 증권사 키 포함)는 저장 전에 길이를 글자 수로 본다: 명칭 100자, 계좌 값 50자(`inv_user_broker_key`의 칸 너비). 넘으면 400 `COMMON400`이고 `errors.nickname`("명칭은 100자까지 적을 수 있습니다.")·`errors.accountNo`에 칸별 글이 담긴다. 오류 글과 로그에 App Key·App Secret 값은 넣지 않는다.
- App Key·App Secret(본문 `appKey`·`appSecret`)은 앞뒤 공백과 줄바꿈을 떼고 저장한다. 틀리면 400 `COMMON400`의 `errors.appKey`·`errors.appSecret`에 칸별 글이 담긴다. 화면에 보이는 이름은 "App Key"·"App Secret"이고, 토스 명세의 이름은 `client_id`·`client_secret`이다.
  - 등록에서 없거나 `null`이거나 공백뿐이면 "App Key를 적어 주세요."·"App Secret을 적어 주세요."다. 고치기(`PUT`)에서 공백뿐이면 안 바꾼다는 뜻이다.
  - 500자(`maxSecret`)를 넘으면 "App Key는 500자까지 적을 수 있습니다."·"App Secret은 500자까지 적을 수 있습니다."다. 토스 명세에는 길이가 없다. ASCII 500자를 암호화한 값은 칸(`varchar(1000)`)에 들어간다.
  - 영문자·숫자·기호가 아닌 글자나 가운데 공백이 있으면 "App Key는 영문자, 숫자, 기호만 적을 수 있습니다."·"App Secret은 …"이다.
- 화면(T-74c, `src/keys/BrokerKeyDialog.jsx`): 키 관리 창에 증권사 고르기가 없고 본문의 `brokerCode`는 늘 `TOSS`다. `supported`가 `false`인 줄(옛 응답이면 토스가 아닌 줄)은 "지원하지 않음"과 지우기만 보인다. 계좌번호를 적는 칸은 없다: 키를 고칠 때 `GET /broker-keys/{id}/accounts`를 읽어 계좌가 둘 이상이면 고르는 칸(계좌 종류 이름과 끝 네 자리)이 보이고, 고른 `accountSeq`를 `accountNo`로 보낸다. 계좌가 하나이거나 목록을 받지 못하면 `accountNo`를 싣지 않아 저장된 값이 그대로다. 새 키를 등록한 직후에도 계좌가 둘 이상이면 이어서 고르게 한다. 키 지우기는 한 번 더 묻는다.
- 키 목록의 명칭을 누르면 그 자리에서 명칭만 바로 고친다(`PATCH /{id}/nickname`. Enter 저장, Escape는 창을 닫지 않고 고치기만 그만둔다). App Key·App Secret·계좌는 "고치기"에서 바꾼다. 키 지우기는 한 번 더 묻는다.
  - 명칭 칸 둘(폼, 바로 고치기)은 100자를 넘으면 요청 없이 칸 아래에 서버와 같은 글을 보인다. 서버의 칸별 오류도 그 칸 아래에 보인다.
  - 키 확인(T-74e, T-76f): 저장은 막지 않는다. 새로 등록했거나 App Key·App Secret을 바꿔 고친 뒤 `GET /broker-keys/{id}/accounts`를 읽어 확인한다(`src/keys/keyCheck.js`). 그동안 "키를 저장했어요. 토스증권에서 확인하는 중이에요."가 보이고 창은 닫을 수 있다(저장 중에만 막는다). 15초에 끊고, 창을 닫거나 다른 키로 옮기면 요청을 끊으며 늦은 결과는 버린다.
    - 422 `INV025`면 "키를 저장했지만 토스증권이 받아 주지 않았어요. App Key와 App Secret을 다시 확인해 주세요.", 그 밖의 실패와 15초 초과는 "키를 저장했어요. 지금은 토스증권에서 확인하지 못했으니 잠시 뒤 대시보드에서 확인해 주세요."를 경고(`role="alert"`)로 보이고 그 키의 고치기 상태로 둔다. 글이 나오면 창 안에서 경고와 "다시 확인", 그 아래 결과 한 줄까지 모두 보이게 스크롤하고 포커스는 옮기지 않는다.
    - 확인하지 못한 키는 창이 열려 있는 동안 기억한다(목록에 "확인 안 됨"). 빈 칸으로 저장하거나 "다시 확인"을 누르면 다시 읽고, 성공하면 "키를 확인했어요."와 함께 경고를 지운다. 실패하면 경고를 두고, 명칭을 바꿨으면 저장된 것도 알린다. 서버가 거절을 60초 동안 기억하므로 그 안의 "다시 확인"은 같은 거절을 받는다. 확인된 키의 명칭·계좌만 바꾸면 확인하지 않는다.
- 두 창(키 관리, 직접 입력)은 누른 버튼이 사라지는 자리마다 포커스를 남은 자리로 옮긴다(`src/common/focusAfter.js`): 명칭 고치기 저장·취소 → 명칭 버튼, 키 고치기 취소 → 그 키의 "고치기", 키를 지운 뒤 → 창 자체, 종목을 지운 뒤 → "종목 더하기", 종목을 고른 뒤 → "종목 바꾸기", 바꾸기를 누른 뒤 → 검색 칸. 창 안이 스크롤돼도 제목 줄과 ✕는 창 위쪽에 붙어 있다(`dialogs.css`의 `.dlg-root`). 창을 연 버튼이 닫을 때 이미 없거나 닫은 뒤에 사라지면(키 목록이 늦게 와 안내 화면이 바뀐 때) 본문 제목(없으면 `main`)으로 옮긴다(`focusContentIfLost`, `followOpener`). 제목은 `scroll-margin-top`이 있어 고정 헤더에 가리지 않는다. 종목 검색은 검색 칸과 결과 버튼 목록이고(콤보 상자 역할을 붙이지 않는다) 상태 글("찾는 중…", "검색 결과 N건")은 늘 있는 `role="status"` 한 곳에 나온다.
- 대시보드의 실패 목록에서 `UNSUPPORTED_BROKER` 줄에는 "API 키 관리"와 "직접 입력" 버튼이 함께 보인다.
- 안내 한 줄 "invest는 토스증권 Open API 기반입니다. 다른 증권사 종목은 직접 입력으로 함께 볼 수 있습니다."가 안내 화면, 키 관리 창, 직접 입력 창, 가이드에 있다(`INVEST_BASIS_NOTE`). 가이드는 토스 키 발급만 말한다.
- 대시보드 응답의 `brokerAssets` 줄에 `accountFallback: true`가 실려 오면(위 "계좌 고르기". 칸이 없으면 false로 다룬다) 합계 가까이에 "저장한 계좌를 찾지 못해 첫 계좌를 보여 드려요. 계좌를 다시 골라 주세요."와 키 관리 버튼이 보인다. 화면은 대시보드의 `brokerAssets`·`keys` 줄과 키 목록(`GET /broker-keys`) 줄에서 이 값을 찾고(`hasAccountFallback`), 서버가 싣는 자리는 `brokerAssets`다.

## 직접 입력한 보유 종목

증권사 키 없이도 사용자가 종목·수량·평균단가를 적어 두면 대시보드가 증권사 계좌와 함께 합친다(T-74a, 코드는 `internal/holding`과 `internal/dashboard/manual.go`).

- 테이블 `inv_manual_holding`(마이그레이션 `00007`, up·down 있음): `id`(ULID), `user_id`, `account_label`(사용자가 적는 묶음 이름, 1~20자), `stock_code`(종목 마스터 외래 키), `quantity`(`numeric(24,8)`, 0 초과. 마이그레이션 `00008`이 `bigint`에서 바꿨다. 소수점 주식을 적을 수 있다), `avg_price`(`numeric(24,8)`, 종목 통화 기준, 0 초과), `memo`(100자), `use_yn`, `create_dt`·`creator`·`modify_dt`·`modifier`(사람은 사용자 id). 같은 사용자·묶음·종목은 쓰는 줄(`use_yn = 'Y'`) 가운데 하나뿐이다(부분 유니크 인덱스 `uq_inv_manual_holding_user_label_stock`). 지운 줄은 `N`으로 남고, 같은 묶음·종목을 다시 적을 수 있다. 이 마이그레이션의 down은 테이블을 통째로 지우므로 직접 입력한 줄이 모두 사라진다(되돌리기 전에 덤프를 뜬다). `00008`의 down은 `quantity`를 `bigint`로 되돌리는데, 소수 수량이 든 줄이 하나라도 있으면 오류를 내고 아무것도 바꾸지 않는다(0.25주를 0이나 1로 바꿔 적지 않으려는 것. 그 줄을 정수로 고친 뒤 다시 내린다).
- API(모두 로그인 필수, 자기 줄만): `GET /api/v1/invest/manual-holdings`, `POST`, `PUT /{id}`, `DELETE /{id}`(`use_yn`을 `N`으로). 본문은 `accountLabel`, `stockCode`, `quantity`, `avgPrice`, `memo`, `dividendPerShare`(선택). `PUT`은 여섯 칸을 모두 바꾼다. 응답 한 줄은 거기에 `id`, `stockName`, `market`, `currency`(국내 KRW, 그 밖은 USD), `quantityText`, `avgPriceText`, `dividendPerShareText`가 붙는다.
  - `dividendPerShare`는 한 주가 한 해에 주는 배당금이다(종목 통화, 세전, 0 이상 소수 8자리까지, 틀리면 `errors.dividendPerShare`). 적지 않으면 `null`이다. `PUT`에서 빼면 지워지므로, 이 칸을 모르는 옛 화면으로 줄을 고치면 적어 둔 값이 사라진다. 칸은 마이그레이션 `00009`가 더한 `dividend_per_share`(`numeric(24,8)`)이고, `00009`를 내리면 적은 값이 사라진다.
  - `quantityText`·`avgPriceText`는 저장된 값 그대로의 글자열이다(지수 표기와 끝의 0이 없다: `"0.00000001"`, `"3"`). 숫자 칸 `quantity`·`avgPrice`는 브라우저가 double로 읽으며 16자리쯤부터 끝자리를 잃으므로(`123456789012.12345678`), 안 바뀐 값을 `PUT`으로 되돌려 보낼 때는 이 글자열을 `quantity`·`avgPrice`에 그대로 넣는다. `PUT`은 전체를 바꾸므로 `avgPrice`를 빼면 400이다.
  - 오류: 없는 줄·지운 줄·남의 줄은 모두 같은 404 `INV011`(id로 남의 줄이 있는지 알 수 없게. `INV012`는 이제 쓰지 않는다), 같은 묶음·종목 겹침 409 `INV013`, 사용자당 200줄 초과 400 `INV014`. 입력 오류는 400 `COMMON400`에 `errors`가 칸별 문구를 담는다(틀린 칸을 한 번에 모두). 종목 마스터에 없거나 쓰지 않는(`use_yn = 'N'`) 종목은 `errors.stockCode`. 수량은 0 초과 10억 이하에 소수 8자리까지(`0.25`, `3`, `"3.0"`은 3으로 저장), 평균단가는 0 초과 1조 미만에 소수 8자리까지. 응답의 `quantity`는 JSON 숫자 그대로다(정수는 `3`, 소수는 `0.25`). 묶음 이름·종목 코드·메모·주소의 id에 NUL이나 다른 제어 문자가 있으면 400이다(앞뒤를 다듬기 전에 보므로 끝에 붙은 것도 거절한다). 메모만 줄바꿈(LF·CR)을 받는다.
  - 조회·고치기·지우기 SQL은 모두 `user_id`를 조건에 함께 건다(서비스의 검사와 별개로 저장소가 남의 줄을 건드리지 못한다).
  - 상한 경합: 넣기는 한 트랜잭션에서 사용자 단위 advisory lock(`pg_advisory_xact_lock`, 키는 `inv_manual_holding:<user_id>`의 해시)을 잡고 줄 수를 세고 넣는다. 동시에 여러 건을 보내도 200줄을 넘지 않는다.
  - 지운 줄: 사용자마다 가장 최근에 지운 1000줄(쓰는 줄 상한의 5배, `holding.MaxRetired`)만 남긴다. 줄을 지울 때 같은 트랜잭션에서 그보다 오래된 지운 줄을 실제로 삭제한다. 날짜로 치우는 정리 작업은 두지 않았다.
  - 게이트웨이는 고치지 않았다. `/api/v1/invest/**`가 이미 invest로 가고, 주인 검사(`INVEST_OWNER_USER_ID`)도 이 경로에 그대로 걸린다.
- 대시보드에 합치는 규칙:
  - 직접 입력 줄은 `positions`에 `brokerCode` `MANUAL`로 들어간다. `keyId`는 줄 id가 아니라 묶음 식별자 `MANUAL:<account_label>`(같은 묶음은 같은 값), `accountNickname`은 `account_label`이다. `brokerAssets`에는 묶음마다 한 줄이 생긴다.
  - 현재가는 토스 키가 있는 사용자면 그 키로 토스에서 먼저 받고(아래 "토스 시세와 시장 정보"), 토스가 주지 않은 종목만 `stock.DetailService.Quote`(국내 Naver, 해외 Yahoo, 키 필요 없음)로 받는다(`internal/holding/prices.go`). 키가 없는 사용자는 모두 뒤의 길이다. 이하는 뒤의 길 이야기다. 이 시세는 개인 정보가 아니므로 캐시와 진행 중인 조회를 사용자끼리 나눠 쓴다: 같은 종목은 몇 명이 갖고 있어도 한 번만 묻고, 종목별 답(못 받은 것 포함)을 10초 동안 다시 쓴다.
  - 대시보드 한 번은 직접 입력 종목의 시세를 토스와 예전 출처를 모두 합쳐 5초까지만 기다린다(토스 몫은 그중 2초까지). 그때까지 온 것만 쓰고, 나머지는 3분 안에 마지막으로 받은 값이 있으면 그 값, 없으면 "시세 없음"(null)으로 낸다. 조회 자체는 요청이 끝나도 이어져(한 건 8초까지) 다음 회차의 캐시를 채운다.
  - 동시 조회 한도는 사용자마다 4건(`priceWorkers`)이고, 서비스 전체로는 16건(`priceAtOnce`)이다. 서비스 전체의 16자리는 모든 사용자가 나눠 쓴다: 느린 종목이 많은 한 사용자는 4자리까지만 차지하지만, 16자리가 다 차면 다른 사용자의 조회도 자리가 날 때까지 기다린다. 다른 사용자가 줄 서서 아직 시작하지 못한 종목을 나도 갖고 있으면 내 몫으로 바로 묻는다.
  - 다른 사용자의 조회가 이미 묻고 있는 종목은 그 조회가 시작된 때부터 1초(`priceJoinWait`)까지만 기다린다. 그 안에 오면 그 값을 쓰고, 안 오면 그 종목만 3분 안의 마지막 값이나 "시세 없음"으로 먼저 답한다(나머지 종목은 그대로 기다린다). 느린 종목 하나가 5초를 붙잡는 것은 그 종목을 처음 물은 사용자뿐이다. 조회는 뒤에서 끝나 캐시를 채운다.
  - 평가금액 = 수량 × 현재가, 매입금액 = 수량 × 평균단가, 수익 = 둘의 차, 수익률 = 수익 ÷ 매입금액. 수량은 소수 그대로 곱한다(0.25주는 현재가의 4분의 1). 국내 종목은 그대로 합계·국내 합계에 더한다.
  - 해외(USD) 종목은 증권사 계좌가 준 환율(`usdKrwRate`, 지금은 토스 계좌만 준다)로 원화로 바꿔 합계·해외 합계에 더한다. 매입금액도 지금 환율로 바꾼다(산 날의 환율은 모른다). 계좌가 준 환율이 없으면 해외 시세와 같은 Yahoo에서 키 없이 받는다(`KRW=X`, `stock.KeylessRate`. 1분 동안 모두가 나눠 쓰고, 새로 못 받으면 10분 안의 마지막 값을 `stale`로 쓴다. 500~5000원 밖의 값은 버린다). 다만 토스 계좌의 해외분이 환율이 없어 빠진 회차에는 쓰지 않는다: 일부만 환산한 합계가 온전해 보이기 때문이다. 그래도 환율이 없으면 해외 직접 입력 종목은 자기 통화 값만 보이고 `evaluationAmountKrw`는 null, 원화 합계·비중에서 빠지며 응답의 `manualFxMissing`이 true가 된다. USD가 아닌 통화도 같다. `manualFxMissing`은 직접 입력이든 토스 보유분이든 해외 종목이 환율이 없어 합계에서 빠졌다는 뜻이다(T-76j. 이름은 직접 입력만 그럴 수 있던 때의 것이다). 10분 안의 옛 환율로 바꿨으면 `stale`이 true이고 `staleAt`은 그 환율을 받은 때보다 늦지 않다.
  - 시세를 못 받은 종목은 `currentPrice`·평가금액·수익이 null로 보이고 합계에서 빠진다(매입금액도 뺀다). `failedBrokers`에는 넣지 않는다.
  - `hasKeys`는 증권사 키가 있는지만 말하고, 직접 입력이 있으면 `hasManual`이 true다. 키가 없고 직접 입력만 있어도 빈 대시보드가 아니라 합계가 든 대시보드가 나간다. 증권사 계좌가 모두 실패해도 직접 입력이 한 줄이라도 있으면 `ALL_BROKERS_FAILED` 이벤트를 보내지 않는다(`failedBrokers`는 그대로 나간다).
  - 아침 브리핑도 같은 `Build`를 쓰므로 직접 입력분이 총자산과 보유 종목에 들어간다.
- 탈퇴: `RemoveUser`가 이 테이블의 줄도 지운다(지운 줄 포함). 탈퇴 소비자는 `app.Leave`를 부르고, 이것이 `RemoveUser` 뒤에 프로세스에 남은 캐시를 버린다.
- 한계: 증권사와 이어지지 않는다. 사고팔면 사용자가 수량과 평균단가를 손으로 고쳐야 하고, 체결내역(`transactions`)은 없다. 수량은 서버(`00008`)와 화면의 입력 검사(`src/holdings/manualHolding.js`) 모두 소수 8자리까지 받는다.
- 화면(T-74c):
  - 더보기 메뉴의 "보유 종목 직접 입력"이 관리 창(`src/holdings/ManualHoldingsDialog.jsx`)을 연다. 묶음 이름, 종목(대시보드와 같은 종목 검색 `GET /stocks/search`), 수량, 평균단가(고른 종목의 통화로 이름표가 바뀐다), 메모를 적고, 목록에서 고치고 지운다(지우기는 한 번 더 묻는다). 서버의 칸별 오류(`errors`)는 그 칸 아래에, 겹침(`INV013`)·상한(`INV014`) 같은 나머지는 폼 아래 한 줄로 보인다. 보내기 전 검사는 서버와 같은 규칙·문구다(`src/holdings/manualHolding.js`). 고치기 폼은 `quantityText`·`avgPriceText`로 채우고(두 칸이 없는 옛 응답만 숫자), 수량과 평균단가는 자릿수를 잃지 않게 글자열로 보낸다. 창 목록의 수량과 평균단가도 그 글자열에 천 단위 쉼표만 넣어 소수 8자리까지 보인다. 이 창에는 주당 배당금 칸이 없지만 `PUT`이 줄 전체를 바꾸므로, 고칠 때 받은 `dividendPerShareText`를 그대로 함께 보낸다(종목을 바꾸면 보내지 않는다).
  - 저장하거나 지우면 화면이 `GET /dashboard`를 한 번 더 읽어 스트림의 다음 회차를 기다리지 않고 반영한다.
  - `hasKeys`가 false여도 `hasManual`이 true면 대시보드를 보인다. 둘 다 false일 때만 안내 화면이고, 안내 화면에는 토스 키 등록과 직접 입력 두 길이 함께 있다(`dashboardScreen`).
  - 보유 종목(T-76f, `src/dashboard/Holdings.jsx`)은 넓은 화면에서 표, 폭 640px 이하에서 카드로 저절로 바뀐다(고르는 버튼은 없다). 표의 열은 종목(이름 아래 작은 글자로 코드와 계좌), 수량, 평균단가, 현재가, 평가금액, 평가손익(수익률 함께), 비중이다. 환율이 없어 합계에서 빠진 종목의 비중은 서버가 0으로 주지만 "-"로 보인다. 종목 이름과 열 머리가 버튼이라 키보드로 상세를 열고 정렬한다(`aria-sort`). 평가손익 정렬은 원화로 바꾼 값으로 견준다(`profitKrwOf`). 가로로 넘치는 표는 `TableWrap`이라 키보드로 넘길 수 있다.
  - 표와 카드 위에는 정렬 고르기(`SortPicker`)가 있다: 평가금액 큰 순(처음 값), 평가손익 큰 순, 수익률 높은 순, 이름 순. 표의 열 머리와 정렬 상태 하나를 함께 쓰므로 서로를 따라가고, 폭이 바뀌거나 상세에 다녀와도 순서가 그대로다(저장하지는 않는다). 수익률과 이름은 열 머리가 없어 고르기에만 보인다. 열 머리로만 고를 수 있는 정렬이면 고르기에 그 이름(예: "평가손익 작은 순")이 하나 더 보인다. 견주는 값이 null인 종목은 어떤 정렬에서도 맨 뒤이고 그 안에서는 이름 순이다. 이름 순은 이름만 견주므로 시세가 없는 종목도 제자리에 있다.
  - 종목 상세를 열면 맨 위에서 종목 이름(제목)에 포커스가 가고, "← 뒤로"나 Escape로 닫으면 보던 스크롤 자리의 누른 종목으로 돌아온다(`src/dashboard/detailFocus.js`). 종목 검색에서 열었으면 종목검색 버튼으로, 그사이 종목이 없어졌으면 본문 제목으로 간다. 상세 위에 다른 창이 떠 있으면 Escape는 그 창만 닫는다(`src/common/useEscape.js`). 검색 창을 고르지 않고 닫으면 포커스는 종목검색 버튼으로 간다.
  - `brokerCode`가 `MANUAL`인 줄은 보유 종목에서 계좌 글이 "직접 입력 · 묶음 이름"이고, 배지가 있는 자리(증권사별 자산, 거래내역 등)에서는 테두리 배지다(색은 토큰만). 계좌 필터에 직접 입력 묶음도 들어가고, 계좌·묶음이 하나뿐이면 계좌 고르기는 보이지 않는다. 증권사 배지의 바탕은 흰 글자가 4.5:1 이상인 색만 쓴다(`brokers.js`, 시험이 지킨다).
  - 더보기 메뉴에는 "새로고침"이 없다(스트림이 스스로 갱신하고, 끊기면 "다시 연결"이 보인다). 테마 모드는 설정 창에서만 바꾼다. 화면에는 주문 창과 매수·매도 버튼이 없고 주문 API를 부르는 코드도 없다(T-76f. `src/noOrders.test.js`가 지킨다). 종목 상세에는 "내 보유 현황"만 보인다.
  - 값이 null인 칸(시세 없음의 현재가·평가금액·손익·수익률, 환율이 없는 해외 종목의 원화 평가액)은 0이 아니라 "-"로 보이고, 표 정렬에서는 늘 맨 아래다. 필터 요약도 그런 줄의 평가·손익을 세지 않는다.
  - `manualFxMissing`이 true면 합계 가까이에 "환율을 받지 못해 해외 종목은 합계에서 빠졌어요" 한 줄이 보인다(직접 입력이든 토스 보유분이든 환율이 없어 빠진 때다). 이때 아래 요약의 "해외"는 서버 합계가 0이나 달러 금액으로 와도 "-"다.
  - 맨 위 요약(T-76f, `src/dashboard/DashboardSummary.jsx`, 값은 `summary.js`)은 카드 한 장이다. 큰 글자 "총 자산", 그 옆 "평가손익"과 수익률(색과 부호로 함께 구분), 아래 작은 한 줄 "국내 ○○ · 해외 ○○($○○) · 환율 ○○", 그 밑에 합계 안내(조금 전 값, 환율 없음, 첫 계좌)가 있다. 서버가 null로 준 값과 0 이하인 환율은 0이 아니라 "-"다. 환율의 출처는 서버가 주지 않으므로 적지 않는다. 몰컴 모드의 상태 바도 값이 없으면 "-"이고, `manualFxMissing`이면 합계·손익 곁에 "※ 해외분 제외"가 붙는다(`stealthTotals`).
  - 화면 순서는 요약, 필터, 보유 종목(탭), 자산 구성이다. 자산 구성(`src/dashboard/PortfolioCharts.jsx`)의 "포트폴리오 구성"은 종목별 도넛 하나(위 다섯 종목과 "기타")이고 화면 읽기 프로그램에는 같은 내용의 표로 준다. 그릴 조각이 하나뿐이면(한 종목이 100%이거나 나머지가 0.1% 이하) 호가 아니라 고리 전체를 그린다(`donut.js`). "증권사별 자산"은 계좌·묶음이 둘 이상일 때만 보인다(`showsBrokerAssets`).
  - 배당 계산기(`src/dashboard/DividendCalculator.jsx`, 계산은 `dividend.js`)도 환율을 지어내지 않는다. 환율이 null·빈 값·0 이하면 해외 종목 줄은 달러 금액과 "≈ -"를 보이고, 예상 연간 배당과 월평균은 국내분만 더하며(해외에만 배당을 넣었으면 "-"), 배당을 넣은 해외 종목이 있으면 합계 아래에 같은 안내 한 줄이 보인다(`role="status"` 칸은 늘 있고 글만 들고 난다). 입력칸과 지급 주기에는 종목 이름이 든 이름이 붙는다. "배당 설정 종목" 개수에는 해외 종목도 든다.
  - 체결내역: 단가(`price`)·금액(`amount`)이 null이면 0이 아니라 "-"로, `settled`가 false인 줄은 구분 옆에 "미결제"로 보인다(`transactionDisplay`. `settled` 칸이 없는 옛 응답은 결제된 것으로 본다).
  - 묶음 이름·메모·종목 이름은 글자 그대로 저장되어 오므로 화면은 글자 노드로만 그린다(HTML로 꽂거나 `href`·`style`에 넣지 않는다). `src/holdings/holdingRender.test.js`가 스크립트 꼴 값으로 실제 컴포넌트를 그려 확인하고, 앱 소스에 `dangerouslySetInnerHTML`이 없는지도 본다.

## 운영 사실

- 운영 `INVEST_ENCRYPTION_KEY`는 2026-12-08에 새로 만들었다. 그 전에 저장된 증권사 키 2건과 카카오 토큰 1건은 복호화되지 않는다(대시보드 500). 지금 로그에서는 `error`가 `decrypt`인 줄로 찾는다(카카오는 `[MorningBriefScheduler] 카카오 발송 실패`와 `[KakaoNotificationService] 카카오 토큰 갱신 실패`). 대시보드 등에서 건너뛴 증권사 키는 `[BrokerKeyService] 브로커 키 복호화 실패, 건너뜀` 줄이다.
- 2026-12-15 주인 결정: 옛 키는 없다. 주인이 나중에 증권사 키와 카카오 연결을 다시 등록한다. 지금은 고치지 않는다.
- 2026-12-25 운영에서 토스 토큰 발급이 HTTP 403으로 거절됐다(T-71). 키 저장·복호화는 정상이었고, 5초마다 다시 불러 실패 줄이 77줄 넘게 쌓였다. ops가 지어낸 키로 서버와 PC에서 User-Agent 셋(curl, Go 기본, 브라우저 꼴)으로 불러 보니 여섯 번 모두 401 JSON이었으므로 User-Agent나 방화벽이 아니라 주인 키의 허용 IP·키 상태 쪽이다. T-73이 실패 줄에 `code`를 더했으니 배포 뒤 그 값으로 까닭을 가린다(`access_denied`면 허용 IP).
- 되돌리기: Java 이미지 태그 `java-20261215`, DB 덤프 `~/myworld/backup/invest-db-20261215-before-go.dump`. 결과 문서는 deploy-plan-blog 워크스페이스의 `deploy-invest-go-result.md`.
- invest는 한 개만 띄운다. 토스는 계정당 동시 연결이 2개라, 같은 토스 키로 둘 이상 띄우면 상한에 닿아 서로 밀어내며 재연결이 반복된다.

## 토스 호출 한도 (T-83)

토스는 클라이언트(앱 키) × 호출 묶음(Rate Limits Group)마다 초당 호출 수를 센다. 넘으면 429와 `Retry-After`를 준다. 출처는 `https://openapi.tossinvest.com/openapi-docs/overview.md`의 "Rate Limits"와 `.../openapi-docs/latest/openapi.json`의 각 API 설명 끝에 적힌 묶음 이름이다(2026-12-25에 읽음). 토스는 이 값을 예고 없이 바꿀 수 있고 지금 값은 응답 헤더 `X-RateLimit-Limit`에 있다고 적어 두었다. 실제 토스에 불러 확인한 것은 없다.

| 묶음 | invest가 부르는 호출 | 토스 한도 | invest가 보내는 간격 |
|---|---|---|---|
| `AUTH` | `POST /oauth2/token` (REST·시세 연결의 토큰) | 초당 5회 | 250ms (초당 4회) |
| `ACCOUNT` | `GET /api/v1/accounts` | 초당 1회 | 1.25초 (초당 0.8회) |
| `ASSET` | `GET /api/v1/holdings` | 초당 5회 | 250ms (초당 4회) |
| `TRANSACTION` | `GET /api/v1/transactions` (거래내역, 받은 배당 모으기) | 초당 5회 | 250ms (초당 4회) |
| `ORDER_HISTORY` | 지금은 부르지 않는다(T-76a 전의 `GET /api/v1/orders`) | 초당 5회 | 250ms (초당 4회) |
| `MARKET_INFO` | `GET /api/v1/exchange-rate`, `GET /api/v1/market-calendar/{KR·US}` | 초당 3회 | 500ms (초당 2회) |
| `MARKET_DATA_CHART` | `GET /api/v1/candles` | 초당 20회 | 62.5ms (초당 16회) |
| `MARKET_DATA` | `GET /api/v1/prices` (한 번에 200종목까지) | 초당 15회 | 약 83ms (초당 12회) |
| `STOCK` | `GET /api/v1/stocks/{symbol}/warnings` | 초당 5회 | 250ms (초당 4회) |
| `MARKET_INDICATOR` | `GET /api/v1/market-indicators/prices` | 초당 10회 | 125ms (초당 8회) |
| `MARKET_INDICATOR_CHART` | `GET /api/v1/market-indicators/{symbol}/candles` | 초당 5회 | 250ms (초당 4회) |

- 제한은 등록한 키 한 벌(앱키+시크릿, 토큰 캐시와 같은 `pairID`)마다, 묶음마다 따로 센다(`internal/broker/toss_limit.go`의 `tossLimits`, 간격 표는 `tossEvery`). 토스 클라이언트는 프로세스에 하나라서 대시보드 조회, 스트림, 브리핑, 차트, 시세 연결의 토큰 발급이 같은 제한을 같이 쓴다.
- 새 토스 호출을 더할 때는 `TossClient.call`로 보내고 그 API의 묶음을 `tossEvery`에 적는다. 표에 없는 묶음은 가장 느린 간격(1.25초)으로 보낸다.
- 간격에 걸린 호출은 실패하지 않고 차례를 기다린다. 차례가 10초(`tossWaitMax`)보다 멀거나 요청의 기한(context deadline)을 넘으면 토스에 보내지 않고 실패로 낸다(`kind` `RATE_LIMITED`, `detail` `호출 한도 대기`). 요청의 기한은 아래 "증권사가 늦을 때"의 계좌별 제한이다. 이미 기한이 지난 요청은 한도가 아니라 `UNAVAILABLE`이다.
- 429를 받으면 그 키의 그 묶음만 쉰다. `Retry-After`(초, 60초까지만 따름)가 있으면 그만큼, 없으면 1초에서 두 배씩 30초까지다(연달아 받은 횟수로 늘고 한 번 성공하면 처음으로 돌아간다). 토큰 묶음(`AUTH`)만은 `Retry-After`가 없으면 60초 쉰다. 429를 받은 GET은 쉰 뒤 한 번만 다시 보내고, 또 429면 실패다. GET이 아닌 호출(토큰 발급 POST, 앞으로의 주문)은 다시 보내지 않고 그 429가 답이다: 바꾸는 요청이 두 번 나가는 일이 없다. 무작위 간격(jitter)은 넣지 않았다(invest는 한 개만 뜬다).
- 429는 토큰 발급에서 받아도 `RATE_LIMITED`다. `AUTH`가 아니므로 60초 인증 멈춤(위 "토스 토큰 발급이 AUTH로 거절되면")에 들어가지 않고, 대신 토큰 묶음이 쉰다. 쉬는 동안 온 요청은 남은 시간이 10초 안이면 기다렸다가 발급받고, 더 멀면 보내지 않고 `RATE_LIMITED`로 끝난다(마지막 값이 있으면 `stale`로 나간다).
- 계좌 목록(`GET /api/v1/accounts`)은 키 한 벌마다 10분 동안 다시 쓴다(`accountCache`). 토스 키는 계좌 칸이 비었든 아니든 이 목록에서 계좌를 고르고(위 "계좌 고르기"), `GET /broker-keys/{id}/accounts`도 같은 목록과 같은 호출 간격(`TossClient.call`, `ACCOUNT` 묶음)을 쓴다. 키의 앱키·시크릿을 고치거나 키를 지우면 버리고(`Forget`, 토큰과 같은 자리), 보유종목 호출이 계좌 때문에 거절되면(`RESPONSE`·`ACCOUNT`) 버리고 다음에 다시 읽는다. 같은 순간에 온 요청들은 한 번만 읽고, 그 읽기는 토큰 발급처럼 한 요청의 기한이나 끊김으로 끊기지 않는다(기다리는 요청이 하나도 없을 때만 끊는다). 그 읽기가 401이면 읽기에 쓴 토큰만 버린다(`voidToken`): 그사이 발급된 새 토큰을 가진 채 기다리던 요청은 제 토큰으로 다시 읽고, 새 토큰을 버리거나 또 발급받지 않는다.
- 잔고 수집 주기: 스트림(`GET /dashboard/stream`)은 한 사용자의 스트림이 몇 개든(탭 여러 개) 증권사 수집을 15초(`dashboard.CollectEvery`)에 한 번만 하고 모든 스트림이 그 결과를 받는다(`Service.Shared`). 그보다 자주 오는 회차(기본 5초)는 마지막 수집을 다시 보낸다. 현재가는 그 사이에도 `event:quote`가 준다. 새로 연 스트림의 첫 회차는 끝난 수집을 다시 쓰지 않고 새로 모은다(`Service.Renew`. 그 순간 진행 중인 수집이 있으면 그것을 같이 받으므로 탭 여러 개를 한꺼번에 열어도 수집은 한 번이다). 저장 직후에는 그 사용자의 수집 결과를 버린다: 키를 등록·고치·지우면(별칭 고치기 포함) 이미 열려 있는 스트림도 다음 회차에 새로 모으고(`Service.KeysChanged`. 토스 호출은 그대로 호출 간격과 계좌 목록 캐시를 탄다), 직접 입력을 더하거나 고치거나 지우면 다음 회차에 직접 입력만 다시 읽어 가진 수집 결과에 합친다(`Service.ManualChanged`. 증권사는 다시 부르지 않는다). 둘 다 `/broker-keys`와 `/manual-holdings`의 GET이 아닌 요청이 400 아래로 끝난 뒤에 불린다(`app.afterWrite`). 저장하는 순간 돌고 있던 수집은 옛 값을 읽었을 수 있어 그 다음 회차가 한 번 더 읽는다. 한 번 조회(`GET /dashboard`)와 브리핑은 매번 새로 모은다(제한은 같이 쓴다). 수집을 시작한 스트림이 닫혀도 수집은 끝까지 간다.
- 브리핑 한 번은 수집을 한 번만 한다. 메일과 카카오가 같은 결과(`notification.Brief`)로 글을 쓴다.
- 토스 호출이 한도에 걸린 동안(429를 받았거나 차례가 너무 멀 때), 그리고 토스가 답하지 않거나 5xx로 답하는 동안(`broker.standsIn`) 그 계좌는 `failedBrokers`로 빠지지 않고 마지막으로 받은 잔고와 체결내역(10분 안의 것)이 그대로 나가며, 대시보드 응답의 `stale`이 `true`가 된다(REST와 `event:dashboard` 모두, 평소에는 `false`). 그 값을 받은 시각은 `staleAt`에 있다(UTC, 초 단위 RFC 3339 글자열, 예 `"2026-01-01T18:04:05Z"`. 마지막 값이 여럿이면 가장 오래된 것. `stale`이 `false`면 `null`). 마지막 값이 없거나 10분이 지났으면 `failedBrokers`에 그 실패의 문구(`RATE_LIMITED`나 `UNAVAILABLE`)로 나간다. 키를 거절했거나(`AUTH`) 계좌가 없다는(`ACCOUNT`) 답이면 마지막 값을 쓰지 않고 버린다: 그 뒤에 토스가 답하지 않아도 옛 값이 되살아나지 않는다. 읽지 못한 답(`RESPONSE`)과 `CONFIG`에도 쓰지 않는다. 잔고는 받았는데 체결내역만 받지 못한 계좌(계좌 목록·체결내역 호출이 429든 다른 실패든)도 잔고는 그대로 싣고 `stale`을 `true`로 한다: 한도나 무응답·5xx 때문이고 마지막 체결내역이 있으면 그것과 그 시각이 나가고, 아니면 체결내역은 비고 `staleAt`은 `null`이다. 계좌가 필요한 호출(토큰, 계좌 목록, 보유종목, 체결내역)이 실패한 수집은 그 키가 `failedBrokers`에 실리거나 `stale`이 `true`다. 조용히 빈 값이나 옛 값만 나가는 길은 없다(`TestFailedTossAccountCallNeverLooksLikeAFreshDashboard`). 환율만 받지 못한 때는 아래 "환율 나눠 쓰기"를 따른다. 화면은 `stale`이 `true`면 합계 가까이에 "토스에서 일부를 받지 못해 조금 전 값을 보여 드려요."를 보이고, `staleAt`이 있으면 그 시각(보는 사람의 시간대, `HH:mm:ss 기준`)을 붙인다(T-74c, `src/dashboard/positionDisplay.js`의 `dashboardNotices`). `stale` 칸이 없는 응답은 false로 다룬다.
- 현재가를 읽은 시각: `positions`의 줄마다 `priceReadAt`이 있다(UTC 밀리초 정수, REST와 `event:dashboard` 모두). 그 줄의 현재가를 받은 요청을 보내기 직전의 시각이고, 답을 받은 시각이 아니다. 답을 기다리는 사이에 난 체결이 답보다 새것이기 때문이다. 현재가가 `null`이거나 시각을 모르면 `null`이다.
  - 토스 계좌: 답을 준 잔고(`HOLDINGS`) 요청을 실제로 보내기 직전(`broker.Balance.ReadAt`). 호출 차례를 기다린 뒤의 시각이고, 429나 401 뒤에 다시 보냈으면 다시 보낸 때다. 환율만 옛것이라 `stale`인 잔고도 이번에 읽은 시각이다. `staleAt`(답이나 환율을 받은 때)과는 뜻이 다르다.
  - 직접 입력: 토스 현재가(`market.Prices`)는 토스에 묻기 시작한 때, 공유 시세(`holding.Prices`)는 그 시세를 부르기 시작한 때다. 토스 현재가가 실시간 체결이나 토스 계좌 잔고에서 온 것이면 각각 그 체결의 `receivedAt`, 그 수집을 시작한 때다. 공유 시세의 값 자체가 늦은 것일 수 있는 점은 담지 않는다.
  - 옛 값을 다시 보낼 때(마지막 잔고, 캐시의 현재가, 15초 안에 다시 보내는 같은 수집)도 시각은 처음 읽은 그대로다.
  - 견주는 규칙: 같은 종목에서 `event:quote`의 `receivedAt`이 `priceReadAt`과 같거나 뒤면 시세가 새것이고, 앞이면 대시보드의 현재가가 새것이다. 둘 다 서버 시계라 화면의 시계나 도착한 차례를 보지 않는다.
- 환율 나눠 쓰기(T-76j, `TossClient.currentRate`): 환율은 키와 상관없이 같아서 어느 키로 받았든 1분(`rateFor`) 동안 모든 키의 잔고와 배당(`UsdKrw`)이 같이 쓴다. 새로 받을 때는 키마다 호출 하나만 나가고, 그 키의 다른 요청은 그 답을 기다린다. 이 호출은 먼저 온 요청이 끊겨도 이어지고 스스로 5초(`rateAskMax`)에 끝난다. 기다리는 쪽은 남은 시간의 절반까지만 기다린다. 기다리는 동안 다른 키의 답이 먼저 오면 그것을 바로 쓴다. 거절되거나 한도에 걸린 키는 다른 키의 환율 받기를 막지 않고, 진행 중인 다른 키의 호출이 있으면 같은 절반의 시간 안에서 그 답을 기다린다. 500 이상 5000 이하(`rateMin`, `rateMax`)가 아닌 환율은 잘못된 답으로 보고 받지 못한 것으로 다룬다: 쓰지도 저장하지도 않고, `환율 조회 실패` 줄에 값 없이 `detail`이 "범위 밖"으로 남는다. `UsdKrw`는 그 키로 새 환율을 못 받으면 false를 주고, 부르는 쪽이 다음 키로 묻고 마지막에 `LastUsdKrw`(10분 안의 값)를 쓴다.
- 새 환율을 못 받았을 때: 환율 때문에 계좌가 `failedBrokers`로 빠지는 일은 없다. 이유(무응답, 5xx, 429, 차례를 못 얻음, 거절, 읽지 못한 답)는 가리지 않는다.
  - (a) 10분(`rateLastFor`) 안의 환율이 있으면 새로 받은 잔고를 그것으로 바꾼다. `stale`은 true, `staleAt`은 그 환율을 받은 때다.
  - (b) 없으면 그 계좌의 마지막 잔고(10분 안의 것, 환산된 것)를 `stale`로 낸다. 그 잔고가 (a)로 만든 것이면 `staleAt`은 그때 쓴 환율을 받은 때 그대로다.
  - (c) 그것도 없으면 해외분을 뺀 잔고를 내고 `manualFxMissing`을 true로 한다(`Balance.FxMissing`). 한 계좌만 그래도 true다. 이 잔고는 마지막 값으로 저장하지 않아 다음에 "조금 전 값"으로 나오지 않고, 이미 있던 환산된 값도 덮어쓰지 않는다. 환율이 돌아오면 다음 수집에서 바로 온전한 합계가 된다.
  - 이렇게 해외분이 빠진 응답에서 `foreignEvaluationKrw`·`foreignPurchaseKrw`·`foreignProfitKrw`·`foreignProfitRate`·`usdKrwRate`와 해외 줄의 `evaluationAmountKrw`는 0이 아니라 null이고, `foreignEvaluationUsd`는 아는 달러 금액(모르면 null)이다. 해외 종목이 정말 없으면 모두 0이고, 총합계는 해외분 없이 그대로 나간다(T-76d).
  - 해외 종목이 없는 계좌는 환율이 없거나 옛것이어도 정상 잔고다(`stale`도 `manualFxMissing`도 없음).
- 로그: `[TossInvestClient] 호출 한도 초과(429), 묶음을 쉼`(`group`, `pauseMs`)과 `[TossInvestClient] 호출 차례를 기다리지 못하고 실패`(`group`, `waitMs`)는 묶음마다 분당 한 줄이고, 그 사이에 찍지 않은 건수는 다음 줄의 `repeated`에 실린다. 한도 때문인 실패는 `[TossInvestClient] 증권사 호출 실패` 줄을 따로 남기지 않는다. `kind`가 `UNAVAILABLE`인 `증권사 호출 실패`와 `환율 조회 실패` 줄은 단계(`step`)마다 분당 한 줄이고 `repeated`를 싣는다. 운영에서 429가 없는지는 이 두 줄이 없는지로 본다.

### 증권사가 늦을 때 (T-76h)

| 길 | 계좌 하나의 제한 | 방금 시간이 넘은 계좌 |
|---|---|---|
| `GET /dashboard`(`Service.Screen`), 스트림의 모든 수집(`Service.Shared`) | 10초 | 30초(`lateFor`) 동안 3초 |
| 아침 브리핑(`Service.Build`) | 30초 | 30초 |

- 제한은 토큰, 호출 차례, 모든 호출을 합친 것이다(`internal/dashboard/patience.go`). 계좌는 나란히 모으므로 전체도 이 시간이면 끝난다. 한 키의 호출 간격은 `tossLimits`가 그대로 지킨다. 직접 입력분(시세를 최대 5초 기다린다)도 증권사와 나란히 읽는다.
- 시간이 넘은 계좌는 위 규칙대로 마지막 값(10분 안의 것)을 `stale`로 내고, 없으면 `failedBrokers`에 `API_FAILED`로 넣는다. 다른 계좌는 새 값 그대로다.
- 짧은 제한 안에 답이 오면 바로 평소 제한으로 돌아간다. 3초로 또 넘은 것은 30초를 늘리지 않는다: 30초가 지나면 10초를 다시 주므로, 5초 걸려 답하는 토스가 계속 잘리지 않는다.
- 환율은 남은 시간의 절반까지만 기다린다(호출 자체의 제한은 5초). 환율만 멈춰도 보유종목을 물을 시간이 남는다. 이때는 계좌의 시간이 넘은 것이 아니라서 회차마다 5초를 다시 기다린다.
- 답하지 않는 가짜 토스로 잰 시간(시험 시계, 계좌 하나, 2026-12-26). 제한을 넣기 전의 스트림 수집은 어느 경우나 30초였다.

| 멈춘 호출 | `GET /dashboard` 전 | 지금 |
|---|---|---|
| 토큰, 계좌 목록, 보유종목, 체결내역 중 하나 | 60초 | 10초 |
| 환율 | 60초 | 5초 |
| 토큰 뒤의 모든 호출 | 120초 | 10초 |

### 한 번의 수집이 토스에 보내는 호출 (토스 키 하나, 계좌번호 칸을 비운 경우)

| 묶음 | 고치기 전 | 지금 |
|---|---|---|
| `AUTH` | 토큰이 없을 때만 1 | 같음 |
| `MARKET_INFO` | 1 | 1분에 1(계좌가 여럿이어도, T-76j) |
| `ACCOUNT` | 2 (잔고와 체결내역이 각각, 보유종목 호출 하나를 사이에 두고) | 10분에 1 |
| `ASSET` | 1 | 1 |
| `ORDER_HISTORY` | 1 | 0 |
| `TRANSACTION` | 0 | 계좌마다 60초에 1 |

고치기 전에는 이 묶음이 대시보드 한 번, 열린 스트림마다 5초에 한 번, 브리핑 한 번에 두 번(메일·카카오) 그대로 나갔다. `ACCOUNT`는 한도가 초당 1회인데 한 번의 수집이 1초 안에 두 번을 불러서, 문서의 한도대로라면 탭 하나만으로도 넘는다. 지금은 스트림 수와 무관하게 사용자마다 15초에 한 묶음, 브리핑 한 번에 한 묶음이다.

## 소수점 주식 수량 (T-76b)

소수점으로 가진 주식의 수량을 자르지 않고 읽고 계산하고 내보낸다.

- 토스 보유종목(`GET /api/v1/holdings`)의 `items[].quantity`는 소수를 담는 문자열이다(OpenAPI 1.2.32 `HoldingsItem.quantity`: `string`, `format: decimal`). 예전에는 정수로 읽어 0.25주가 0주가 됐다. 지금은 `jv.Decimal`로 읽는다(`broker.Position.Quantity`).
- 응답의 `quantity`는 JSON 숫자 그대로다: 대시보드 `positions[].quantity`, `transactions[].quantity`, 직접 입력 `manual-holdings`의 `quantity`. 정수 수량은 예전과 같은 모양(`3`)이고 소수는 `0.25`다. 토스가 `"3.000"`처럼 끝에 0을 붙여 줘도 `3`으로 낸다(`jv.Decimal.Trimmed`).
- 토스 계좌의 평가금액·수익·수익률은 토스가 종목별로 준 값을 그대로 쓴다(수량으로 다시 곱하지 않는다). 그래서 예전에도 금액은 맞았고 수량만 잘려 보였다. 비중(`weight`)은 원화 평가금액으로 낸다.
- 직접 입력 종목은 수량 × 가격으로 금액을 내므로 수량이 소수면 금액도 그만큼이다(위 "직접 입력한 보유 종목").
- 옛 화면(`apps/myworld-invest-ui-web/src/App.jsx`)은 수량을 `fmt`(`Math.round` 뒤 천 단위 쉼표)로 그리고 배당 계산에는 `parseFloat(p.quantity)`를 쓴다. 숫자가 소수여도 깨지지 않지만 표시는 반올림된다(0.25주는 `0`, 0.5주는 `1`, 1.5주는 `2`). 정렬과 배당 계산은 소수 그대로 된다. 소수 표시는 T-76g가 한다.

## 거래내역 (T-76a)

거래내역은 두 곳에서 나가고 싣는 종류가 다르다. 대시보드의 `transactions`(체결내역)는 예전처럼 매수·매도 줄만 싣고, 더 불러오기 API(`GET /api/v1/invest/transactions`)가 매매에 더해 배당·이자·입출금·환전·수수료·입출고까지 싣는다. 코드는 `internal/broker/toss_transactions.go`(토스 읽기)와 `internal/dashboard/transactions.go`(이름 채우기, 더 불러오기).

- 토스 계좌는 `GET /api/v1/transactions`(묶음 `TRANSACTION`, 경로 표의 `TOSS:TRANSACTIONS`)로 읽는다. 경로 표(`inv_broker_api_config`)의 기본 줄은 마이그레이션이 아니라 시작할 때 `Repository.SeedConfigs`가 `broker.DefaultConfigs`에서 넣으므로(`config_id`가 없을 때만), 새 줄 `01TOSSAPICONFIG0000000006`도 배포 뒤 첫 시작에 들어간다. 토스가 아닌 키는 부르지 않으므로(위 "토스증권 기반") 대시보드 체결내역과 더 불러오기 모두 토스 키의 줄만 싣는다. 계좌는 보유종목과 같이 계좌 목록에서 고른다(저장된 값이 `accountSeq`와 같으면 그 계좌, 아니면 첫 계좌).
- 토스가 주는 것과 주지 않는 것(명세 1.2.32):
  - 미결제 내역이 먼저, 이어서 결제 완료 내역이 오고 각각 최신순이다. `from`·`to`는 결제일(`settlementDate`) 기준이고 미결제는 예상 결제일이다. `to`를 주지 않아야 예상 결제일이 뒤인 미결제도 나온다.
  - 종목 이름은 없다(`symbol`뿐). 주문·체결 시각도 없다: 결제 완료 내역의 `transactionTime`은 결제 처리 시각이고 미결제는 `null`이다. 주문 id도 없다.
  - 금액에는 부호가 없고 방향은 유형으로 안다. `isCancellation`이 true면 유형은 원거래 그대로인데 돈은 반대로 움직인다.
  - 미결제 매매는 단가(`filledPrice`)가 `null`이다. 수량은 소수일 수 있다. 채권은 `symbol`이 없고 `isinCode`뿐이다.
  - 쪽은 `limit`(기본 20, 최대 100)·`cursor`로 넘기고, 줄 수가 `limit`보다 적거나 0이어도 다음 쪽이 있을 수 있어 `hasNext`로 끝을 안다. 틀린 cursor는 400 `invalid-request`다.
- 응답 한 줄(`dashboard.Transaction`, 대시보드와 더 불러오기 API가 같은 꼴). 앞의 열한 칸은 이름과 뜻이 그대로다. 대시보드에는 `type`이 `BUY`·`SELL`인 줄만 있다.

  | 칸 | 뜻 |
  |---|---|
  | `keyId`, `accountNickname`, `brokerCode`, `currency` | 그대로 |
  | `tradeDate` | 토스: `transactionTime`의 날짜(KST), 미결제는 예상 결제일 |
  | `stockCode` | 종목 코드. 채권은 ISIN, 종목이 없는 줄(입출금·환전 등)은 `""` |
  | `stockName` | 증권사가 준 이름 → 지금 보유한 같은 코드의 이름 → 종목 마스터(`inv_stock_master`의 한글 이름, 없으면 영문) → 코드 순서로 채운다. 종목이 없는 줄은 `null`. 마스터에서 찾은 이름(없다는 것도)은 10분 동안 기억한다 |
  | `tradeType` | 매매면 `BUY`·`SELL`, 그 밖의 유형은 `""` |
  | `quantity` | `quantityExact`와 같은 값(소수 수량 그대로, 정수는 `3`, 소수는 `0.25`). 수량이 없는 줄은 0 |
  | `price`, `amount` | 토스가 `null`로 준 것은 `null`(미결제 매매의 단가, 입출고의 금액) |
  | `type` | `BUY`, `SELL`, `DIVIDEND`, `INTEREST`, `DEPOSIT`, `WITHDRAWAL`, `EXCHANGE`, `FEE`, `TRANSFER_IN`, `TRANSFER_OUT`, `OTHER`. 토스의 `EXCHANGE_IN`·`EXCHANGE_OUT`은 둘 다 `EXCHANGE`(방향은 `flow`), `SECURITIES_TRANSFER_IN`·`_OUT`은 `TRANSFER_IN`·`_OUT`, 모르는 값은 `OTHER`. |
  | `flow` | 돈이 들어왔으면 `IN`, 나갔으면 `OUT`, 돈이 움직이지 않았거나(입출고) 모르면 `""`. 취소 줄은 이미 뒤집은 값이다 |
  | `quantityExact` | 소수 수량까지(끝의 0은 뗀다: `"3.000"`은 `3`). 수량이 없으면 `null` |
  | `fee`, `tax`, `netAmount` | 수수료, 세금, 수수료·세금을 반영한 정산 금액 |
  | `settlementDate`, `settled` | 결제일(미결제는 예상일)과 결제 완료 여부 |
  | `cancelled` | 토스 `isCancellation` |
  | `transactionTime` | 토스 `transactionTime` 그대로(시간대 포함, 예 `"2026-01-02T09:00:00+09:00"`). 시간대 없이 오면 명세의 KST(`+09:00`)를 붙인다. 결제를 처리한 시각이고 주문·체결 시각이 아니다. 미결제는 `null` |
  | `exchangeRate` | 토스가 그 줄에 준 환율(소수 그대로). 없으면 `null` |

- 내용이 모두 같은 두 줄은 둘 다 싣는다. 같다는 이유로 지우지 않는다(같은 거래가 두 번 있었을 수 있다). 읽는 사이에 새 거래가 생기면 쪽 경계의 줄이 다음 쪽에 한 번 더 나올 수 있는데, 토스가 거래 식별자를 주지 않아 가를 수 없어 그대로 둔다.
- 토스가 준 `nextCursor`가 방금 보낸 cursor와 같으면 거기서 멈추고 더 없음으로 답한다. 로그는 멈췄다는 한 줄뿐이다(cursor, 계좌, 금액은 적지 않는다).

- 순서는 미결제 먼저, 그다음 `tradeDate` 최신순이고, 같은 계좌의 줄은 증권사가 준 순서를 지킨다.
- 대시보드(`GET /dashboard`, 스트림)에는 매수·매도 줄만, 최근 50건까지 싣는다. 옛 화면이 매매 줄만 알기 때문에 서버에서 막는다: 토스에는 매매만 묻고(`transactionTypes=BUY,SELL`), 증권사가 다른 종류를 섞어 주더라도 수집할 때 뺀다(`isTrade`). 매매의 취소 줄(`cancelled`)은 유형이 매매 그대로라 실린다. 배당·입출금 등 나머지 종류는 아래 더 불러오기 API에서만 나온다. 토스 계좌마다 첫 쪽 하나(`limit=50`)를 읽고, 그 답을 계좌별로 60초(`tossTradesFor`) 동안 다시 쓴다. 수집은 15초마다여도 거래내역 호출은 계좌마다 60초에 한 번이다(잔고 주기는 그대로). 키를 고치거나 지우면 이 답도 버린다. 실패했을 때의 `stale` 규칙은 위 "토스 호출 한도" 그대로다.
- 더 불러오기: `GET /api/v1/invest/transactions?cursor=&types=&from=&to=` (로그인 필수). 응답은 `{ transactions, nextCursor, hasNext }`이고 한 쪽은 50건까지다.
  - 종류를 가리지 않고 모두 준다(`types`를 주지 않으면 전부). 매매 아닌 줄을 볼 수 있는 곳은 이 API뿐이다.
  - 첫 쪽은 `cursor` 없이 부른다. `types`는 위 `type` 값을 쉼표로(`OTHER`는 토스가 거를 이름이 없어 받지 않는다), `from`·`to`는 결제일(`yyyy-MM-dd`)이다. 틀리면 400 `INV022`.
  - 다음 쪽은 `nextCursor`를 `cursor`로 그대로 보낸다. 조건은 cursor 안에 있어서 이때 보낸 `types`·`from`·`to`는 읽지 않는다(조건을 바꾸려면 cursor 없이 처음부터).
  - 사용자의 모든 계좌를 한 목록으로 잇는다. 토스 계좌는 토스 cursor로 쪽을 넘기고 조건도 토스가 거른다.
  - 줄이 50건보다 적거나 0건이어도 `hasNext`가 true일 수 있다(토스와 같은 규칙). 한 번의 요청은 계좌 수 + 2쪽까지만 토스에 묻는다.
  - cursor는 base64url로 감싼 JSON이고 계좌별로 키 id·토스 cursor·그 쪽에서 이미 보낸 줄 수를 담는다. 서명은 없다. 대신 cursor가 가리키는 키 id가 요청한 사용자의 쓰는 중인 키가 아니면 증권사를 부르기 전에 400 `INV021`이다. 남의 cursor로는 아무것도 읽지 못하고, 읽는 계좌는 언제나 그 사용자의 키와 계좌다. 읽히지 않는 cursor, 토스가 400으로 거절한 cursor도 `INV021`이고 화면은 처음부터 다시 부른다.
  - 증권사가 답하지 않으면 `INV023`이고 `detail`은 대시보드와 같은 문구다. 한도·증권사 장애는 503, 그 밖은 502.
  - 읽은 쪽은 같은 사용자의 같은 요청(조건과 cursor가 같은 것)에 10초(`txKeepFor`) 동안 증권사를 부르지 않고 다시 준다. 남의 요청에는 주지 않는다. 같은 요청이 읽는 중에 또 오면 그 읽기를 기다려 같은 답을 받는다. 키를 등록·수정·삭제하거나 탈퇴하면 그 사용자의 것을 바로 버린다(`Service.KeysChanged`). 실패한 답은 담아 두지 않는다. 담아 두는 쪽은 전체 2,048개까지다.
  - 한 사용자가 증권사에 동시에 읽는 목록은 2건(`txAtOnce`)까지다. 한 요청이 기다리는 시간은 도착한 때부터 모두 합쳐 5초(`txWaitMax`)까지다(같은 쪽을 읽는 다른 요청을 기다린 시간도 든다). 그래도 자리가 없으면 증권사를 부르지 않고 429 `INV024` "거래내역을 불러오는 중입니다. 잠시 후 다시 시도해 주세요."와 `Retry-After: 5`다. 기다리다 끊긴 요청은 바로 줄에서 빠지고 자리를 쓰지 않는다. 증권사 호출을 시작한 뒤에는 이 5초로 끊지 않는다. 다른 사용자의 요청은 이 줄에 서지 않는다.
- 옛 화면(`apps/myworld-invest-ui-web`의 체결내역 표)은 `tradeType`이 `BUY`가 아니면 "매도"로 그린다. 대시보드 응답에 매매 아닌 줄이 없으므로 화면을 고치지 않아도 잘못 그려지는 줄이 없고, 서버와 화면의 운영 반영 순서를 맞출 필요도 없다. 나머지 종류는 새 API를 읽는 화면(T-76g)이 보여 준다.

### 확인하지 못한 것

토스 명세(1.2.32)와 FAQ에 적혀 있지 않아 값을 정하지 못했고, 실제 토스에 불러 본 것도 없다. 아래는 추측 없이 지금 코드가 하는 일만 적는다.

- 미결제와 결제 완료가 쪽 경계에서 나뉘는 방식: 미결제가 먼저, 결제 완료가 뒤라는 순서만 적혀 있다. 한 쪽에 둘이 섞여 오는지, 미결제가 끝난 뒤에야 결제 완료가 시작되는지는 모른다. 코드는 받은 순서를 그대로 잇고, 여러 계좌를 합칠 때만 미결제를 앞에 둔다.
- cursor의 수명: 얼마 동안 쓸 수 있는지 적혀 있지 않다. 토스가 cursor를 400으로 거절하면 `INV021`로 답하고 화면은 처음부터 다시 부른다.
- 조회할 수 있는 가장 오래된 날짜: `from`의 하한이 적혀 있지 않다. 코드는 날짜 꼴만 보고 그대로 넘기며, 토스가 거절하면 `INV023`이다.

## 받은 배당과 종목 배당 정보 (T-76c)

사용자가 받은 배당을 토스 거래내역에서 모아 저장하고 월별·종목별·연간으로 더해 준다. 코드는 `internal/dividend`, 종목 배당은 `internal/stock/dividend.go`다.

- 테이블(마이그레이션 `00009`, 목록과 맞추는 칸은 `00010`, 둘 다 up·down 있음)
  - `inv_dividend_receipt`: 배당 한 줄. `user_id`, `broker_key_id`(처음 모은 키), `account_ref`, `toss_tx_key`, `stock_code`, `pay_date`(토스 `settlementDate`, KST), `currency`, `gross_amount`(토스 `amount`, 세전), `tax_amount`, `net_amount`(정산 금액), `cancel_yn`, `create_dt`. 토스가 주지 않은 금액은 `NULL`이다. `(user_id, toss_tx_key)`가 유일하다.
    - `seen_dt`: 토스 목록에서 마지막으로 본 때(`00010` 전에 들어와 아직 다시 보지 못한 줄은 `NULL`이고 `create_dt`로 친다). `missed_dt`: 끝까지 읽은 목록에 처음 없던 때, 다시 오면 `NULL`. `gone_yn`: `Y`면 토스 목록에서 없어진 줄이다.
  - `inv_dividend_sync`: 키와 계좌마다 마지막으로 끝까지 모은 때(`collected_dt`)와, 그 가운데 처음부터 읽은 마지막 때(`whole_dt`).
  - `account_ref`는 `accountSeq`와 계좌번호 끝 네 자리의 sha256이다. 계좌번호는 저장하지 않는다.
- 겹침 막기: 토스 명세(1.2.32)의 거래내역에는 거래 식별자가 없다. 그래서 `toss_tx_key`를 거래 내용(계좌, 결제일, 처리 시각, 종목, 통화, 금액·수수료·세금·정산 금액, 취소 여부)의 sha256에 "내용이 같은 줄 가운데 몇 번째"를 붙여 만든다. 환율은 나중에 채워질 수 있어 넣지 않는다.
  - 내용이 같은 두 줄이 한 쪽에 함께 오면 배당 두 건이다. 서로 다른 쪽에 나뉘어 오면 쪽 경계에서 같은 줄이 되풀이된 것일 수 있어 그날만 따로 다시 읽어 센다.
  - 키를 지우고 다시 등록하거나 같은 계좌를 여는 키가 둘이어도 계좌가 같으면 겹치지 않는다.
  - 토스가 이미 준 줄의 금액이나 시각을 나중에 바꾸면 키가 달라 새 줄로 들어온다. 옛 줄은 아래 "지금 목록과 맞추기"가 뺀다.
- 모으기: 토스에 `transactionTypes=DIVIDEND`, `limit=100`으로 묻는다(묶음 `TRANSACTION`, 다른 호출과 같은 간격). 주식으로 받은 배당은 토스가 입고(`SECURITIES_TRANSFER_IN`)로 주므로 들지 않는다.
  - 처음에는 `from` 없이(명세: 하한 없음) 끝까지 읽는다. 다음부터는 마지막으로 모은 날의 7일 전부터 읽는다(늦게 올라온 줄까지 받으려는 것이고 겹치는 줄은 들어가지 않는다).
  - 일주일에 한 번은 처음부터 끝까지 다시 읽어, 7일보다 오래된 날에 빠졌던 줄을 채우고 고쳐진 줄을 맞춘다. 가장 최근 일요일 07:30 KST 뒤로 처음부터 읽은 적이 없는 계좌는 다음 모으기가 처음부터 읽는다. 보통 일요일 07:30 모으기이고, 그때 못 했거나 실패했으면 그다음 모으기다. 호출 간격은 같다.
  - 빠진 줄이 있는 계좌는 다음 모으기도 처음부터 읽는다(T-76l). 그래서 토스가 덜 주어 합계에서 빠진 오래된 배당이 일요일을 기다리지 않고 토스가 다시 준 다음 모으기에서 합계로 돌아온다. 화면을 열 때 도는 모으기도 같다. 빠진 줄은 한 번 빠졌지만 아직 없어진 줄이 아닌 것(`missed_dt` 있음, `gone_yn = 'N'`)과, 없어진 줄(`gone_yn = 'Y'`) 가운데 `missed_dt`가 14일(`missedDays`) 안인 것이다. 토스가 정말 지운 줄은 다시 오지 않아, 기한이 없으면 그 계좌를 매번 처음부터 읽게 된다. 14일이 지나면 일요일에만 다시 본다. 계좌마다 따로 정하므로 다른 계좌는 7일 읽기 그대로다.
  - 때: 매일 07:30 KST에 모든 사용자, 그리고 사용자가 아래 API를 열 때 마지막 모은 지 1시간이 넘었거나 키가 바뀌었으면. 한 사용자의 모으기는 한 번에 하나다.
  - 모든 쪽을 읽은 뒤 한 트랜잭션으로 넣는다. 중간에 실패하면 아무것도 넣지 않는다. 실패하면 1분 뒤에야 다시 부르고, 키를 바꾸면 바로 부른다. cursor가 되풀이되거나 200쪽을 넘으면 읽은 만큼 넣되(취소 줄은 빼고) 끝까지 모은 것으로 치지 않는다.
- 지금 목록과 맞추기(T-76i, `reconcile.go`): 끝까지 읽은 기간 안에서는 토스가 지금 주는 목록이 맞다. 목록에 있는 줄은 전에 무엇으로 표시했든 되살린다. 목록에 없는 줄은 아래 차례로 하나만 적용한다. 줄은 지우지 않고 표시만 한다.
  1. 취소: 토스는 취소된 배당을 목록에서 빼고 취소 줄(`isCancellation`)만 준다. 같은 종목·통화·금액이고 지급일이 취소 줄보다 늦지 않은 없는 줄 하나를 `cancel_yn = 'Y'`로 바꾼다. 취소 줄 하나는 배당 하나만 뺀다. 처음 보는 취소 줄은 아직 합계에 든 줄부터(고쳐진 줄은 나중에, 그 안에서는 새 것부터) 고르고, 이미 저장된 취소 줄은 이미 취소된 줄만 지킨다. 취소된 배당과 취소 줄은 합계에서 빠지고 목록에는 `cancelled`로 남는다.
  2. 고쳐짐: 같은 계좌·종목·지급일에 옛 줄을 마지막으로 본 뒤에 들어온 새 줄이 목록에 있으면 옛 줄을 바로 뺀다(`gone_yn = 'Y'`). 옛 줄이 새 줄과 함께 오면 배당 두 건이라 둘 다 남는다.
  3. 없어짐: 새 줄이 없으면 처음 빠진 때(`missed_dt`)로부터 20시간(`goneAfter`) 이상 지난 끝까지 읽기에서도 오지 않을 때 뺀다. 토스가 몇 시간 덜 준 것일 수 있어서다. 20시간 안의 읽기(그날 다시 연 화면, 같은 계좌를 여는 다른 키, 지웠다가 다시 등록한 키)는 세지 않고 처음 빠진 때도 바꾸지 않는다. 그래서 하루에 여러 번 읽어도 한 번으로 세고, 07:30 모으기에서 처음 빠진 줄은 다음 날 07:30 모으기가 두 번째로 센다. 오후에 처음 빠진 줄은 다음 날 07:30에는 아직 세지 않고, 20시간이 지난 뒤의 첫 모으기에서 센다. 그 사이 다시 오면 `missed_dt`를 비우고 처음부터 센다.
  - `gone_yn = 'Y'`인 줄은 합계와 목록 API 모두에서 빠진다.
  - 견주지 않는 것: 끝까지 읽지 못한 모으기(오류, cursor 되풀이, 200쪽 넘음)는 아무 줄도 빼지 않는다. 읽은 기간의 맨 앞날도 견주지 않는다(`from`은 결제일 기준이고 `pay_date`가 그 결제일이라 하루면 된다).
  - 처음 보는 취소 줄이 오면 그 자리에서 처음부터 다시 읽는다. 취소된 배당이 읽은 7일보다 오래된 것일 수 있고, 짝은 모든 줄을 봐야 정해지기 때문이다. 취소 줄은 처음부터 끝까지 읽었을 때만 저장한다.
  - 한계: 지급일이 바뀐 줄은 고쳐진 것으로 알아보지 못해 옛 줄이 위 3으로 빠질 때까지 둘 다 더해진다. 7일보다 오래된 줄의 변경은 처음부터 읽을 때(보통 일요일) 처음 드러난다. 그 뒤로는 빠진 줄이 있어 다음 모으기도 처음부터 읽으므로, 토스가 정말 지웠거나 지급일이 바뀐 옛 줄은 처음 빠진 지 하루쯤 뒤에 합계에서 나간다(07:30에 처음 빠졌으면 다음 날 07:30, 오후면 늦어도 그다음 날 07:30. 지급일이 바뀐 줄이 두 번 더해지는 것도 그동안이다). 토스가 하루 넘게 덜 주면 그 줄은 합계에서 나갔다가, 다시 주면 다음 모으기에 돌아온다(처음 빠진 지 14일이 지난 오래된 줄은 일요일에). 반대 거래를 새 줄로 내는 정정은 알아보지 못한다.
- `GET /api/v1/invest/dividends/summary?year=` (로그인 필수, 자기 것만. `year`가 없으면 KST 올해)
  - `total`, `months`(늘 1~12월), `stocks`(`stockCode`, `stockName`, 원화 정산 금액이 큰 순). 각각 `currencies`(통화마다 `grossAmount`, `taxAmount`, `netAmount`, `count`)와 원화로 합친 `grossKrw`, `taxKrw`, `netKrw`를 준다.
  - 원화 환산은 대시보드와 같은 곳의 지금 환율이다. **배당을 받은 날의 환율이 아니다.** 응답의 `fxBasis`가 `CURRENT`이고 `fxNote`에 같은 말이 있다. 쓴 환율은 `usdKrwRate`다. 1분 안에 받은 환율은 다시 쓰고, 새로 받지 못하면 10분 안의 마지막 값을 쓴다.
  - 환율이 없으면 달러가 든 원화 합계는 0이 아니라 `null`이고 `fxMissing`이 `true`다. 원화 합계는 묶음마다 따로 반올림해 월 합과 연 합이 몇 원 다를 수 있다.
- `GET /api/v1/invest/dividends?stockCode=&cursor=` (로그인 필수, 자기 것만): `dividends`(`id`, `payDate`, `stockCode`, `stockName`, `currency`, `grossAmount`, `taxAmount`, `netAmount`, `cancelled`, `keyId`), `nextCursor`, `hasNext`. 지급일 최신순 50건씩이다. 다음 쪽도 같은 `stockCode`로 부른다.
- 두 응답 모두 `collectedAt`(모든 키를 마지막으로 끝까지 모은 때, UTC. 한 번도 끝까지 못 모은 키가 있으면 `null`), `collecting`(5초를 기다려도 안 끝나 저장된 것만 준 경우, 잠시 뒤 다시 부른다), `collectFailed`(마지막 모으기가 다 되지 않음)를 싣는다. 모으기가 실패해도 저장된 것으로 200이다. 목록의 다음 쪽은 모으지 않으므로 세 칸이 `null`·`false`·`false`다.
- 오류: 연도나 종목이 틀리면 400 `INV026`, cursor가 읽히지 않으면 400 `INV027`.
- 지우기: 키를 지워도 받은 배당은 남는다. 탈퇴하면 `RemoveUser`가 두 테이블의 줄을 지운다. 모으기는 그 키의 줄을 잠근 채로만 저장하므로, 탈퇴하거나 키를 지운 뒤에 끝난 모으기는 아무것도 남기지 않는다.
- 종목 상세의 `dividendPerShare`·`dividendYield`: 국내는 Naver 값 그대로다. 해외는 Yahoo 차트 API(`events=div`)의 배당을 배당락일 기준 최근 365일로 더하고, 수익률은 그것을 현재가로 나눈다. Yahoo는 연간 배당금이나 수익률을 따로 주지 않는다.
  - 한계: 특별 배당도 더해지고, 배당을 막 시작했거나 주기가 바뀐 종목은 한 해치와 다를 수 있다. 배당이 없거나 Yahoo가 답하지 않으면 둘 다 `null`이다. 공식 API가 아니라 언제든 바뀔 수 있다.
  - 해외 종목 상세는 배당을 요청 시작부터 2초까지만 기다린다. 넘으면 두 칸을 `null`로 내보내고, 조회는 뒤에서 마저 받아(30초까지) 다음 요청에 쓴다. 보관은 아래 대시보드와 같은 것(`DividendCache`)이라, 실패한 종목은 10분 동안 `null`이다. 종목 마스터에 없는 해외 코드는 상세에서 배당을 조회하지 않고 `null`이다.
  - 뒤에서 도는 배당 조회는 차례를 기다리는 것까지 모두 합쳐 64개(`dividendAskingMax`)까지다. 자리가 없으면 조회를 시작하지 않고 기다림 없이 아는 값만 준다(모르면 `null`). 이것은 "아직 모름"이라 실패나 배당 없음으로 보관하지 않고, 다음 요청이 다시 조회한다. 같은 종목의 조회는 하나로 모으고, 서버를 내리면 모두 끝낸다.
- 대시보드 `positions`의 줄마다 `dividendPerShare`, `annualDividend`(주당 배당금 × 수량, 종목 통화), `annualDividendKrw`(지금 환율)가 붙는다. 직접 입력 종목에 적은 값이 먼저이고, 없으면 위 종목 배당을 쓴다. 모르면 `null`이다. 종목 마스터에 없는 보유 종목(국내 우선주·ETF 등)의 배당도 조회한다. 대시보드는 조회를 기다리지 않는다: 처음에는 `null`이고 뒤에서 받아(전체 2건씩, 12시간 보관, 실패하면 10분 뒤 다시) 다음 회차에 채운다.
- 로그 `[DividendService] …`에는 키 id, 넣은 건수, 실패의 `kind`만 남긴다. 종목과 금액은 적지 않는다.
- 실제 토스 계좌로 확인한 것은 없다. 명세와 가짜 토스 서버로만 확인했다.

## 종목 코드의 꼴 (T-76m)

- 국내 코드는 숫자로 시작하는 6자리 영문·숫자다(`005930`, `0101N0`). 미국 티커는 숫자로 시작하지 않는다. 이 판정(`stock.CountryOf`)을 마스터에 없는 종목의 나라, 직접 입력 종목의 통화, KIND 목록에서 받을 코드에 같이 쓴다.
- 종목 마스터의 클래스 주식은 점 하나로 저장한다(`BRK.B`). Nasdaq 목록에서 점 뒤 한 글자만 받고, 유닛(`.U`)·워런트(`.W`)·권리(`.R`)·우선주(`$`)는 넣지 않는다. `otherlisted.txt`에서는 CQS Symbol 칸도 본다: 자기 코드는 클래스 주식처럼 보여도(`NE.A`) 그 칸이 워런트(`.WS`)·유닛(`.U`)·권리(끝의 소문자 `r`)면 뺀다. 이미 채워진 DB에는 월요일 01:00 전체 동기화 때 들어온다.
- 상세·시세·차트·배당은 요청받은 코드로 마스터를 먼저 찾고, 없으면 대문자로 바꿔 다시 찾는다. 해외 코드는 한 글자 클래스 앞의 빗금과 붙임표도 점으로 바꾼다(`BRK-B` → `BRK.B`). 두 글자 이상이 붙은 코드(`BAC-PB` 같은 우선주, 유닛, 워런트)는 적은 꼴 그대로 둔다. 응답의 `stockCode`는 요청받은 코드 그대로고, 저장된 보유·배당 줄의 코드는 바꾸지 않는다. 종목 검색(`/stocks/search`)은 적은 글자 그대로 찾고, 같은 규칙으로 바꾼 꼴이 다르면(`brk-b`, `brk/b` → `BRK.B`) 그것으로도 찾아 새로 나온 종목을 뒤에 붙인다(합쳐 15건까지). 검색어(`q`)는 앞뒤 빈칸을 뗀 뒤 150자(바이트가 아니라 글자 수)까지고, 넘으면 400 `COMMON400`에 "검색어는 150자까지 적을 수 있어요."를 준다. 빈 검색어는 빈 목록이다.
- 종목 마스터를 바로 채우는 `POST /api/v1/invest/stocks/sync`는 관리자만 부른다(로그인 없이 401 `COMMON401`, 관리자가 아니면 403 `COMMON403`). 바로 답하고 KIND와 Nasdaq 목록은 뒤에서 받는다.
- 알림 설정의 종목은 `GET /api/v1/invest/notification/settings`의 `stocks`로 읽는다. 더하기는 `POST /settings/{id}/watchlist`, 지우기는 `DELETE /settings/{id}/watchlist/{stockId}`다.
- 빗금이 든 코드(`BRK/B`)는 gateway가 받지 않아 상세가 열리지 않는다. 점이나 붙임표 꼴(`BRK.B`, `BRK-B`)을 쓴다.
- 상세와 차트의 `stockName`은 저장된 코드 그대로(`AAPL`) 물으면 마스터의 이름을 그대로 준다. 동기화가 미국 종목의 한글 이름을 빈 문자열로 넣으므로 빈 이름이 나가고, 화면은 그때 증권사가 준 보유 이름을 쓴다. 바꿔서 찾은 꼴(`aapl`, `brk-b`)은 비지 않은 이름(한글, 영문, Yahoo, 코드 순)을 준다.
- 배당 캐시는 마스터의 꼴(대문자, 한 글자 클래스 앞은 점)을 열쇠로 써서 같은 종목이 적은 꼴마다 따로 쌓이지 않는다.
- Yahoo에는 대문자로, 한 글자 클래스 앞은 붙임표로 묻는다(`BRK-B`). Yahoo를 부르는 자리는 `stock.yahooSymbol` 하나를 쓴다.
- 토스가 클래스 주식의 코드를 어떤 꼴로 주는지는 **확인하지 못함**: 공개 명세(OpenAPI 1.2.32)에는 국내 6자리(숫자 또는 영문·숫자), 미국 "영문 티커", 허용 글자(영문 대/소문자, 숫자, `.`, `-`)만 있고 클래스 주식의 예가 없다. 토스에는 코드를 바꾸지 않고 보낸다. 배당 줄·직접 입력 종목과 마스터를 잇는 SQL은 코드가 똑같아야 이름이 붙는다.

## 토스 시세와 시장 정보 (T-76d)

명세는 토스 OpenAPI 1.2.32(`.../openapi-docs/latest/openapi.json`)다. 실제 토스에 불러 확인한 것은 없고 시험은 모두 가짜 서버다. 아침 브리핑은 예전 출처(Naver·Yahoo) 그대로다.

### 현재가

- 토스 키가 있는 사용자의 현재가는 `GET /api/v1/prices`에서 여러 종목을 한 번에 받는다. 직접 입력 종목(대시보드), 종목 상세, `/price`가 같은 값(`market.Prices`)을 읽으므로 화면끼리 어긋나지 않는다. 종목 상세의 PER·PBR·EPS·BPS·시가총액·52주·전일 종가는 예전 출처 그대로이고 현재가와 전일 대비만 바뀐다.
- **키로 받은 값은 그 키의 사용자에게만 준다.** 모두가 나눠 쓰는 시세 캐시(`holding.Prices`)에는 넣지 않는다. 읽을 때마다 키가 지금도 있는지 보고, 키를 등록·수정·삭제하거나 탈퇴하면 버린다(`Services.KeysChanged`).
- 5초 동안 다시 쓰고, 새로 못 받으면 10초까지만 쓴다. 토스 계좌의 잔고에 실려 온 현재가와 실시간 체결가가 더 새것이면 그것을 쓴다.
- 토스는 2초까지만 기다린다. 토스가 주지 않은 종목, 0 이하인 값, 저장된 종목과 통화가 다른 값은 "없음"으로 치고 그 종목만 예전 출처에 묻는다. 묶음에 모르는 종목이 있어 404가 오면 절반씩 나눠 다시 물어 나머지는 살린다.
- 토스가 모른다고 답했거나 값을 주지 않은 종목은 사용자마다 따로 기억해 10분 동안 다시 묻지 않는다(한 사용자에 500종목까지, 넘으면 오래된 것부터 잊는다). 호출이 실패한 종목(오류, 429, 시간 초과)은 기억하지 않는다. 모르는 종목이 많아 한 번에 다 가려내지 못하면(나누기는 물어보는 시간 5초 가운데 3초까지만 한다) 그때까지 알아낸 것을 남기고 다음 회차에 나머지만 이어서 묻는다. 토스에서 값을 받은 적 있는 종목은 아직 모르는 종목과 다른 호출로 물으므로, 가려내는 동안에도 값의 출처가 바뀌지 않는다.
- 실패하거나 한도에 걸리면 그 사용자의 시세 호출을 10초 쉬고 그동안 예전 출처를 쓴다.

### 차트와 매수 유의

- 토스 키가 있으면 모든 기간(1D·1W·1M·3M·1Y)이 토스 캔들이다. 10초 안에 오지 않거나 비면 Yahoo다. 6M은 없앴다(모르는 기간은 1M과 같다).
- 토스 캔들은 1분봉과 일봉뿐이다. 1W는 최근 5거래일의 1분봉을 정규장 15분봉으로 묶는다(`TossClient.FetchWeek`. 호출은 일봉 1번과 하루에 2번쯤). 하루라도 못 받으면 가운데가 빈 차트를 내지 않고 Yahoo로 간다.
- `before`의 시간대 `+`는 `%2B`로 보낸다(명세가 요구한다). 전에는 `+` 그대로여서 200봉이 넘는 1D·1Y 차트의 다음 쪽 요청이 명세와 달랐다. `before`는 그 봉을 포함하므로 쪽이 겹치는 봉 하나는 버린다.
- 종목 상세의 `warnings`는 `[{"code","name"}]`이다(`GET /api/v1/stocks/{symbol}/warnings`). 키가 없거나 유의 사항이 없거나 조회가 실패하면 빈 목록이고 상세는 그대로 나간다. 명세에 없는 코드는 이름이 "매수 유의 종목"이다.

### 장 상태

- 대시보드 응답(REST와 `event:dashboard`)의 `marketState`는 `{"KR":{"state":"OPEN","nextOpen":null},"US":{"state":"CLOSED","nextOpen":"2026-12-28T01:00:00Z"}}` 꼴이다. `GET /api/v1/market-calendar/{KR·US}`에서 받아 1시간 동안 모두가 나눠 쓴다(휴장일이 들어 있고 사용자와 무관한 값이다).
- `OPEN`은 토스에서 거래되는 시간 전부다: 국내 장전·정규·장후, 해외 주간·장전·정규·장후. `nextOpen`은 닫혀 있을 때만 있다.
- 응답이 비었거나, 거래일인데 정규장 시각이 없거나 읽을 수 없으면 그 응답을 통째로 쓰지 않고 `장 운영 시간 조회` 단계의 `[TossInvestClient] 시장 정보 조회 실패` 줄을 남긴다(휴장일은 구간이 모두 null이라 여기에 들지 않는다). 그때는 앞서 받아 둔 값을 쓰고, 그것도 없으면 짐작한다.
- 토스에서 받은 값이 없거나 다음 영업일까지 지난 값이면 짐작한다: 국내 평일 09:00~15:30(`KrMarketState`), 미국 평일 09:30~16:00(뉴욕). 휴장일을 모르고 `nextOpen`은 null이다.
- **두 시장이 모두 닫힌 동안 스트림의 회차는 사용자가 고른 주기와 60초 가운데 긴 쪽이다.** 그 전에 장이 열리면 그때 바로 보낸다. 오류로 끝난 회차 뒤에는 고른 주기로 다시 시도한다. 주석 줄(15초)은 그대로라 화면이 끊긴 것으로 보지 않는다. 키나 직접 입력을 고치면 화면이 REST로 다시 받는다.

### 시장 지표

- `GET /api/v1/invest/market/indicators`(로그인 필요)는 `[{"code","name","value","change","changeRate","asOf"}]`다. 코스피(`KOSPI`), 코스닥(`KOSDAQ`), 달러 환율(`USD_KRW`) 차례다. **나스닥과 S&P 500은 토스 명세의 시장 지표 목록에 없어 넣지 않았다.**
- 토스 키가 없으면 빈 목록이다. 값은 30초 동안 모두가 나눠 쓰고, 못 받은 항목은 10분까지 마지막 값을 쓰다가 뺀다.
- 지수의 `change`는 전 거래일 종가 대비(일봉 2개에서 고른다), 환율의 `change`는 한국 시간 0시의 환율 대비다. `changeRate`는 %다. 견줄 값을 모르면 둘 다 null이다.

## 실시간 시세 (토스 WebSocket)

대시보드 스트림(`GET /api/v1/invest/dashboard/stream`)을 열어 둔 사용자가 보유한 종목이 체결되면, 주기 조회 사이에도 `event:quote`가 바로 나간다. 코드는 `myworld-invest/internal/quote/`(허브·세션·토스 연결)와 `internal/dashboard/handler.go`다.

### 흐름

1. 스트림이 열리면 그 사용자의 시세 연결을 하나 만든다. 같은 사용자의 스트림(여러 탭)은 연결 하나를 같이 쓰고, 마지막 스트림이 닫힌 뒤 30초 동안 새 스트림이 없으면 연결을 닫는다. 그 안에 스트림이 다시 열리면 그 연결을 이어 쓴다. 서비스가 끝날 때는 모두 닫는다.
2. 주기 조회(`event:dashboard`)가 끝날 때마다 허브에 "토스 키(복호화되는 첫 번째 것)"와 "모든 계좌(토스 계좌와 직접 입력 묶음)의 보유 종목"을 알린다. 시세는 종목을 가진 증권사와 무관하므로 토스 연결 하나로 다 받는다. 국내는 통화가 KRW이고 코드가 6자리(숫자·영문 대문자)인 종목(`trade:kr`), 해외는 통화가 USD인 종목(`trade:us`)이다.
3. 연결은 토스 REST와 같은 토큰(`internal/broker/toss.go`의 발급·캐시)을 핸드셰이크의 `Authorization: Bearer`로 보낸다. 구독은 선언형이라, 보유 종목이 바뀌면 전체 목록을 다시 보낸다(빠진 종목은 토스가 해제한다). 계좌 하나가 실패한 회차에는 그 계좌의 종목을 알 수 없으므로 더하기만 하고 빼지 않는다. 계좌가 다 모였는지는 쓰는 토스 키 수(옛 증권사 키는 세지 않는다)와 `brokerAssets`의 증권사 줄 수로 보며, 직접 입력 묶음(`MANUAL`)은 키가 아니므로 세지 않는다. 직접 입력 종목도 `positions`에 있으므로 2의 규칙에 맞으면 구독 목록에 들어간다(토스 키가 없으면 연결 자체가 없다).
4. 체결 프레임을 받으면 그 사용자의 열린 스트림마다 `event:quote`를 보낸다. 같은 종목은 스트림마다 초당 한 번까지만, 마지막 값으로 보낸다. 스트림이 느려 쓰기가 막혀도 시세 수신은 막히지 않는다: 스트림마다 종목별 최신 값 하나만 들고 있고(최대 100종목), 새 값이 오면 옛 값을 버린다.
5. `event:dashboard`는 그대로 잔고·체결내역·환율의 기준이다. 스트림이 보내는 주기는 그대로(기본 5초)지만 증권사 수집은 사용자마다 15초에 한 번이다(아래 "토스 호출 한도"). 시세 연결이 붙어 있는 동안 보낸 회차에는 `"realtime": true`가 들어 있다(연결이 붙기 전인 첫 회차와 REST `GET /dashboard`는 `false`).

### 스트림과 연결의 정리

- 스트림의 응답 헤더와 첫 주석 줄은 수집을 기다리지 않고 바로 나간다. 첫 회차는 준비되는 대로 뒤따른다.
- HTTP 서버는 다음 요청을 기다리는 연결을 120초 뒤에 닫는다(`app.Server`의 `IdleTimeout`). 응답 중인 스트림에는 세지 않는다. `WriteTimeout`은 스트림을 정해진 시간에 끊으므로 두지 않고, 쓰기마다 `StreamWriteLimit`을 건다.
- 스트림마다 15초에 한 번 주석 줄(`:` 한 줄과 빈 줄)을 쓴다(`dashboard.StreamBeat`). 화면의 줄 파서는 주석 줄을 버리므로 이벤트가 되지 않는다. 주기가 긴 스트림도 회차 사이에 쓰기를 해 보게 하려는 것이다. 회차는 스트림 루프 옆에서 한 번에 하나씩 만들어지므로, 수집이 차례를 기다려 회차가 늦어져도(`collectLimit` 30초까지) 주석 줄과 시세는 제때 나가고 스트림은 닫히지 않는다. 늦은 회차는 준비되는 대로 나간다.
- 스트림에 쓰는 일(회차, 시세, 주석 줄)이 실패하거나 15초 안에 끝나지 않으면(`dashboard.StreamWriteLimit`) 그 스트림을 닫고 시세 구독을 푼다.
- 스트림 하나는 30분까지만 산다(`dashboard.StreamLife`, 로그 `[DashboardController] SSE 스트림 수명 만료`). 서버가 응답을 끝내면 화면은 끊겼을 때와 같은 재연결로 다시 붙는다.
- 한 사용자(토스 키 한 벌)의 바깥 시세 연결은 스트림 수와 상관없이 하나다. 마지막 스트림이 닫히고 30초(`quote.Options.Linger`) 뒤에 닫히며, 닫는 중인 연결이 다 닫힌 뒤에야 그 사용자의 다음 연결을 만든다. 그래서 스트림을 빠르게 열고 닫아도 한 사용자의 연결이 동시에 둘이 되지 않는다.

### 이벤트 모양

```
event:quote
data:{"stockCode":"005930","currentPrice":72000,"change":null,"changeRate":null,"currency":"KRW","time":"09:30:42","receivedAt":1767573042123}
```

- `currentPrice`: 체결가(숫자). `currency`: `KRW` 또는 `USD`. `time`: 체결 시각을 한국 시간 `HH:mm:ss`로 바꾼 것(읽지 못하면 `""`).
- `receivedAt`: 서버가 그 체결 프레임을 읽은 시각(UTC 밀리초 정수). 초당 한 번 제한으로 늦게 나가도 읽은 시각 그대로다. 대시보드의 현재가와 견줄 때는 이 값을 `priceReadAt`과 견주고(위 "현재가를 읽은 시각"), 토스가 준 체결 시각인 `time`은 쓰지 않는다.
- `change`·`changeRate`(전일 대비, %)는 토스 체결 프레임에 없어서 항상 `null`이다. 전일 대비를 주는 증권사 연결을 끼우면 숫자가 들어간다. 그동안 전일 대비는 `event:dashboard`의 값이 기준이다.

### 화면이 시세를 얹는 법

- 화면(`apps/myworld-invest-ui-web`)은 `event:quote`에서 종목 코드, 현재가, 통화만 쓴다(`streamEvents.js`의 `parseQuote`). 전일 대비는 마지막 `event:dashboard`의 값을 그대로 둔다. 통화와 코드가 모두 같은 보유 줄만, 계좌가 달라도 전부 바꾼다.
- 계산은 `src/dashboard/quotes.js`의 `applyQuotes`다. 평가금액 = 수량 × 현재가, 수익과 수익률은 평균단가 기준이고 식과 반올림은 서버의 `merge`·`sumManual`과 같다. 총·국내·해외 합계, 비중, 증권사별 자산도 다시 계산한다. 매입금액은 시세로 바뀌지 않으므로 합계는 서버 값에 평가금액이 바뀐 만큼을 더한다. 해외 줄은 달러로 계산하고 원화와 합계는 마지막 대시보드의 `usdKrwRate`로 바꾼다. 환율이 없거나 서버가 원화로 바꾸지 못한 줄은 원화 값과 합계를 건드리지 않는다.
- `src/dashboard/quoteBoard.js`가 마지막 대시보드와 그보다 새 시세를 쥔다. 화면에는 250ms(`QUOTE_FLUSH_MS`)에 한 번만 넘긴다.
- 대시보드가 오면 서버 값이 기준이다. 다만 서버는 같은 수집을 15초 동안 회차마다 다시 보내므로 도착한 차례로 새것을 가리면 값이 뒤로 간다. 그래서 그 종목의 서버 현재가가 시세를 받을 때와 같고 받은 지 15초(`QUOTE_HOLD_MS`, 서버의 `CollectEvery`와 같은 값)가 안 된 시세는 다시 얹는다. 서버 현재가가 바뀌었거나 시세가 그보다 오래됐으면 버린다. `CollectEvery`를 바꾸면 이 값도 바꾼다.
- 응답의 `realtime`이 `true`면 머리말의 LIVE 옆에 "실시간"이 붙는다. 시세로 바뀌는 동안에는 숫자 세어 올리기와 비중 막대의 움직임을 끄고, 시세 칸에는 `aria-live`를 달지 않는다.

### 상한과 한계

- 연결 하나에 100종목까지 구독한다(토스 상한: 연결당 구독 100건). 넘는 종목은 코드 순으로 뒤에서부터 빠지고 주기 조회로만 갱신된다.
- 토스는 계정당 동시 연결이 2개다. 넘으면 가장 오래된 연결이 끊긴다. invest는 사용자당 연결 하나만 쓰지만, 같은 토스 키로 invest를 두 벌 이상(파드 여러 개, 로컬과 운영 동시) 돌리면 서로 밀어내며 재연결이 반복될 수 있다.
- 토스 키가 없거나 복호화되지 않는 사용자는 실시간 없이 주기 조회로만 돈다.
- 구독 직후에는 값이 오지 않고 다음 체결부터 온다. 장이 열리지 않은 시간에는 체결이 없어 `event:quote`도 없다(연결은 유지된다). 토스 시세는 유실될 수 있는 채널이라 중간 체결이 빠질 수 있다.
- 토스가 거부한 종목(`stock-not-found`, `symbol-market-mismatch`)은 그 연결에서 다시 선언하지 않고 주기 조회에 맡긴다.
- 구독 선언은 연결 하나에서 1초에 한 번까지만 보낸다(토스 한도: 초당 5회). 그 사이에 보유 종목이 여러 번 바뀌면 기다렸다가 마지막 상태 하나만 보낸다. 연결이 붙은 뒤의 선언은 마지막 선언 시각을 보는 한 곳에서만 나가므로, 기다림이 끝나는 순간에 새 변경이 겹쳐도 1초에 한 번이다.
- 받은 시세 가운데 지금 선언한 종목(시장과 코드가 모두 같은 것)이 아닌 것은 버린다. 값이 0 이하이거나, 숫자로 읽히지 않거나, 한 주 값의 상한(국내 1억 원, 해외 1천만 달러)을 넘거나, 지수 자릿수가 ±9를 넘는 것도 버리고 `event:quote`로 내보내지 않는다. 그 종목은 다음 주기 조회의 값이 기준이다.
- 시세 연결(사용자와 스트림을 묶는 단위)은 사용자 id마다 하나다. 사용자끼리 연결을 나눠 쓰지 않는다.
- 화면 반영은 T-72b의 일이다.

### 실패 처리

- 연결 실패·끊김·`server-shutdown`·무응답(75초 동안 아무 프레임도 없음: PING 간격 60초에 답을 기다리는 15초를 더한 것)·64KB(`tossReadLimit`)를 넘는 프레임은 1초에서 두 배씩, 최대 60초 간격으로 다시 붙는다(간격의 20%까지 무작위로 더한다). 핸드셰이크의 리다이렉트 응답은 따라가지 않고 연결 실패로 다룬다. 60초 넘게 붙어 있던 연결이 끊기면 간격은 1초로 돌아간다. 다시 붙으면 구독을 다시 선언한다.
- 무응답인 연결은 닫는 인사를 기다리지 않고 바로 끊으므로, 끊긴 뒤 몇 초 안에 새 연결에서 시세가 다시 온다.
- 60초마다 텍스트 `PING`을 보낸다(토스는 클라이언트가 180초 동안 아무것도 안 보내면 끊는다).
- 핸드셰이크가 401이면 캐시의 토큰을 버리고 한 번 새로 발급해 다시 붙는다. 연결 중에 `auth-revoked`(토큰 만료·재발급)가 오면 토큰을 버리고 새 토큰으로 다시 붙는다.
- 토큰 발급이 거절되거나(키 문제), 새 토큰도 401이거나, 403(허용 IP 아님)이면 60초 간격으로만 다시 시도한다.
- 토큰은 REST 호출과 같은 캐시에서 받으므로, 토큰 발급이 거절돼 60초 멈춤에 걸린 동안의 시세 재시도는 토스를 부르지 않고 같은 실패를 돌려받는다. 주기 조회와 시세 연결을 합쳐도 토스에 묻는 것은 키 한 벌에 60초에 한 번이다.
- 핸드셰이크에도 REST 호출과 같은 `User-Agent`(`httpx.UserAgent`)를 싣는다.
- 어느 경우에도 스트림과 주기 조회는 계속 돈다.

### 설정

| 환경 변수 | 기본값 | 뜻 |
|---|---|---|
| `INVEST_QUOTE_REALTIME` | 켬 | `false`면 시세 연결을 만들지 않는다(끄는 법). 다시 켜려면 지우거나 다른 값을 넣고 재시작한다 |
| `TOSS_WS_URL` | `wss://openapi-ws.tossinvest.com/ws/v1` | 시세 WebSocket 주소. `wss`만 받고, `ws`는 `localhost`·루프백 주소일 때만 받는다(토큰이 평문으로 나가지 않게). 사용자 정보가 든 주소와 빈 호스트도 거절한다(`TOSS_API_URL`과 같은 판정). 거절되면 서비스는 뜨고 시세 연결만 60초 간격으로 보류한다 |
| `TOSS_API_URL` | `https://openapi.tossinvest.com` | 토스 REST 주소(토큰·계좌). 로컬 확인에서 가짜 서버를 가리킬 때만 바꾼다. `TOSS_WS_URL`과 같은 규칙으로 검사한다: `https`만 받고, `http`는 `localhost`·루프백 주소일 때만 받는다. 사용자 정보가 든 주소, 다른 스킴, 빈 호스트는 거절하고 서비스가 시작하지 않는다 |

k8s에는 값이 없으므로 운영은 기본값(켬, 운영 주소)으로 돈다.

### 로그

`[QuoteHub]` 로그는 userId, 종목 수, kind(`token`, `unauthorized`, `forbidden`, `dial`, `dropped`, `idle`, `auth-revoked`, `server-shutdown` 등 정해진 낱말)만 남긴다. 토큰·앱키·계좌번호·메시지 원문·종목 코드는 남기지 않고, 시세 한 건마다 로그를 남기지 않는다.

### 다른 증권사를 끼우려면

`quote.Feed`(`Broker`, `Connect`)와 `quote.Conn`(`Declare`: 구독 전체를 바꿈, `Ping`, `Recv`, `Close`)을 구현해 `internal/app/app.go`에서 `quote.NewHub`에 넘긴다. 연결 수명, 재연결, 초당 한 번 제한, 버퍼는 허브가 한다.

### 확인한 토스 명세 (2026-12-25, 로그인 없이 공개 문서만)

- `https://developers.tossinvest.com/llms.txt`: 주소, 핸드셰이크 인증, 명세 위치.
- `https://openapi.tossinvest.com/openapi-docs/overview.md` "웹소켓 연동": 선언형 구독, 한도(계정당 연결 2개, 연결당 구독 100건, 선언 5회/초), keepalive(180초, `PING` 60초 권장), 토큰 만료·폐기, 에러 코드, 핸드셰이크 HTTP 상태(401·403·503).
- `https://openapi.tossinvest.com/openapi-docs/latest/asyncapi.json` (AsyncAPI 3.0, 문서 버전 1.2.3): 체결 프레임 `{"type":"message","topic":"trade:{시장}:{symbol}","data":{"price","volume","timestamp","currency"}}`, 구독 ack, 에러 프레임, `PING`/`pong`, 종료·재연결 규칙.
- 실제 토스에 붙어 확인한 것은 없다. 운영 확인은 토스 토큰 발급이 풀린 뒤(T-73) 장 시간에 한다.
