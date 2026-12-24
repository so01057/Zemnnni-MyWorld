# invest

어느 봇이든 invest를 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 서비스: `myworld-invest/` (Go, `go.work`에 포함, 마이그레이션은 `myworld-invest/migrations/`). 2026-12-15 10:48 KST부터 운영도 Go다(PR #51).
- 화면: `apps/myworld-invest-ui-web/`
  - 대시보드 실시간 스트림: `GET /api/v1/invest/dashboard/stream?interval=<초>`를 `EventSource`가 아니라 fetch로 읽는다(`src/dashboard/dashboardStream.js`, 줄 파서는 `src/dashboard/sseParser.js`). 토큰은 `Authorization` 헤더로만 보내고 주소에 싣지 않는다. 게이트웨이도 주소의 `?access_token=`을 받지 않아(T-58b), 쿼리 토큰만 붙인 요청은 401이다. 끊기면 1초에서 두 배씩, 최대 30초 간격으로 다시 붙고 그때의 최신 토큰을 쓴다(이벤트를 받으면 간격은 1초로 돌아간다). 401이면 공용 세션 갱신(`useAuthSession`의 `refresh`)을 한 번 거쳐 다시 붙고, 그래도 401이거나 다른 4xx(408·429 제외)면 멈춘다. 첫 데이터 전에 실패하면 REST(`GET /api/v1/invest/dashboard`)로 한 번 받아 본다. 서버가 보낸 `event:error`는 연결을 유지한 채 문구만 보인다. 토큰이 갱신돼도 붙어 있는 연결은 다시 열지 않는다. 머리말의 연결 표시는 연결됨(LIVE)·재연결 중·끊김 셋이고 `src/dashboard/streamStatus.js`의 `nextStreamStatus` 한 곳에서만 바뀐다. 더 붙지 않게 되는 모든 길(갱신 뒤에도 401, 403 같은 4xx, 화면이 끊음, 로그아웃)에서 끊김이 된다. 끊김이면 본문 맨 위에 안내 한 줄과 `다시 연결`(누를 곳 44px)이 나오고, 누르면 스트림을 새로 열고 포커스를 본문(`main`)으로 옮긴다. 머리말의 표시는 폭 640px 이하에서 숨지만 이 안내 줄은 모든 폭에서 보인다. 화면 읽기 프로그램에는 늘 있는 숨은 `role="status"` 칸의 글만 바꿔 알린다(`nextStreamAnnouncement`: 끊김, 다시 연결하는 중, 다시 연결됨. 상태가 바뀔 때만, 처음 붙을 때는 알리지 않음). 재연결 횟수 제한은 없다. 서버가 내려가 있는 동안 간격은 1·2·4·8·16초를 거쳐 30초(`RECONNECT_MAX_MS`)에서 멈추고, 그 뒤로는 30초마다 다시 붙으며 표시는 재연결 중이다. 서버는 따로 heartbeat를 보내지 않고 `interval`마다 이벤트를 하나 보내므로, 열린 연결에 `interval`의 3배(최소 30초, 5초 주기면 30초·300초 주기면 15분) 동안 바이트가 하나도 안 오면 화면이 끊고 같은 길로 다시 붙는다. 5초마다 살피며, 살핌이 10초 넘게 늦었으면(숨은 탭의 타이머 지연, 잠든 기기) 끊지 않고 그때부터 다시 잰다. 끝나지 않은 이벤트가 파서에 1MiB(UTF-16 글자 수 1,048,576, `SSE_MAX_PENDING_CHARS`) 넘게 쌓이면 버리고 `console.warn`을 한 번(내용 없이) 남긴 뒤 끊고 다시 붙는다.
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

## 운영 사실

- 운영 `INVEST_ENCRYPTION_KEY`는 2026-12-08에 새로 만들었다. 그 전에 저장된 증권사 키 2건과 카카오 토큰 1건은 복호화되지 않는다(대시보드 500, 로그 `[crypto] 복호화 실패`).
- 2026-12-15 주인 결정: 옛 키는 없다. 주인이 나중에 증권사 키와 카카오 연결을 다시 등록한다. 지금은 고치지 않는다.
- 되돌리기: Java 이미지 태그 `java-20261215`, DB 덤프 `~/myworld/backup/invest-db-20261215-before-go.dump`. 결과 문서는 deploy-plan-blog 워크스페이스의 `deploy-invest-go-result.md`.
