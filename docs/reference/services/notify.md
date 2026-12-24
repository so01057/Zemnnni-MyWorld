# notify

어느 봇이든 notify 서비스를 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 이 서비스는

- 알림 서비스다. 다른 서비스가 Redis Stream에 보낸 알림 이벤트를 받아 사용자별로 저장하고, 서비스별 "방"으로 묶어 보여 준다. 이벤트 계약은 [`../notification-events.md`](../notification-events.md)이고, 이 문서와 다르면 계약 문서를 따른다.
- MyWorld 사용자 누구나 자기 알림을 본다(주인 결정 2026-12-23). 가입 절차와 멤버십 표가 없다. 로그인한 사용자(`X-User-Id`)면 되고, 늘 그 사용자 것만 읽고 바꾼다.
- 서비스: `myworld-notify/` (Go, 모듈 `github.com/so01057/Zemnnni-MyWorld/myworld-notify`). 구성은 yuunnmy와 같다: `cmd/server`, `internal/app`(라우터·백그라운드 조립), `internal/platform`(설정·DB·Redis·마이그레이션), `migrations/`(embed + goose, 버전 테이블 `nt_goose_db_version`).
- 포트 `8087`, DB `myworld_notify`(사용자 `myworld_notify`). yuunnmy(8086) 다음 빈 값이다.
- 테이블 접두: `nt_` + 기능. 기능은 `internal/<기능>/`에 둔다. 지금은 `internal/inbox`(받은 알림, `nt_notification`)뿐이고, 대화는 `internal/chat`(`nt_chat_*`)으로 나란히 붙인다. `internal/live`는 기능이 아니라 실시간 연결(SSE) 자체다. 테이블이 없고, 기능이 `live.Feed`를 구현해 자기 이벤트를 싣는다.
- 받기·저장·목록 API(T-57b), 실시간 연결(T-57h), 웹 화면(T-57g), 웹 화면의 실시간 연결(T-57l)까지 있다. 휴대폰 푸시, 대화, 데스크톱 앱, 배포는 아래 "열린 과제".

```bash
cd myworld-notify
test -z "$(gofmt -l .)" && go vet ./... && go test ./...
go test -race ./...   # cgo가 필요하다. gcc가 없는 Windows에서는 WSL이나 CI에서 돌린다
NOTIFY_IT_ADMIN_URL="postgres://postgres@127.0.0.1:55432/postgres?sslmode=disable" go test -count=1 -run TestIntegration ./internal/app/
```

- `go.work`에 등록돼 있다(T-57c). `npm run verify`의 go 단계가 이 모듈의 gofmt·vet·단위 테스트를 돌리고, `npm run verify:e2e`가 `TestIntegration`과 `go-common/notifyevent`의 통합 테스트를 로컬 스택의 Postgres·Redis로 돌린다.
- 로컬 스택: `bash scripts/dev-stack.sh up gateway notify`(서비스를 적지 않으면 notify도 같이 뜬다). DB `myworld_notify`를 만들고 8087에 띄운다. 새 알림을 1초 주기로 받는다(`NOTIFY_CONSUME_INTERVAL_MS=1000`). 확인은 `curl http://127.0.0.1:8087/health`.
- `TestIntegration`은 `NOTIFY_IT_ADMIN_URL`(버려도 되는 Postgres의 관리자 연결)이 없으면 건너뛴다. Redis는 `NOTIFY_IT_REDIS_ADDR`(기본 `127.0.0.1:56379`, 비밀번호 없음)이고 DB 14번을 쓴다. 스트림 이름이 계약으로 고정이라 다른 것과 섞이지 않게 번호를 따로 잡았다(`go-common/notifyevent` 시험은 15번). Pub/Sub 채널은 DB 번호와 상관없이 Redis 하나에 하나라, 시험의 신호가 같은 Redis에 붙은 로컬 스택의 notify에도 간다. 그 사용자의 연결이 없으면 버려지므로 해가 없다.
- 단위 시험은 Redis 없이 돈다. Redis 전달(`internal/live/redis.go`)은 프로세스 안에서 도는 `miniredis`(시험 전용 의존성)로 본다.

## 테이블

| 테이블 | 내용 |
|---|---|
| `nt_notification` | 알림 한 줄 = 사용자 한 명의 알림 하나. `id`(ULID), `user_id`, `service`, `type`, `title`, `body`, `path`, `level`, `dedupe_key`, `occurred_at`, `read_at`(읽기 전 NULL), 기본 컬럼 |
| `nt_goose_db_version` | goose 버전 |

- 고유 `uq_nt_notification_dedupe (user_id, service, dedupe_key)`: 같은 일은 한 줄만 남는다.
- 색인 `idx_nt_notification_room (user_id, service, id)`: 방 목록·방 안 목록·읽음 처리가 모두 이 색인을 쓴다. `idx_nt_notification_occurred_at`은 보관 정리용으로 만들었지만, 정리 조건이 `LEAST(occurred_at, create_dt)`가 되면서(아래 "탈퇴와 보관") 지금은 쓰이지 않는다. 정리는 하루 한 번 표 전체를 훑는다. 표가 커져 느려지면 색인을 그 식으로 바꾼다.
- `id`의 시각 부분은 받은 시각이 아니라 `occurred_at`이다. 계약이 "도착 순서가 아니라 `occurredAt`으로 보여 준다"고 정해서, id 순서가 곧 보여 주는 순서가 되게 했다. `occurred_at`이 서버 시계보다 앞서면 id의 시각만 받은 시각으로 자른다(시계가 빠른 발행 쪽의 알림이 맨 위에 박히지 않게). `occurred_at` 값은 그대로 둔다.
- `id` 컬럼은 `COLLATE "C"`다. DB 로캘과 상관없이 ULID가 바이트 순서로 정렬된다.
- 컬럼 길이는 계약의 길이 그대로다. `service`·`level`에는 CHECK를 두지 않았다. 계약이 같은 버전에서 값을 더할 수 있고, 무엇이 올바른지는 `notifyevent.Parse` 한 곳이 정한다.
- 읽음은 `read_at` 하나로 나타낸다. 읽음 여부 컬럼을 따로 두지 않는다. 응답의 `readYn`은 `read_at`에서 만든다.
- 시각 컬럼은 모두 UTC다. `creator`에는 알림을 보낸 서비스 이름이 들어간다.
- 다음 마이그레이션 번호는 `00002`다.

## 환경 변수

| 변수 | 기본값 | 뜻 |
|---|---|---|
| `PORT` | `8087` | HTTP 포트 |
| `DB_URL` | `postgres://localhost:55432/myworld_notify?sslmode=disable` | 호스트·포트·DB. 사용자와 비밀번호는 넣지 않는다 |
| `DB_USERNAME` | `myworld_notify` | DB 사용자 |
| `DB_PASSWORD` | 없음 | 비밀값. 기본값 없음 |
| `REDIS_HOST`, `REDIS_PORT` | `localhost`, `56379` | 알림 스트림과 탈퇴 스트림이 있는 Redis |
| `REDIS_PASSWORD` | 없음 | 비밀값. 기본값 없음 |
| `NOTIFY_CONSUME_INTERVAL_MS` | `2000` | 새 알림을 기다리는 시간이자 실패한 뒤 쉬는 시간 |
| `WITHDRAWAL_CONSUME_INTERVAL_MS` | `30000` | 탈퇴 스트림을 읽는 간격 |
| `NOTIFY_RETENTION_DAYS` | `90` | 알림 보관 일수 (`occurred_at` 기준, 1 이상) |
| `NOTIFY_STREAM_HEARTBEAT_MS` | `25000` | 실시간 연결에 주석 줄(`: ping`)을 보내는 주기. 중간 프록시가 조용한 연결을 끊는 시간보다 짧게 둔다 |
| `NOTIFY_STREAM_MAX_AGE_MS` | `900000` | 실시간 연결 하나의 최대 수명(15분). 지나면 서버가 끊고 화면이 새 토큰으로 다시 붙는다 |
| `NOTIFY_STREAM_MAX_PER_USER` | `5` | 사용자 한 명이 파드 하나에 동시에 열 수 있는 실시간 연결 수 |

숫자 변수에 1 이상의 정수가 아닌 값을 넣으면 경고 로그를 남기고 기본값을 쓴다. 보관 일수 0은 첫 정리에서 모든 알림을 지우므로 받지 않는다.

## API

모두 `/api/v1/notify` 아래이고 로그인이 필요하다(`X-User-Id` 없으면 401 `COMMON401`). 응답은 `{"success": true, "data": ...}`, 실패는 problem+json이다. 시각은 UTC RFC3339다.

| 요청 | 하는 일 |
|---|---|
| `GET /rooms` | 알림이 있는 서비스마다 방 하나. `{unreadCount, rooms: [{service, unreadCount, last: {id, title, occurredAt}}]}`. 바깥 `unreadCount`는 전체 안 읽은 수. 방은 마지막 알림이 새로운 순서 |
| `GET /rooms/{service}/notifications?before=<id>&limit=<n>` | 그 방의 알림을 새것부터. `limit` 기본 30, 100보다 크면 100. `{items: [{id, service, type, title, body, path, level, occurredAt, readYn, readAt}], hasNext, nextBefore}`. 다음 쪽은 `before=<nextBefore>` |
| `POST /rooms/{service}/read` 본문 `{"upTo": "<id>"}` | 그 방에서 `upTo`까지(포함) 읽음으로 바꾼다. `{service, unreadCount}`(읽은 뒤 그 방의 안 읽은 수). 여러 번 불러도 같고, 이미 읽은 알림의 `read_at`은 바뀌지 않는다 |
| `DELETE /notifications/{id}` | 자기 알림 하나를 지운다. 남의 것이거나 없으면 똑같이 404 `COMMON404` |
| `GET /stream` | 실시간 연결(`text/event-stream`). 아래 "실시간 연결(SSE)" |

- `limit`이 1 이상의 정수가 아니거나 `before`·`upTo`·`Last-Event-ID`가 ULID가 아니면 400 `COMMON400`.
- 소문자 ULID는 대문자로 바꿔 받는다(`before`, `upTo`, 지울 `id`, `Last-Event-ID`). ULID는 대소문자를 가리지 않지만 `id` 컬럼은 바이트 순서로 비교해서, 바꾸지 않으면 소문자 id가 저장된 모든 id보다 크게 보여 `before`는 첫 쪽을 돌려주고 `upTo`는 방 전체를 읽음으로 바꾼다(#295 verifier 메모).
- 경로는 맞지만 방식이 다른 요청(예: `POST /rooms`)은 405 `COMMON405`, 없는 경로는 404 `COMMON404`다. 둘 다 problem+json이다.
- `upTo`는 찾는 값이 아니라 위치다. 남의 알림 id를 넣어도 바뀌는 것은 부른 사용자의 알림뿐이다.
- 알림이 없는 방을 물으면 빈 목록이 나온다. `service` 값이 계약의 목록에 있는지는 보지 않는다(모양만 본다).
- 게이트웨이 라우트가 있다(T-57d): `/api/v1/notify/**`와 `/notify/health`가 `NOTIFY_SERVICE_URL`(기본 `http://localhost:8087`)로 간다. 로컬은 `http://127.0.0.1:8080/api/v1/notify/rooms`에 `Authorization: Bearer <토큰>`으로 부른다. 토큰은 헤더로만 받는다. `?access_token=` 쿼리는 notify에서 통하지 않는다([auth-gateway.md](auth-gateway.md) "notify 라우트와 오래 열린 연결(SSE)").

## 실시간 연결(SSE)

`GET /api/v1/notify/stream`. 열려 있는 화면과 데스크톱 앱이 새 알림과 안 읽은 수 변화를 바로 받는다. 코드는 `internal/live`(연결·전달)와 `internal/inbox/feed.go`(알림 이벤트)다. 대화 메시지도 뒤에 같은 연결로 보낸다(`live.Feed`를 하나 더 붙인다).

- 인증은 다른 API와 같다. `Authorization` 헤더로 온 요청만 게이트웨이가 `X-User-Id`를 채우고, 없으면 401이다. 쿼리로 토큰을 받는 길은 없다. 그래서 화면은 `EventSource`(헤더를 못 붙인다)가 아니라 `fetch`로 스트림을 읽고, 다시 붙을 때 `Last-Event-ID` 헤더를 직접 넣는다.
- 응답 헤더: `Content-Type: text/event-stream`, `Cache-Control: no-store`, `X-Accel-Buffering: no`.

| 이벤트 | `id:` | `data` | 언제 |
|---|---|---|---|
| `notification` | 알림 id | `{id, service, title, body, path, level, occurredAt}` | 새 알림이 저장됐을 때. 바로 뒤에 `unread`가 한 덩어리로 따라온다 |
| `unread` | 없음 | `{unreadCount, rooms: [{service, unreadCount}]}`. 바깥은 전체, `rooms`는 알림이 있는 방 전부(서비스 이름순) | 연결 직후 한 번, 새 알림·읽음 처리·삭제 뒤 |
| `reset` | 없음 | `{}` | 놓친 이벤트가 있을 수 있다. 화면은 방 목록과 알림 목록을 REST로 다시 읽는다 |
| 주석 줄 `: ping` | | | `NOTIFY_STREAM_HEARTBEAT_MS`마다. 이벤트가 아니다 |

- 저장한 뒤에만 보낸다. `inbox.Service.Save`가 줄을 새로 넣었을 때만 신호를 낸다. 이미 있는 알림(같은 `dedupeKey`)과 저장 실패는 보내지 않는다.
- 파드 사이 전달: Redis Pub/Sub 채널 `myworld:notify:live`. 실리는 것은 `{"k": 종류, "u": 사용자 id, "i": 알림 id}`뿐이고 제목·본문은 싣지 않는다. 신호를 받은 파드는 그 사용자의 연결이 있을 때만 DB에서 알림과 안 읽은 수를 읽어 보낸다. 같은 파드 안의 연결도 이 채널을 거쳐 받는다(길이 하나다). 그래서 레플리카가 몇 개든, 받기를 한 파드와 연결을 쥔 파드가 달라도 간다.
- Pub/Sub은 쌓아 두지 않는다. Redis가 잠깐 끊기면 그 사이 신호는 사라진다. 채널에 다시 붙으면(go-redis가 알아서 다시 구독한다) 그 파드의 모든 연결에 `reset`을 보낸다. 신호를 받고 DB를 읽지 못했을 때도 그 사용자에게 `reset`을 보낸다. 신호를 내지 못한 경우(저장은 됐는데 `PUBLISH` 실패)는 경고 로그만 남고, 화면은 다음에 목록을 읽을 때 본다.
- 이어 받기: `Last-Event-ID: <마지막으로 받은 notification의 id>`로 다시 붙으면 그 알림보다 **뒤에 받은** 알림을 오래된 것부터 `notification`으로 다시 보내고 `unread`를 보낸다. 기준은 id 순서가 아니라 받은 시각(`create_dt`)이다. id는 `occurred_at`을 따르므로, 늦게 도착한 옛 알림은 id가 작아 id 순서로 자르면 빠진다. 받은 시각이 같은(마이크로초까지) 알림은 한 번 더 갈 수 있다. 그 id의 알림이 그 사용자에게 없거나(지웠거나 보관 기간이 지났거나 남의 것) 놓친 알림이 100건(`inbox.ReplayLimit`)을 넘으면 다시 보내지 않고 `reset`을 보낸다.
- 화면이 지킬 것: 같은 알림이 두 번 올 수 있으니 id로 겹침을 거른다. 처음 열 때는 스트림에 먼저 붙고 나서 목록을 읽는다(반대로 하면 그 사이 알림을 놓친다). `Last-Event-ID`에는 목록에서 본 id가 아니라 스트림으로 받은 마지막 `notification`의 id를 넣고, 받은 적이 없으면 넣지 않는다. 연결이 끝나면(서버가 정상 종료로 끊는 경우 포함) 새 토큰으로 다시 붙는다.
- 연결 수명: 게이트웨이는 연결을 시작할 때만 토큰을 보고, 만료 시각을 헤더로 넘기지 않는다. 그래서 `NOTIFY_STREAM_MAX_AGE_MS`(기본 15분)가 지나면 서버가 끊는다. 토큰이 만료됐거나 로그아웃한 사용자의 연결이 그만큼은 더 열려 있을 수 있다. 만료 시각에 맞춰 끊으려면 게이트웨이가 만료 시각 헤더를 넘겨야 한다(게이트웨이는 Sensitive 경로라 따로 한다).
- 동시 연결: 사용자당 파드 하나에 `NOTIFY_STREAM_MAX_PER_USER`(기본 5)개. 넘으면 새 연결을 429 `COMMON429`로 거절한다(오래된 연결을 밀어내지 않는다. 밀어내면 창들이 서로 끊고 다시 붙기를 되풀이한다). 상한은 파드별이라 레플리카가 N개면 최대 N배다.
- 느린 연결: 연결마다 보낼 덩어리 64개까지 쌓아 둔다. 차면 그 연결만 끊는다. 한 번 쓰기가 10초 안에 끝나지 않아도 끊는다. 다른 연결은 기다리지 않는다.
- 탈퇴: 탈퇴 이벤트를 처리한 파드가 `kick` 신호를 내고, 모든 파드가 그 사용자의 연결을 끊는다. 토큰이 아직 살아 있으면 다시 붙을 수는 있다(알림은 이미 지워졌다).
- 내려갈 때: `SIGTERM`을 받으면 전달 고루틴이 모든 연결을 끝내고(`reason=shutdown`) 새 연결은 503 `COMMON503`으로 거절한다. 그래서 HTTP 서버 종료가 열린 연결을 기다리지 않는다.
- 로그: 연결 시작·종료에 `userId`, 끝난 이유(`client-gone`, `max-age`, `slow`, `kicked`, `shutdown`, `write-failed`), 열려 있던 초만 남긴다. 제목·본문은 남기지 않는다(`TestLogsNeverCarryEventData`, `TestAnnounceFailureNeverFailsTheChange`).
- 지연: 받기 주기(`NOTIFY_CONSUME_INTERVAL_MS`)가 아니라 스트림 읽기가 막혀 기다리는 방식이라, 발행부터 화면까지는 보통 바로다. 받기가 실패해 쉬는 동안만 그 주기만큼 늦는다.
- 다른 창에서 알림을 지웠을 때는 `unread`만 간다. 지워진 알림을 다른 창 목록에서 빼는 이벤트는 아직 없다.
- 로컬 확인: `curl -N -H "Authorization: Bearer <토큰>" http://127.0.0.1:8080/api/v1/notify/stream`.

## 웹 화면

- 앱: `apps/myworld-notify-ui-web/` (Vite + React, `@myworld/ui-common`). dev 포트 `5181`(home 5180 다음 빈 값). 구성은 yuunnmy 화면과 같다(env, Dockerfile, manifest·sw·아이콘). 새 npm 의존성은 없다.
- 로그인만 하면 쓴다(`useAuthSession`과 ui-common `LoginRequired`: 확인 중 표시, 없으면 로그인 화면으로, 로그인에서 막 돌아왔는데도 silent가 실패하면 안내에서 멈춤). 가입 절차와 정회원 확인이 없다.
- 주소는 둘이다: `/`(방 목록), `/rooms/<service>`(방 화면). 넓은 화면은 두 칸을 함께 보이고, 720px 이하에서는 한 번에 한 칸만 보인다. 제목은 칸 밖에 화면에 안 보이는 h1 "알림" 하나, 두 칸의 제목이 h2, 날짜가 h3다. 한 칸이 숨는 폰 폭에서도 h1이 하나 남고 순서가 건너뛰지 않는다. 방 화면의 뒤로 가기 버튼은 앱 안에서 들어왔으면 `history.back()`이라 브라우저 뒤로 가기와 같고, 주소로 바로 열었으면 `/`로 바꿔 간다(`src/router.jsx`).
- 방 목록은 `GET /rooms`가 준 순서와 안 읽은 수 그대로다. 방 이름만 화면이 한글로 바꾼다(`src/lib/rooms.js`: plan 일정, invest 투자, portfolio 포트폴리오, blog 블로그, yuunnmy 노트, system 시스템). 모르는 `service`는 값 그대로 보인다.
- 방 화면은 새것이 아래다. 위에 닿거나 "이전 알림 더 보기"를 누르면 `before=<nextBefore>`로 더 읽는다. 받은 알림이 칸을 다 채우지 못했는데 `hasNext`면 이어서 읽는다. 합치는 규칙은 `src/lib/timeline.js`(`mergeNewest`, `prependOlder`)에 있다.
- 읽음: 맨 아래를 보고 있을 때(방을 처음 열었을 때 포함) 가장 새 알림 id로 `POST read`를 부른다. 위를 읽는 중에 온 알림은 맨 아래로 내려가거나 "새 알림 n개" 버튼을 눌렀을 때 읽음이 된다. 탭이 가려져 있으면 부르지 않고, 다시 보일 때 부른다. 한 번에 하나만 보내고, 보내는 중에 더 오면 끝난 뒤 한 번 더 본다. 화면의 "새 알림" 표시는 받은 `readYn` 그대로라 다음에 다시 읽을 때 사라진다.
- 탭 제목은 전체 안 읽은 수를 붙여 `(3) 알림`이다.
- 화면 읽기 프로그램에는 숨은 `role="status"` 한 칸으로 알린다(`src/useAnnouncer.js`): 새 알림(아래 "실시간 연결 붙이기"), 알림을 지웠을 때, 이전 알림을 불러오는 동안과 끝났을 때. 다시 읽기 실패 안내("새 알림을 확인하지 못했어요")는 30초마다 되풀이될 수 있어 `role="alert"`가 아니라 `tone="info"`(`role="status"`)다.

### 실시간 연결 붙이기

화면은 로그인해 있는 동안 `GET /stream`을 하나 열어 둔다(T-57l). 코드는 React를 모르는 `src/lib/sse.js`(파서), `src/lib/stream.js`(연결·다시 붙기), `src/lib/live.js`(이벤트를 화면 상태에 반영)와 이를 감싼 `src/useNotifyStream.js`다. `lib/` 셋은 fetch·타이머·시계를 바꿔 끼워 `node:test`로 시험하고, 데스크톱 앱과 대화가 그대로 쓴다.

- `fetch`로 스트림을 읽고 토큰은 `Authorization` 헤더로만 보낸다. `EventSource`와 쿼리 토큰은 쓰지 않는다.
- 이벤트: `notification`은 방 목록의 그 방 마지막 알림을 바꿔 맨 위로 올리고(없는 방은 만든다), 그 방이 열려 있으면 목록에 id 순서로 더한다. `unread`는 방별 배지와 탭 제목을 바꾼다(이벤트에 없는 방은 목록에서 빼고, 목록에 없는 방이 있으면 `GET /rooms`를 다시 읽는다). `reset`과 "붙었다"(연결될 때마다)에는 방 목록과 열린 방의 가장 새 쪽을 REST로 다시 읽는다. 붙은 뒤에 읽으므로 그 사이 알림을 놓치지 않는다. 모양이 틀리거나 모르는 이벤트는 버린다.
- 같은 알림 id가 두 번 와도 한 번만 보이고 한 번만 알린다. 목록을 읽는 중에 스트림으로 온 알림은 응답을 합친 뒤 다시 더한다(응답이 그 알림보다 옛 것일 수 있다).
- 열린 방에 새 알림이 오면: 맨 아래(80px 안)를 보고 있을 때만 따라 내려간다. 위를 읽는 중이면 자리를 지키고 아래 가운데에 "새 알림 n개" 버튼만 띄운다. 버튼을 누르거나 맨 아래에 닿으면 사라진다.
- 다시 붙기: 끊기면 1초에서 두 배씩 30초까지 늘어나는 간격으로 다시 붙고, 이벤트를 하나라도 받으면 간격이 처음으로 돌아간다. 스트림으로 받은 마지막 이벤트 id(`notification`의 id)를 `Last-Event-ID`로 보내고, 받은 적이 없으면 넣지 않는다.
- 서버가 이벤트를 주던 연결을 정상으로 닫으면(최대 연결 시간, 내려갈 때) 오류로 보이지 않고 1초 뒤 조용히 다시 붙는다. 아무 이벤트도 못 받고 닫힌 연결은 실패로 센다(붙자마자 닫는 서버를 쉼 없이 두드리지 않는다).
- 401이면 세션 갱신(`useAuthSession`의 `refresh`)을 한 번 거쳐 새 토큰으로 다시 붙고, 그래도 401이면 멈춘다. 그 밖의 4xx도 멈춘다. 408·429(연결 수 상한)·5xx·네트워크 오류는 다시 붙는다.
- 무응답 시간 제한: 75초(heartbeat 25초의 세 배, `stream.js`의 `HEARTBEAT_MS`는 서버 기본값과 맞춘다) 동안 바이트가 없으면 죽은 연결로 의심하고, 5초 더 기다려도 없으면 끊고 다시 붙는다. 숨긴 탭이나 잠들었던 PC에서는 밀린 타이머가 받아 둔 바이트보다 먼저 울릴 수 있어, 바로 끊지 않고 그 5초 동안 바이트가 읽히면 살아 있는 것으로 본다.
- 파서 버퍼 상한: 끝나지 않은 이벤트 하나가 256KiB(글자 수)를 넘으면 모은 것을 버리고 연결을 끊은 뒤 다시 붙는다.
- 로그아웃하면 바로 끊는다. 창이 숨겨져도 끊지 않는다(데스크톱 앱이 알림을 띄워야 한다).
- 연결이 살아 있거나 조용히 다시 붙는 동안은 30초 주기 다시 읽기를 멈춘다. 처음 붙는 중이거나 끊겨 있는 동안만 방 목록과 열어 둔 방의 가장 새 쪽을 30초마다, 그리고 창에 포커스가 돌아오거나 탭이 다시 보일 때 다시 읽는다(`src/useAutoRefresh.js`).
- 연결 상태는 끊겼을 때만 머리 아래 한 줄로 보인다. 다시 붙는 중이면 "실시간 연결이 끊겨 다시 연결하는 중이에요", 다시 붙기를 그만둔 뒤에는 "실시간 연결이 끊겼어요"와 "다시 연결" 버튼이다.
- 새 알림은 첫 알림이 온 뒤 2초 동안 모아 한 문장으로 알린다. 하나면 방 이름과 제목, 여럿이면 개수와 방별 개수만이다(제목을 줄줄이 읽지 않는다). 연결이 끊겨 다시 읽기로 알게 된 새 알림은 안 읽은 수가 늘었을 때 한 번 알린다.
- 스트림 파서와 다시 붙기는 invest 화면(`apps/myworld-invest-ui-web/src/dashboard/sseParser.js`, `dashboardStream.js`)과 같은 일을 한다. 두 앱이 함께 쓰도록 `@myworld/ui-common`으로 옮기는 것은 따로 한다.
- 시각: 서버는 UTC를 주고 화면이 사용자 시간대로 날짜 구분선과 시각(24시간제)을 만든다. 시간대는 화면만 알기 때문이다.
- 제목과 본문은 글자로만 그린다(`dangerouslySetInnerHTML`을 쓰지 않는다). 본문 줄바꿈은 CSS `white-space: pre-wrap`으로 보인다.
- `level`이 `important`면 "! 중요" 글자표와 굵은 테두리로 보인다. 색만으로 가르지 않는다.
- 지우기: 알림마다 "지우기" 버튼(`DELETE /notifications/{id}`). 확인 창과 되돌리기가 없다. 404는 이미 지운 것으로 본다. 지운 뒤 포커스는 다음 알림의 지우기 버튼으로 간다.

### 누르면 가는 주소

- 주소는 `service`의 화면 주소(env) + `path`다. 화면 주소는 `.env.development`·`.env.production`의 `VITE_PLAN_UI_URL`, `VITE_INVEST_UI_URL`, `VITE_PORTFOLIO_UI_URL`, `VITE_BLOG_UI_URL`, `VITE_YUUNNMY_UI_URL`, `VITE_HOME_URL`(`system`)이다. `system`은 서비스 화면이 따로 없어 홈으로 정했다.
- `path`는 화면에서도 다시 검사한다(`src/lib/link.js` `safePath`, 시험 `link.test.js`): `/`로 시작, `//`·역슬래시·제어 문자·방향 바꿈 문자 거절, 500자까지. 계약([`../notification-events.md`](../notification-events.md))의 path 규칙과 같다. DB에 직접 들어간 나쁜 값이 있어도 링크를 만들지 않는다.
- 합친 주소의 origin이 화면 주소의 origin과 다르면 링크를 만들지 않는다.
- `path`가 비었거나 검사에 걸렸거나 그 `service`의 화면 주소를 모르면 누를 수 없는 알림이다(링크 없이 글만).
- 링크는 같은 탭에서 연다. myworld 밖으로 나가는 링크는 화면에 없다.

### 화면 확인

```bash
node --test apps/myworld-notify-ui-web/src
node scripts/e2e-screens.mjs notify
```

- e2e 화면(`scripts/e2e-screens.mjs`의 `notify`): `rooms-empty`, `rooms`, `room`, `room-loading-more`, `room-new-below`(위를 읽는 중 "새 알림 1개"), `stream-reconnecting`, `stream-stopped`, `error`. 알림은 다른 서비스가 스트림에 보내야 생기므로 모두 지어낸 응답으로 찍는다. 실시간 연결도 지어낸다: 보통은 응답을 보류하고(붙는 중), 이벤트를 넣는 화면은 이벤트를 주고 닫는 연결을 이어서 쓴다(Playwright가 본문을 한 번에 주고 닫기 때문이다). 로그인은 로컬 스택의 실제 사용자다.
- 공통 헤더(`AppHeader`)의 제품 이동 메뉴에는 아직 알림이 없다(배포 spec에서 더한다).

## 받기 규칙

- 소비자 그룹 `myworld-notify`, 소비자 이름 `main`으로 `myworld:events:notification`을 읽는다. 소비자 이름은 호스트 이름이 아니라 고정이다. 파드가 새로 떠도 앞 파드가 가져가고 끝내지 못한 메시지를 이어받는다. 레플리카 둘이 같은 이름을 써서 한 메시지를 둘 다 저장하려 해도 `dedupe_key`가 한 줄만 남긴다.
- 한 주기: 먼저 가져갔지만 끝내지 못한 메시지를 처음부터 끝까지 다시 해 보고, 이어서 새 메시지를 `NOTIFY_CONSUME_INTERVAL_MS` 동안 기다린다.
- 저장에 성공했거나 이미 있는 알림(같은 `(userId, service, dedupeKey)`)이면 `XACK`와 `XDEL`을 한 트랜잭션으로 한다. 받는 곳이 이 서비스 하나뿐이라, 처리한 메시지를 지워 스트림에 제목·본문이 쌓이지 않게 한다. 평소 스트림은 비어 있다.
- DB 저장에 실패하면 ACK하지 않는다. 메시지는 스트림에 남고 다음 주기에 다시 한다. 실패한 메시지를 건너뛰고 뒤 메시지를 계속 처리하므로 한 메시지가 뒤를 막지 않는다. 다만 한 묶음(50개)이 전부 실패하면 DB가 죽은 것으로 보고 그 주기를 멈춘다(장애 동안 주기마다 한 묶음만 다시 해 본다).
- `notifyevent.Parse`가 거절한 메시지(모르는 버전 포함)는 버린다(ACK + 삭제). 로그에는 스트림 id, `eventId`, `service`, `type`, `version`, 이유만 남긴다. 검사를 통과하지 못한 값이라 60자로 잘라 남긴다. 이유에는 어느 칸이 왜 틀렸는지만 있고 값은 없다.
- ACK가 실패하면(Redis 장애) 그 메시지는 다음 주기에 한 번 더 처리되고, 이미 있는 알림이라 그대로 ACK된다.
- 소비자 그룹이 사라지면(`NOGROUP`, Redis가 비워진 경우) `go-common/withdrawal`처럼 그룹을 스트림 처음(`0`)부터 다시 만든다.
- 발행 쪽 `Relay`는 `XADD`에 `MAXLEN ~ 10000`을 붙인다. 이 서비스가 오래 멈춰 있거나 DB 장애가 길어져 스트림이 10000건을 넘으면 오래된 알림부터 잘려 영영 받지 못한다. 스트림 길이(`XLEN myworld:events:notification`)가 계속 늘면 이 서비스가 받지 못하고 있다는 뜻이다.
- 로그에 `title`과 `body`를 남기지 않는다. 시험(`consumer_test.go`)이 로그에 제목·본문이 없는지 본다.

## 탈퇴와 보관

- 탈퇴: `go-common/withdrawal`로 `myworld:events:user-withdrawn`을 소비자 그룹 `myworld-notify`로 읽어 그 사용자의 알림을 모두 지우고, 열려 있는 실시간 연결을 끊는다. 두 번 와도 결과가 같다.
- 탈퇴 처리 뒤에 그 사용자 앞으로 늦게 도착한 알림은 저장된다(탈퇴한 사용자를 기억하는 표가 없다). 아무도 읽지 못하고 보관 기간이 지나면 지워진다.
- 보관: 서비스가 뜰 때 한 번, 그 뒤 하루 한 번 `occurred_at`이 `NOTIFY_RETENTION_DAYS`(기본 90일)보다 오래된 알림을 지운다. 실패하면 로그만 남기고 다음 날 다시 한다.
- `occurred_at`이 받은 시각(`create_dt`)보다 미래면 받은 시각을 기준으로 본다(조건은 `LEAST(occurred_at, create_dt) < 기준`). 계약은 9999년까지의 `occurredAt`을 받으므로, 이렇게 하지 않으면 먼 미래 시각의 알림이 영영 지워지지 않는다(#295 verifier 메모).
- 사용자가 지운 알림과 같은 `dedupeKey`의 이벤트가 다시 오면 알림이 다시 생긴다. 지운 기록을 남기지 않기 때문이다. 다시 오는 경우는 발행 쪽 재전송뿐이라 드물다.

## 열린 과제

- smoke 단계: 게이트웨이 라우트가 생겼으니 `scripts/e2e-smoke.mjs`에 notify 단계를 더한다(`/notify/health` 200, 토큰 없이 `/api/v1/notify/rooms` 401, 두 사용자가 각자 자기 알림만 보는지). `scripts/dev-stack.sh`의 "게이트웨이 라우트는 아직 없어" 주석도 그때 고친다.
- 실시간 연결의 남은 일: 게이트웨이가 토큰 만료 시각을 헤더로 넘기면 그 시각에 맞춰 끊기(지금은 최대 수명 15분으로 대신한다), 지워진 알림을 다른 창에 알리는 이벤트, 운영에서 Traefik과 중간 프록시가 heartbeat 25초로 연결을 유지하는지 확인.
- 휴대폰 푸시.
- 대화: `internal/chat`, 테이블 `nt_chat_*`.
- 화면: 웹 화면은 있고 루트 `package.json`의 `workspaces`에 등록돼 있다(위 "웹 화면", `npm run notify:dev`). 운영 게이트웨이 CORS Origin에 `https://notify.zemnnni.com`이 아직 없어 운영에서는 API를 부르지 못한다(배포 spec). 남은 것: 데스크톱 앱(Electron)에 담기, 대화 방을 같은 목록에 더하기, 공통 헤더의 제품 이동 메뉴, 운영 배포(도메인·k8s)가 남았다.
- 운영 배포: k8s 매니페스트, DB·사용자 만들기, 이미지 빌드. Dockerfile은 있다(`docker build -f myworld-notify/Dockerfile -t myworld-notify .`, 빌드 컨텍스트는 저장소 루트).

## 게이트웨이와 배포에서 지킬 것

#295 검증에서 정한 조건이다. 라우트와 매니페스트를 만드는 PR이 지킨다.

- `/api/v1/notify/**`를 `JwtAuthorizationFilter`의 공개 경로에 넣지 않는다(`NotifyRouteTest`가 본다). 이 서비스는 게이트웨이가 넣는 사용자 헤더(`X-User-Id`)를 그대로 믿는다.
- 서비스 8087은 ClusterIP로 두어 게이트웨이만 닿게 한다. Ingress를 직접 붙이지 않는다.
- 로그인 없이 여는 것은 health(`/notify/health`) 하나뿐이다.
- 운영 게이트웨이에 `NOTIFY_SERVICE_URL`(ConfigMap `myworld-gateway-config`)과 CORS Origin `https://notify.zemnnni.com`을 더한다. 둘 다 아직 없다.
- 화면은 `title`과 `body`를 글자로만 보이고(HTML로 넣지 않는다), `path`는 `service`로 정한 도메인 뒤에만 붙인다. 서버는 받은 글자를 바꾸지 않고 그대로 돌려준다.
- 레플리카는 하나로 운영한다. 둘이면 결과는 맞지만 같은 메시지를 둘 다 처리하려 한다(소비자 이름이 같아서다. `dedupe_key`가 한 줄만 남기고, 실시간 신호도 줄을 넣은 쪽만 낸다). 실시간 연결은 레플리카 수에 기대지 않는다(Redis Pub/Sub으로 모든 파드에 간다).
- 실시간 연결은 오래 열려 있다. 게이트웨이와 ingress에 응답 시간 제한이나 응답을 모으는 설정을 notify 라우트에 걸지 않는다([auth-gateway.md](auth-gateway.md) "notify 라우트와 오래 열린 연결(SSE)"). 파드 `terminationGracePeriodSeconds`는 기본값(30초)이면 된다. 연결은 `SIGTERM` 때 바로 끝난다.
