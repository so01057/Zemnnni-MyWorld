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
