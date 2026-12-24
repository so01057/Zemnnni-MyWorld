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
- KIS는 만료·무효 토큰을 HTTP 200 `rt_cd=1`뿐 아니라 HTTP 5xx + `msg_cd` `EGW00123`/`EGW00121`로도 준다. 둘 다 토큰 거부(AUTH)로 보고 한 번 재발급한다(1분 재발급 간격은 그대로).
- 증권사 토큰 캐시는 등록한 키 한 벌(앱키+시크릿)마다 따로 둔다(`internal/broker/values.go`의 `tokenCache`, 토스·KIS·키움 공통). 캐시 키는 `sha256(appKey + NUL + appSecret)`이고 앱키·시크릿·토큰 원문을 캐시 키나 로그에 넣지 않는다. 키의 앱키·시크릿을 고치거나 키를 지우면 그 한 벌의 토큰을 버린다. 앱키나 사용자로 묶는 캐시·맵을 새로 만들 때도 같은 규칙을 쓴다.

## 운영 사실

- 운영 `INVEST_ENCRYPTION_KEY`는 2026-12-08에 새로 만들었다. 그 전에 저장된 증권사 키 2건과 카카오 토큰 1건은 복호화되지 않는다(대시보드 500, 로그 `[crypto] 복호화 실패`).
- 2026-12-15 주인 결정: 옛 키는 없다. 주인이 나중에 증권사 키와 카카오 연결을 다시 등록한다. 지금은 고치지 않는다.
- 되돌리기: Java 이미지 태그 `java-20261215`, DB 덤프 `~/myworld/backup/invest-db-20261215-before-go.dump`. 결과 문서는 deploy-plan-blog 워크스페이스의 `deploy-invest-go-result.md`.
- invest는 한 개만 띄운다. 토스는 계정당 동시 연결이 2개라, 같은 토스 키로 둘 이상 띄우면 상한에 닿아 서로 밀어내며 재연결이 반복된다.

## 실시간 시세 (토스 WebSocket)

대시보드 스트림(`GET /api/v1/invest/dashboard/stream`)을 열어 둔 사용자가 보유한 종목이 체결되면, 주기 조회 사이에도 `event:quote`가 바로 나간다. 코드는 `myworld-invest/internal/quote/`(허브·세션·토스 연결)와 `internal/dashboard/handler.go`다.

### 흐름

1. 스트림이 열리면 그 사용자의 시세 연결을 하나 만든다. 같은 사용자의 스트림(여러 탭)은 연결 하나를 같이 쓰고, 마지막 스트림이 닫히면 연결을 닫는다. 서비스가 끝날 때는 모두 닫는다.
2. 주기 조회(`event:dashboard`)가 끝날 때마다 허브에 "토스 키(복호화되는 첫 번째 것)"와 "모든 계좌(토스·키움·KIS)의 보유 종목"을 알린다. 시세는 종목을 가진 증권사와 무관하므로 토스 연결 하나로 다 받는다. 국내는 통화가 KRW이고 코드가 6자리(숫자·영문 대문자)인 종목(`trade:kr`), 해외는 통화가 USD인 종목(`trade:us`)이다.
3. 연결은 토스 REST와 같은 토큰(`internal/broker/toss.go`의 발급·캐시)을 핸드셰이크의 `Authorization: Bearer`로 보낸다. 구독은 선언형이라, 보유 종목이 바뀌면 전체 목록을 다시 보낸다(빠진 종목은 토스가 해제한다). 계좌 하나가 실패한 회차에는 그 계좌의 종목을 알 수 없으므로 더하기만 하고 빼지 않는다.
4. 체결 프레임을 받으면 그 사용자의 열린 스트림마다 `event:quote`를 보낸다. 같은 종목은 스트림마다 초당 한 번까지만, 마지막 값으로 보낸다. 스트림이 느려 쓰기가 막혀도 시세 수신은 막히지 않는다: 스트림마다 종목별 최신 값 하나만 들고 있고(최대 100종목), 새 값이 오면 옛 값을 버린다.
5. `event:dashboard`는 그대로 잔고·체결내역·환율의 기준이다. 주기도 그대로다. 시세 연결이 붙어 있는 동안 보낸 회차에는 `"realtime": true`가 들어 있다(연결이 붙기 전인 첫 회차와 REST `GET /dashboard`는 `false`).

### 이벤트 모양

```
event:quote
data:{"stockCode":"005930","currentPrice":72000,"change":null,"changeRate":null,"currency":"KRW","time":"09:30:42"}
```

- `currentPrice`: 체결가(숫자). `currency`: `KRW` 또는 `USD`. `time`: 체결 시각을 한국 시간 `HH:mm:ss`로 바꾼 것(읽지 못하면 `""`).
- `change`·`changeRate`(전일 대비, %)는 토스 체결 프레임에 없어서 항상 `null`이다. 전일 대비를 주는 증권사 연결을 끼우면 숫자가 들어간다. 그동안 전일 대비는 `event:dashboard`의 값이 기준이다.

### 상한과 한계

- 연결 하나에 100종목까지 구독한다(토스 상한: 연결당 구독 100건). 넘는 종목은 코드 순으로 뒤에서부터 빠지고 주기 조회로만 갱신된다.
- 토스는 계정당 동시 연결이 2개다. 넘으면 가장 오래된 연결이 끊긴다. invest는 사용자당 연결 하나만 쓰지만, 같은 토스 키로 invest를 두 벌 이상(파드 여러 개, 로컬과 운영 동시) 돌리면 서로 밀어내며 재연결이 반복될 수 있다.
- 토스 키가 없거나 복호화되지 않는 사용자는 실시간 없이 주기 조회로만 돈다.
- 구독 직후에는 값이 오지 않고 다음 체결부터 온다. 장이 열리지 않은 시간에는 체결이 없어 `event:quote`도 없다(연결은 유지된다). 토스 시세는 유실될 수 있는 채널이라 중간 체결이 빠질 수 있다.
- 토스가 거부한 종목(`stock-not-found`, `symbol-market-mismatch`)은 그 연결에서 다시 선언하지 않고 주기 조회에 맡긴다.
- 구독 선언은 연결 하나에서 1초에 한 번까지만 보낸다(토스 한도: 초당 5회). 그 사이에 보유 종목이 여러 번 바뀌면 기다렸다가 마지막 상태 하나만 보낸다.
- 받은 시세 가운데 지금 선언한 종목(시장과 코드가 모두 같은 것)이 아닌 것은 버린다. 값이 0 이하이거나, 숫자로 읽히지 않거나, 한 주 값의 상한(국내 1억 원, 해외 1천만 달러)을 넘거나, 지수 자릿수가 ±9를 넘는 것도 버리고 `event:quote`로 내보내지 않는다. 그 종목은 다음 주기 조회의 값이 기준이다.
- 시세 연결(사용자와 스트림을 묶는 단위)은 사용자 id마다 하나다. 사용자끼리 연결을 나눠 쓰지 않는다.
- 화면 반영은 T-72b의 일이다.

### 실패 처리

- 연결 실패·끊김·`server-shutdown`·무응답(150초 동안 아무 프레임도 없음)은 1초에서 두 배씩, 최대 60초 간격으로 다시 붙는다(간격의 20%까지 무작위로 더한다). 핸드셰이크의 리다이렉트 응답은 따라가지 않고 연결 실패로 다룬다. 60초 넘게 붙어 있던 연결이 끊기면 간격은 1초로 돌아간다. 다시 붙으면 구독을 다시 선언한다.
- 60초마다 텍스트 `PING`을 보낸다(토스는 클라이언트가 180초 동안 아무것도 안 보내면 끊는다).
- 핸드셰이크가 401이면 캐시의 토큰을 버리고 한 번 새로 발급해 다시 붙는다. 연결 중에 `auth-revoked`(토큰 만료·재발급)가 오면 토큰을 버리고 새 토큰으로 다시 붙는다.
- 토큰 발급이 거절되거나(키 문제), 새 토큰도 401이거나, 403(허용 IP 아님)이면 60초 간격으로만 다시 시도한다.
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
