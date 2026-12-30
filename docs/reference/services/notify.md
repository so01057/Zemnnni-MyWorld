# notify

어느 봇이든 notify 서비스를 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 이 서비스는

- 알림 서비스다. 다른 서비스가 Redis Stream에 보낸 알림 이벤트를 받아 사용자별로 저장하고, 서비스별 "방"으로 묶어 보여 준다. 이벤트 계약은 [`../notification-events.md`](../notification-events.md)이고, 이 문서와 다르면 계약 문서를 따른다.
- MyWorld 사용자 누구나 자기 알림을 본다(주인 결정 2026-12-23). 가입 절차와 멤버십 표가 없다. 로그인한 사용자(`X-User-Id`)면 되고, 늘 그 사용자 것만 읽고 바꾼다.
- 서비스: `myworld-notify/` (Go, 모듈 `github.com/so01057/Zemnnni-MyWorld/myworld-notify`). 구성은 yuunnmy와 같다: `cmd/server`, `internal/app`(라우터·백그라운드 조립), `internal/platform`(설정·DB·Redis·마이그레이션), `migrations/`(embed + goose, 버전 테이블 `nt_goose_db_version`).
- 포트 `8087`, DB `myworld_notify`(사용자 `myworld_notify`). yuunnmy(8086) 다음 빈 값이다.
- 테이블 접두: `nt_` + 기능. 기능은 `internal/<기능>/`에 둔다. 지금은 `internal/inbox`(받은 알림, `nt_notification`)뿐이고, 대화는 `internal/chat`(`nt_chat_*`)으로 나란히 붙인다. `internal/live`는 기능이 아니라 실시간 연결(SSE) 자체다. 테이블이 없고, 기능이 `live.Feed`를 구현해 자기 이벤트를 싣는다.
- 받기·저장·목록 API(T-57b), 실시간 연결(T-57h), 웹 화면(T-57g), 웹 화면의 실시간 연결(T-57l), Windows 데스크톱 앱의 뼈대(T-57q, 아래 "데스크톱 앱(Windows)")까지 있다. 휴대폰 푸시, 대화, 데스크톱 앱의 남은 일은 아래 "열린 과제", 운영에 올리는 방법은 "운영 배포"에 있다.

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
| `NOTIFY_STREAM_MAX_AGE_MS` | `900000` | 실시간 연결 하나의 최대 수명(15분). 지나면 서버가 끊고 화면이 새 토큰으로 다시 붙는다. 토큰 만료가 더 이르면 그 시각에 끊는다 |
| `NOTIFY_STREAM_LOGOUT_CHECK_MS` | `10000` | 연결된 사용자의 로그아웃 시각을 Redis에서 읽는 주기. 로그아웃한 사용자의 연결은 이 시간 안에 끊긴다 |
| `NOTIFY_STREAM_MAX_PER_USER` | `5` | 사용자 한 명이 파드 하나에 동시에 열 수 있는 실시간 연결 수 |
| `NOTIFY_SEND_DAILY_LIMIT` | `1000` | 사용자 한 명이 하루(Asia/Seoul 날짜)에 `POST /send`를 부를 수 있는 횟수(1 이상) |
| `NOTIFY_SEND_KEEP` | `1000` | `POST /send`로 만든 알림을 사용자마다 남기는 개수(1 이상). 넘으면 옛것부터 지운다 |

숫자 변수에 1 이상의 정수가 아닌 값을 넣으면 경고 로그를 남기고 기본값을 쓴다. 보관 일수 0은 첫 정리에서 모든 알림을 지우므로 받지 않는다.

## API

모두 `/api/v1/notify` 아래이고 로그인이 필요하다(`X-User-Id` 없으면 401 `COMMON401`). 응답은 `{"success": true, "data": ...}`, 실패는 problem+json이다. 시각은 UTC RFC3339다.

| 요청 | 하는 일 |
|---|---|
| `GET /rooms` | 알림이 있는 서비스마다 방 하나. `{unreadCount, rooms: [{service, unreadCount, last: {id, title, occurredAt}}]}`. 바깥 `unreadCount`는 전체 안 읽은 수. 방은 마지막 알림이 새로운 순서 |
| `GET /rooms/{service}/notifications?before=<id>&limit=<n>` | 그 방의 알림을 새것부터. `limit` 기본 30, 100보다 크면 100. `{items: [{id, service, type, title, body, path, level, occurredAt, readYn, readAt}], hasNext, nextBefore}`. 다음 쪽은 `before=<nextBefore>` |
| `POST /rooms/{service}/read` 본문 `{"upTo": "<id>"}` | 그 방에서 `upTo`까지(포함) 읽음으로 바꾼다. `{service, unreadCount}`(읽은 뒤 그 방의 안 읽은 수). 여러 번 불러도 같고, 이미 읽은 알림의 `read_at`은 바뀌지 않는다 |
| `DELETE /notifications/{id}` | 자기 알림 하나를 지운다. 남의 것이거나 없으면 똑같이 404 `COMMON404` |
| `POST /send` 본문 `{title, body?, level?, dedupeKey?}` | 부른 사용자 자신에게 알림을 보낸다. 새로 저장하면 201 `{id}`. 아래 "나에게 알림 보내기" |
| `GET /stream` | 실시간 연결(`text/event-stream`). 아래 "실시간 연결(SSE)" |

- `limit`이 1 이상의 정수가 아니거나 `before`·`upTo`·`Last-Event-ID`가 ULID가 아니면 400 `COMMON400`.
- 소문자 ULID는 대문자로 바꿔 받는다(`before`, `upTo`, 지울 `id`, `Last-Event-ID`). ULID는 대소문자를 가리지 않지만 `id` 컬럼은 바이트 순서로 비교해서, 바꾸지 않으면 소문자 id가 저장된 모든 id보다 크게 보여 `before`는 첫 쪽을 돌려주고 `upTo`는 방 전체를 읽음으로 바꾼다(#295 verifier 메모).
- 경로는 맞지만 방식이 다른 요청(예: `POST /rooms`)은 405 `COMMON405`, 없는 경로는 404 `COMMON404`다. 둘 다 problem+json이다.
- `upTo`는 찾는 값이 아니라 위치다. 남의 알림 id를 넣어도 바뀌는 것은 부른 사용자의 알림뿐이다.
- 알림이 없는 방을 물으면 빈 목록이 나온다. `service` 값이 계약의 목록에 있는지는 보지 않는다(모양만 본다).
- 게이트웨이 라우트가 있다(T-57d): `/api/v1/notify/**`와 `/notify/health`가 `NOTIFY_SERVICE_URL`(기본 `http://localhost:8087`)로 간다. 로컬은 `http://127.0.0.1:8080/api/v1/notify/rooms`에 `Authorization: Bearer <토큰>`으로 부른다. 토큰은 헤더로만 받는다. `?access_token=` 쿼리는 notify에서 통하지 않는다([auth-gateway.md](auth-gateway.md) "notify 라우트와 오래 열린 연결(SSE)").

## 나에게 알림 보내기

`POST /api/v1/notify/send`(T-159c). 부른 사용자 자신의 "시스템" 방에 알림을 넣는다. 받는 사람은 늘 `X-User-Id`의 사용자이고, 다른 사람에게 보내는 길은 없다. 코드는 `internal/inbox/send.go`(본문 검사·저장)와 `limit.go`(요청 수)다.

**토큰, 비밀번호, 인증 코드, API 키를 알림에 넣지 않는다.** 제목과 본문은 알림 DB에 암호화 없이 남는다([계약](../notification-events.md) "넣어도 되는 내용").

```bash
# <개인 API 키> 자리에 내 키를 넣는다. 주소는 지어낸 것이다
curl -X POST https://api.example.com/api/v1/notify/send \
  -H "X-Api-Key: <개인 API 키>" \
  -H "Content-Type: application/json" \
  -d '{"title": "백업이 끝났다", "body": "파일 12개", "dedupeKey": "backup:2026-12-30"}'
```

`X-Api-Key`로 부르는 길은 gateway가 키를 받기 시작한 뒤(T-159b)부터 열린다. 그 전에는 `Authorization: Bearer <토큰>`으로만 부른다.

| 칸 | 필수 | 규칙 |
|---|---|---|
| `title` | 예 | 200자까지, 공백만으로 채울 수 없음, 제어 문자 없음 |
| `body` | 아니오 | 1000자까지, 줄바꿈 가능 |
| `level` | 아니오 | `info`(기본) 또는 `important` |
| `dedupeKey` | 아니오 | 100자까지, 공백만으로 채울 수 없음, 제어 문자 없음. 같은 일을 가리키는 키 |

- 선택 칸의 `null`과 빈 문자열은 없는 것과 같다. 칸 이름은 대소문자를 가린다.
- 모르는 칸은 무시하지 않고 거절한다. `path`와 `userId`도 모르는 칸이다. 보낸 사람이 그 칸이 먹혔다고 믿지 않게 하려는 것이다.
- 저장되는 값: `service`는 `system`, `type`은 `api.message`, `path`는 빈 값, `occurredAt`은 서버 시각. `title`·`body`의 검사는 계약의 `Event.Validate`를 그대로 쓴다.
- 저장은 스트림을 거치지 않고 `inbox.Service`가 받은 알림을 저장하는 길을 바로 쓴다. 그래서 실시간 연결에 `notification`과 `unread`가 그대로 간다.
- `dedupeKey`는 앞에 `api:`를 붙여 저장한다. 서비스가 `system` 방에 보내는 알림의 키와 섞이지 않게 하려는 것이므로, 서비스는 `api:`로 시작하는 키를 쓰지 않는다. 키가 없으면 요청마다 새 값을 만든다.
- 같은 `dedupeKey`를 다시 보내면 새로 만들지 않고 200에 앞의 알림 `id`를 준다. 제목이나 본문이 달라도 앞의 것이 그대로 남는다. 앞의 알림을 지웠거나, 보관 기간이 지났거나, 아래 개수 한도로 지워졌으면 새로 만든다.
- **최근 1,000개만 남는다.** 이 API로 만든 알림(`type`이 `api.message`)이 계정마다 1,000개(`NOTIFY_SEND_KEEP`)를 넘으면 옛것부터 지워진다. 읽었는지는 보지 않는다. 서비스가 보낸 알림은 세지도 지우지도 않는다. 새 알림을 저장한 바로 뒤에 넘는 만큼만 지우고(`Repository.TrimType`), 그다음에 실시간 연결에 알리므로 함께 가는 `unread`는 지운 뒤의 수다. 지우지 못하면 로그만 남기고 다음 보내기 때 지운다.
- 보낸 쪽이 연결을 끊었을 때: DB 연결을 아직 얻지 못했으면 바로 그만두고 저장하지 않는다. 쓰기를 시작했으면 저장하고 실시간으로도 알리되, 저장과 옛 알림 지우기를 합쳐 끊은 때부터 3초(`leftGrace`)까지만 DB 연결을 쥔다. 끊지 않은 요청의 저장 한도는 10초다.
- 저장 뒤 실시간 신호를 내는 데는 저장과 따로 2초(`announceTimeout`)까지만 쓴다. 넘으면 신호를 포기하고 요청을 끝낸다. 알림은 알림함에 있다. 서비스가 보낸 알림, 읽음, 삭제도 같다.
- 읽음, 삭제, 탈퇴도 요청이 끊긴 뒤 3초(`leftGrace`)까지는 DB 쓰기를 마치고 신호를 보낸다(`Service.change`). 그 안에 끝나지 않아 오류로 돌아오면 DB에 저장됐는지 알 수 없으므로 그때도 신호를 보낸다. 신호가 한 번 더 가도 화면은 수를 다시 받을 뿐이다.

| 상태 | `code` | 까닭 |
|---|---|---|
| 400 | `COMMON400` | 본문이 틀렸다. `errors`에 `{"칸": "까닭"}`이 있다. JSON 객체가 아니거나 UTF-8이 깨졌으면 `errors`가 없다 |
| 401 | `COMMON401` | 로그인하지 않았다 |
| 413 | `COMMON413` | 본문이 16KB를 넘는다 |
| 429 | `COMMON429` | 1분에 60번을 넘었다. `Retry-After`(초)만큼 기다린다 |
| 429 | `NOTIFY001` | 하루에 1,000번을 넘었다. `Retry-After`는 다음 날 0시(Asia/Seoul)까지 남은 초다 |
| 503 | `COMMON503` | Redis를 읽지 못해 요청 수를 셀 수 없다. 저장하지 않았다 |

- 요청 수는 Redis 키로 세므로 파드가 여럿이어도 맞다. 1분은 `myworld:notify:send:{userId}`, 하루는 `myworld:notify:send-day:{userId}:{yyyymmdd}`이고 둘 다 스스로 사라진다.
- 1분 한도는 첫 요청부터 60초인 고정 창이라, 짧은 순간에는 한도의 두 배 가까이 받을 수 있다.
- 하루 한도는 1,000번(`NOTIFY_SEND_DAILY_LIMIT`)이고 Asia/Seoul 날짜로 센다. 1분 한도에 걸린 요청은 하루에 세지 않는다.
- 본문이 틀린 요청과 같은 `dedupeKey`로 다시 보낸 요청도 두 한도에 모두 한 번으로 센다. 거절된 요청은 창을 늘리지 않는다.
- Redis가 답하지 않으면 3초쯤 안에 503으로 끝난다.
- 로그에 제목과 본문을 남기지 않는다(`TestSendNeverLogsTitleOrBody`).

## 실시간 연결(SSE)

`GET /api/v1/notify/stream`. 열려 있는 화면과 데스크톱 앱이 새 알림과 안 읽은 수 변화를 바로 받는다. 코드는 `internal/live`(연결·전달)와 `internal/inbox/feed.go`(알림 이벤트)다. 대화 메시지도 뒤에 같은 연결로 보낸다(`live.Feed`를 하나 더 붙인다).

- 인증은 다른 API와 같다. `Authorization` 헤더로 온 요청만 게이트웨이가 `X-User-Id`를 채우고, 없으면 401이다. 쿼리로 토큰을 받는 길은 없다. 그래서 화면은 `EventSource`(헤더를 못 붙인다)가 아니라 `fetch`로 스트림을 읽고, 다시 붙을 때 `Last-Event-ID` 헤더를 직접 넣는다.
- 응답 헤더: `Content-Type: text/event-stream`, `Cache-Control: no-store`, `X-Accel-Buffering: no`.

| 이벤트 | `id:` | `data` | 언제 |
|---|---|---|---|
| `notification` | 알림 id | `{id, service, title, body, path, level, occurredAt}` | 새 알림이 저장됐을 때. 알림마다 하나씩 바로 보낸다 |
| `unread` | 없음 | `{unreadCount, rooms: [{service, unreadCount}]}`. 바깥은 전체, `rooms`는 알림이 있는 방 전부(서비스 이름순) | 연결 직후 한 번, 새 알림·읽음 처리·삭제 뒤. 몰리면 모아서 보낸다(아래 "모아 세기") |
| `reset` | 없음 | `{}` | 놓친 이벤트가 있을 수 있다. 화면은 방 목록과 알림 목록을 REST로 다시 읽는다 |
| 주석 줄 `: ping` | | | `NOTIFY_STREAM_HEARTBEAT_MS`마다. 이벤트가 아니다 |

- 저장한 뒤에만 보낸다. `inbox.Service.Save`가 줄을 새로 넣었을 때만 신호를 낸다. 이미 있는 알림(같은 `dedupeKey`)과 저장 실패는 보내지 않는다.
- 파드 사이 전달: Redis Pub/Sub 채널 `myworld:notify:live`. 실리는 것은 `{"k": 종류, "u": 사용자 id, "i": 알림 id}`뿐이고 제목·본문은 싣지 않는다. 신호를 받은 파드는 그 사용자의 연결이 있을 때만 DB에서 알림과 안 읽은 수를 읽어 보낸다. 같은 파드 안의 연결도 이 채널을 거쳐 받는다(길이 하나다). 그래서 레플리카가 몇 개든, 받기를 한 파드와 연결을 쥔 파드가 달라도 간다.
- 사용자별 전달(`internal/live/delivery.go`): 채널을 읽는 고루틴은 신호를 사용자별로 나눠 담기만 하고 기다리지 않는다. DB는 사용자마다 하나인 고루틴이 읽는다. 그래서 한 사용자 안의 순서는 지켜지고, 한 사용자의 느린 조회는 그 사용자만 늦춘다. 할 일이 없으면 고루틴은 곧 끝난다.
  - 전달이 동시에 쓰는 DB 연결은 파드마다 3개(`maxLoads`)까지이고, 그중 안 읽은 수를 세는 데는 2개(`maxStateLoads`)까지다. 세는 조회는 쌓인 알림이 많을수록 느려서, 여러 계정의 세기가 함께 느려도 새 알림을 읽을 자리 하나는 남긴다. pgx 풀은 적어도 4개라 API가 쓸 연결도 남는다.
  - 모아 세기: `unread`는 신호마다 세지 않는다. 첫 신호 뒤에 바로 한 번 세고, 다음 세기는 앞의 세기가 끝나고 200ms(`Options.StateEvery`) 뒤에 한 번만 한다. 마지막 신호 뒤에는 꼭 한 번 더 세므로 마지막 `unread`는 맞다. 몰리는 동안에는 `notification`이 `unread`보다 먼저 여럿 갈 수 있다.
  - 한 사용자의 신호가 512개(`maxWaiting`)를 넘게 밀리면 밀린 것을 버리고 `reset`을 보낸다.
  - 새 기능(대화)이 `live.Feed`를 구현할 때: `Events`는 신호 하나의 내용만, `State`는 지금 상태(안 읽은 수처럼 마지막 값만 뜻이 있는 것)만 돌려준다. `ID`가 없는 신호는 `State`만 부른다.
- Pub/Sub은 쌓아 두지 않는다. Redis가 잠깐 끊기면 그 사이 신호는 사라진다. 채널에 다시 붙으면(go-redis가 알아서 다시 구독한다) 그 파드의 모든 연결에 `reset`을 보낸다. 신호를 받고 DB를 읽지 못했을 때도 그 사용자에게 `reset`을 보낸다. 신호를 내지 못한 경우(저장은 됐는데 `PUBLISH` 실패)는 경고 로그만 남고, 화면은 다음에 목록을 읽을 때 본다.
- 이어 받기: `Last-Event-ID: <마지막으로 받은 notification의 id>`로 다시 붙으면 그 알림을 받은 시각의 **10초 전**(`inbox.ReplayOverlap`)부터 받은 알림을, 그 알림만 빼고 오래된 것부터 `notification`으로 다시 보내고 `unread`를 보낸다. 기준은 id 순서가 아니라 받은 시각(`create_dt`)이다. id는 `occurred_at`을 따르므로, 늦게 도착한 옛 알림은 id가 작아 id 순서로 자르면 빠진다. 10초를 겹치는 까닭: 받은 시각은 저장하기 전에 정하므로, 몰릴 때는 받은 시각이 앞선 알림이 더 늦게 저장된다. 그 사이에 끊긴 화면은 뒤의 것만 받았으므로 그 시각부터 보내면 앞선 것이 빠진다. 그래서 화면이 이미 받은 최근 10초의 알림은 다시 붙을 때마다 한 번 더 간다. 겹친 것도 아래 100건에 센다. 그 id의 알림이 그 사용자에게 없거나(지웠거나 보관 기간이 지났거나 남의 것) 보낼 알림이 100건(`inbox.ReplayLimit`)을 넘으면 다시 보내지 않고 `reset`을 보낸다.
- 화면이 지킬 것: 같은 알림이 두 번 올 수 있으니 id로 겹침을 거른다. 처음 열 때는 스트림에 먼저 붙고 나서 목록을 읽는다(반대로 하면 그 사이 알림을 놓친다). `Last-Event-ID`에는 목록에서 본 id가 아니라 스트림으로 받은 마지막 `notification`의 id를 넣고, 받은 적이 없으면 넣지 않는다. 연결이 끝나면(서버가 정상 종료로 끊는 경우 포함) 새 토큰으로 다시 붙는다.
- 연결 수명: 연결은 그 연결을 연 토큰이 살아 있는 동안만 열려 있다. 게이트웨이는 연결을 시작할 때만 토큰을 보므로, 그 뒤는 이 서비스가 게이트웨이가 넘긴 헤더로 지킨다([auth-gateway.md](auth-gateway.md) "게이트웨이가 서비스에 넘기는 헤더"). 헤더는 `go-common/authheader`의 `TokenExpiresAt`, `TokenIssuedAt`로 읽는다.
  - 만료: `X-User-Token-Exp`(초)의 시각과 `NOTIFY_STREAM_MAX_AGE_MS`(기본 15분) 중 이른 쪽에 끊는다(`reason=token-expired` 또는 `max-age`). 헤더가 없거나 읽을 수 없으면 최대 수명만 쓴다. 만료 시각이 이미 지난 값이면 첫 덩어리를 보낸 직후 끊는다.
  - 로그아웃: auth가 로그아웃(탈퇴 포함) 때 Redis 키 `auth:logout:{userId}`에 그 시각을 밀리초 유닉스 시각 숫자로 적는다(TTL은 토큰 최대 수명. Java 쪽 `AuthConstants.logoutKey`). 파드마다 `NOTIFY_STREAM_LOGOUT_CHECK_MS`(기본 10초)에 한 번, 연결된 사용자의 키를 `MGET`으로 한꺼번에 읽는다(사용자당 키 하나, 500개씩 묶음. 같은 사용자의 연결이 여럿이어도 한 번 읽는다). 연결을 연 토큰의 발급 시각이 로그아웃 시각보다 뒤가 아니면 끊는다(`reason=logged-out`). 규칙은 게이트웨이(`JwtAuthorizationFilter`)와 같다: `X-User-Token-Iat * 1000 <= 로그아웃 시각`이면 끊고, 같은 값도 끊는다. 로그아웃 뒤에 발급된 토큰으로 연 연결은 남는다.
  - 발급 시각 헤더가 없는 연결은 로그아웃과 비교하지 못해 최대 수명까지 남는다(게이트웨이도 `iat` 없는 토큰은 로그아웃으로 막지 않는다). 그런 연결만 있으면 Redis를 읽지 않는다.
  - Redis를 읽지 못하면 연결을 그대로 둔다(알림이 끊기지 않게). 그동안은 만료 시각과 최대 수명이 지킨다. 경고 로그는 첫 실패 때와 그 뒤 1분에 한 번만 남기고, 다시 읽히면 한 줄 남긴다. 값이 숫자가 아니면 게이트웨이도 그 사용자의 요청을 통과시키지 못하므로 로그아웃한 것으로 보고 끊는다.
  - 화면에는 어느 쪽이든 최대 수명 종료와 똑같이 보인다(응답이 정상으로 끝난다). 화면은 새 토큰으로 다시 붙고, 로그아웃했으면 게이트웨이에서 401을 받아 멈춘다.
- 동시 연결: 사용자당 파드 하나에 `NOTIFY_STREAM_MAX_PER_USER`(기본 5)개. 넘으면 새 연결을 429 `COMMON429`로 거절한다(오래된 연결을 밀어내지 않는다. 밀어내면 창들이 서로 끊고 다시 붙기를 되풀이한다). 상한은 파드별이라 레플리카가 N개면 최대 N배다.
- 느린 연결: 연결마다 보낼 덩어리 64개까지 쌓아 둔다. 차면 그 연결만 끊는다. 한 번 쓰기가 10초 안에 끝나지 않아도 끊는다. 둘 다 `reason=slow`다. 다른 연결은 기다리지 않는다.
- 탈퇴: 탈퇴 이벤트를 처리한 파드가 `kick` 신호를 내고, 모든 파드가 그 사용자의 연결을 끊는다. 토큰이 아직 살아 있으면 다시 붙을 수는 있다(알림은 이미 지워졌다).
- 내려갈 때: `SIGTERM`을 받으면 전달 고루틴이 모든 연결을 끝내고(`reason=shutdown`) 새 연결은 503 `COMMON503`으로 거절한다. 그래서 HTTP 서버 종료가 열린 연결을 기다리지 않는다.
- 로그: 연결 종료에 끝난 이유(`reason`)와 열려 있던 초만 남긴다. 사용자 id, 토큰의 발급·만료 시각, 제목·본문은 남기지 않는다(`TestLogsNeverCarryEventData`, `TestAnnounceFailureNeverFailsTheChange`). 시작과 종료 줄은 trace id로 잇는다. 이유는 `internal/live/hub.go`의 상수 한 곳에서 정하고, 이유마다 시험이 있다(`TestEveryEndHasItsOwnReason`).

| `reason` | 뜻 |
|---|---|
| `client-gone` | 화면이 먼저 끊었다 |
| `max-age` | 최대 수명(`NOTIFY_STREAM_MAX_AGE_MS`)이 지났다 |
| `token-expired` | 연결을 연 토큰의 만료 시각이 됐다 |
| `logged-out` | 연결을 연 토큰이 발급된 뒤에 사용자가 로그아웃했다 |
| `slow` | 화면이 받지 못해 쓰기가 밀렸다: 쌓아 둔 덩어리가 찼거나 한 번 쓰기가 기한 안에 끝나지 않았다. 읽지 않고 멈춘 연결이 여기다 |
| `kicked` | 탈퇴 |
| `shutdown` | 파드가 내려간다 |
| `write-failed` | 기한과 상관없이 쓰기가 실패했다: 상대가 이미 끊었다 |

- 지연: 받기 주기(`NOTIFY_CONSUME_INTERVAL_MS`)가 아니라 스트림 읽기가 막혀 기다리는 방식이라, 발행부터 화면까지는 보통 바로다. 받기가 실패해 쉬는 동안만 그 주기만큼 늦는다.
- 다른 창에서 알림을 지웠을 때는 `unread`만 간다. 지워진 알림을 다른 창 목록에서 빼는 이벤트는 아직 없다.
- 로컬 확인: `curl -N -H "Authorization: Bearer <토큰>" http://127.0.0.1:8080/api/v1/notify/stream`.

## 웹 화면

- 앱: `apps/myworld-notify-ui-web/` (Vite + React, `@myworld/ui-common`). dev 포트 `5181`(home 5180 다음 빈 값). 구성은 yuunnmy 화면과 같다(env, Dockerfile, manifest·sw·아이콘). 새 npm 의존성은 없다.
- 로그인만 하면 쓴다(`useAuthSession`과 ui-common `LoginRequired`: 확인 중 표시, 로그인이 끝났으면 로그인 화면으로, 확인하지 못했으면 다시 시도 안내, 로그인에서 막 돌아왔는데도 silent가 거절되면 안내에서 멈춤). 가입 절차와 정회원 확인이 없다.
- 주소는 둘이다: `/`(방 목록), `/rooms/<service>`(방 화면). 넓은 화면은 두 칸을 함께 보이고, 720px 이하에서는 한 번에 한 칸만 보인다. 제목은 칸 밖에 화면에 안 보이는 h1 "알림" 하나, 두 칸의 제목이 h2, 날짜가 h3다. 한 칸이 숨는 폰 폭에서도 h1이 하나 남고 순서가 건너뛰지 않는다. 방 화면의 뒤로 가기 버튼은 앱 안에서 들어왔으면 `history.back()`이라 브라우저 뒤로 가기와 같고, 주소로 바로 열었으면 `/`로 바꿔 간다(`src/router.jsx`).
- 방 목록은 `GET /rooms`가 준 순서와 안 읽은 수 그대로다. 방 이름만 화면이 한글로 바꾼다(`src/lib/rooms.js`: plan 일정, invest 투자, portfolio 포트폴리오, blog 블로그, yuunnmy 노트, system 시스템). 모르는 `service`는 값 그대로 보인다.
- 방 화면은 새것이 아래다. 위에 닿거나 "이전 알림 더 보기"를 누르면 `before=<nextBefore>`로 더 읽는다. 받은 알림이 칸을 다 채우지 못했는데 `hasNext`면 이어서 읽는다. 합치는 규칙은 `src/lib/timeline.js`(`mergeNewest`, `prependOlder`)에 있다.
- 읽음: 맨 아래를 보고 있을 때(방을 처음 열었을 때 포함) 목록에 아직 읽음으로 보내지 않은 안 읽은 알림이 있으면 목록의 가장 새 알림 id로 `POST read`를 부른다. 위를 읽는 중에 온 알림은 맨 아래로 내려가거나 "새 알림 n개" 버튼을 눌렀을 때 읽음이 된다. 늦게 도착한 알림(`occurredAt`이 이미 본 알림보다 이른 것)과 같은 초에 온 알림(id가 `occurredAt`의 초로 만들어져 순서가 뒤바뀔 수 있다)도 같다(T-57v). 서버는 "이 id까지"만 받지만, 가장 새 id를 다시 보내면 그보다 id가 작은 늦게 온 알림도 함께 읽음이 된다. 그래서 `src/lib/timeline.js`의 `readUpTo`는 id 크기를 보지 않고 보내지 않은 안 읽은 알림이 남았는지만 본다(보낸 것은 요청이 성공했을 때 그 목록의 안 읽은 id들 `unreadIds`로 기억한다). `countAdded`도 보던 목록에 없던 안 읽은 알림을 id 크기와 상관없이 세어, 위를 읽는 중이면 "새 알림 n개" 버튼이 뜬다. 한계: 더 읽지 않은 옛 쪽(`hasNext`)에 들어갈 만큼 오래된 늦은 알림은 목록에 더하지 않으므로 그것만으로는 읽음 요청이 나가지 않는다. 다음 읽음 요청(새 알림, 다시 맨 아래로)이 나갈 때 함께 읽음이 된다. 탭이 가려져 있으면 부르지 않고, 다시 보일 때 부른다. 한 번에 하나만 보내고, 보내는 중에 더 오면 끝난 뒤 한 번 더 본다. 읽음 요청은 1초에 한 번으로 묶는다(`src/lib/throttle.js`: 첫 요청은 바로, 그 뒤 1초 안의 것은 1초가 찼을 때 한 번). 방 목록 다시 읽기는 읽음 요청이 성공한 뒤에 하므로 함께 묶인다. 화면의 "새 알림" 표시는 받은 `readYn` 그대로라 다음에 다시 읽을 때 사라진다.
- 목록 상한: 방 화면이 들고 있는 알림은 500개(`timeline.js`의 `ROOM_LIMIT`, `capNewest`)까지다. 맨 아래를 보고 있을 때 넘으면 오래된 것부터 내리고, 커서를 남은 것 가운데 가장 오래된 id로 두어 위로 올리면 "이전 알림 더 보기"와 같은 길로 다시 받는다. 위를 읽는 중에는 내리지 않는다(보던 알림이 사라지고, 위로 올려 받은 것을 곧바로 내리면 끝없이 다시 받는다). 그동안 넘은 것은 맨 아래로 돌아왔을 때 내린다.
- 안전 상한: 위를 읽는 중에도 2,000개(`ROOM_HARD_LIMIT`, `capAround`)는 넘지 않는다. 넘으면 화면 맨 위에 보이는 알림에서 먼 쪽부터 내리고, 그 알림이 같은 자리에 있게 스크롤을 맞춘다. 보는 자리가 아래쪽 절반이면 오래된 것을 내린다(위로 올리면 다시 받는다). 위쪽 절반이면(위로 계속 올려 읽는 중) 새것을 내리고, 그 뒤 실시간으로 온 알림은 목록에 더하지 않고 "새 알림 n개"로만 센다. 맨 아래에 닿거나 그 버튼을 누르면 가장 새 쪽을 다시 읽어 잇고(한 쪽 안에서 이어지지 않으면 새 쪽부터 다시 시작한다), 읽음은 그때 보낸다. 실시간 연결이 끊겨 30초마다 다시 읽는 동안에는 새것을 내린 뒤에 온 알림 수를 세지 못한다.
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
- 무응답 시간 제한: 75초(heartbeat 25초의 세 배, `stream.js`의 `HEARTBEAT_MS`는 서버 기본값과 맞춘다) 동안 바이트가 없으면 죽은 연결로 의심하고, 5초 더 기다려도 없으면 끊고 다시 붙는다. 숨긴 탭이나 잠들었던 PC에서는 밀린 타이머가 받아 둔 바이트보다 먼저 울릴 수 있어, 바로 끊지 않고 그 5초 동안 바이트가 읽히면 살아 있는 것으로 본다. 이 제한은 응답 본문을 읽는 동안의 것이다.
- 연결 시간 제한: 붙는 요청(처음과 다시 붙기 모두)이 응답 머리를 30초(`stream.js`의 `CONNECT_TIMEOUT_MS`) 안에 받지 못하면 그 요청을 끊고 네트워크 오류와 같게 세어 늘어나는 간격의 다음 재시도로 간다(T-57v). 기다리는 동안과 끊긴 뒤에는 "다시 연결하는 중"이 보이고 30초 다시 읽기는 돈다.
- 파서 버퍼 상한: 끝나지 않은 이벤트 하나가 256KiB(글자 수)를 넘으면 모은 것을 버리고 연결을 끊은 뒤 다시 붙는다.
- 로그아웃하면 바로 끊는다. 창이 숨겨져도 끊지 않는다(데스크톱 앱이 알림을 띄워야 한다).
- 연결이 살아 있거나 조용히 다시 붙는 동안은 30초 주기 다시 읽기를 멈춘다. 처음 붙는 중이거나 끊겨 있는 동안만 방 목록과 열어 둔 방의 가장 새 쪽을 30초마다, 그리고 창에 포커스가 돌아오거나 탭이 다시 보일 때 다시 읽는다(`src/useAutoRefresh.js`).
- 연결 상태는 끊겼을 때만 머리 아래 한 줄로 보인다. 다시 붙는 중이면 "실시간 연결이 끊겨 다시 연결하는 중이에요", 다시 붙기를 그만둔 뒤에는 "실시간 연결이 끊겼어요"와 "다시 연결" 버튼이다. 버튼은 누르면 곧바로 사라지므로, 그 전에 포커스를 지금 보이는 칸의 제목(방 화면이면 방 제목, 아니면 "알림 방")으로 옮기고 "다시 연결하는 중이에요"를 알림 칸으로 한 번 알린다. 끊겨 보이던 연결이 다시 붙으면(저절로든 버튼으로든) 같은 칸에 "다시 연결됐어요."를 한 번 알린다(`stream.js`의 `trackReconnect`). 처음 붙은 것과 서버가 정상으로 닫아 조용히 다시 붙은 것은 알리지 않는다.
- 새 알림은 첫 알림이 온 뒤 2초 동안 모아 한 문장으로 알린다. 하나면 방 이름과 제목, 여럿이면 개수와 방별 개수만이다(제목을 줄줄이 읽지 않는다). 연결이 끊겨 다시 읽기로 알게 된 새 알림은 안 읽은 수가 늘었을 때 한 번 알린다.
- 스트림 파서와 다시 붙기는 invest 화면(`apps/myworld-invest-ui-web/src/dashboard/sseParser.js`, `dashboardStream.js`)과 같은 일을 한다. 두 앱이 함께 쓰도록 `@myworld/ui-common`으로 옮기는 것은 따로 한다.
- 시각: 서버는 UTC를 주고 화면이 사용자 시간대로 날짜 구분선과 시각(24시간제)을 만든다. 시간대는 화면만 알기 때문이다.
- 제목과 본문은 글자로만 그린다(`dangerouslySetInnerHTML`을 쓰지 않는다). 본문 줄바꿈은 CSS `white-space: pre-wrap`으로 보인다.
- `level`이 `important`면 "! 중요" 글자표와 굵은 테두리로 보인다. 색만으로 가르지 않는다.
- 지우기: 알림마다 "지우기" 버튼(`DELETE /notifications/{id}`). 확인 창과 되돌리기가 없다. 404는 이미 지운 것으로 본다. 지운 뒤 포커스는 다음 알림의 지우기 버튼으로 간다.

### Windows 앱 받기

더보기(⋯) 메뉴의 테마 고르기 아래에 "Windows 앱 받기" 링크가 있다(T-57u, `src/components/WindowsAppLink.jsx`). 주소는 `src/lib/windowsApp.js`의 `WINDOWS_APP_URL` 하나이고, 아래 "데스크톱 앱 릴리스"의 고정 파일 이름이다. Windows 브라우저에서만 보인다. 휴대폰·맥·리눅스와 앱 창 안(user agent에 `Electron/`)에서는 보이지 않는다. 앱은 내려받기를 막으므로 창 안에 보이면 눌러도 아무 일이 없다. CI의 화면 장면은 Linux user agent라 이 링크가 찍히지 않는다.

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
- 공통 헤더(`AppHeader`)의 제품 이동 메뉴에 "알림"(`https://notify.zemnnni.com`)이 있다(T-57i). 메뉴 목록은 `apps/myworld-ui-common/src/Header.jsx`의 `SERVICES`다.

## 데스크톱 앱(Windows)

`apps/myworld-notify-desktop/`(Electron, T-57q). Windows에서 "myworld 알림"을 켜면 알림 화면이 앱 창에 뜨고, 창을 닫아도 트레이에 남아 안 읽은 수를 작업 표시줄 배지와 Windows 토스트로 알린다.

### 하는 일과 안 하는 일

- 화면 코드를 담지 않는다. 알림 화면 주소(기본 `https://notify.zemnnni.com`)를 창에 띄울 뿐이라, 화면이 바뀌어도 앱을 다시 내지 않는다. 설정 값은 이 주소 하나고 환경 변수 `MYWORLD_NOTIFY_URL`로 바꾼다. https 주소나 이 PC(`localhost`, `127.0.0.1`)의 http 주소만 받고, 그 밖의 값은 버리고 기본 주소를 쓴다(`src/lib/config.js`).
- 로그인은 창 안에서 웹과 같은 SSO 흐름이다. 앱에는 토큰·쿠키를 읽거나 저장하는 코드가 없고, Electron 세션 저장소(`%APPDATA%\myworld-notify-desktop`)가 쿠키를 지닌다.
- 닫기(X)는 끄지 않고 트레이로 숨긴다. 트레이 아이콘을 누르면 창이 뜨고, 메뉴는 "열기", "Windows 시작 때 자동 실행"(체크, 기본 켬), "끝내기"다.
- 창을 처음 닫을 때 한 번만 "myworld 알림은 트레이에서 계속 실행돼요" 토스트를 띄운다. Windows가 토스트를 띄웠을 때 `settings.json`에 `trayNoticeShown`을 적고, 그 뒤로는 띄우지 않는다.
- 한 번에 하나만 실행한다. 두 번째 실행은 있던 창을 앞으로 가져오고 끝난다.
- 창 크기·위치를 기억한다(`window-state.json`). 사용자가 옮기거나 크기를 바꿨을 때만 저장한다. 기억한 위치의 제목 줄이 지금 어느 모니터에도 없으면 가운데에 띄운다(`src/lib/window-state.js`). 최대화는 창을 처음 보일 때 한다. `maximize()`가 숨긴 창을 보이게 해서, `--hidden`으로 켰을 때 창이 뜨지 않게 하려는 것이다.
- 자동 실행은 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`의 `com.zemnnni.myworld.notify` 값이고 `--hidden`을 붙여 등록한다. 그렇게 뜨면 창 없이 트레이에만 있다. 앱이 스스로 등록하는 것은 처음 켰을 때 한 번뿐이고(`settings.json`에 `autoStart`를 적는다), 그 뒤로 Windows(작업 관리자, 설정)에서 끄거나 지운 것은 다시 켜지 않는다(`src/lib/auto-start.js`). 트레이 메뉴는 열 때마다 새로 만들어, 체크가 Windows에 있는 실제 상태를 보인다. 메뉴에서 켜면 Windows에서 꺼 둔 것도 켜지고, 끄면 값이 지워진다. 패키징한 앱에서만 등록한다(개발 실행은 `electron.exe`가 등록되므로 메뉴를 막아 둔다).
- 화면을 못 불렀을 때(연결 실패, 30초 동안 응답 없음, 4xx·5xx 응답, 화면 프로세스가 죽음)는 빈 창이나 서버가 보낸 글 대신 앱에 든 안내 페이지(`src/offline/`)를 보인다. "다시 시도"를 누르거나 30초가 지나면 다시 부른다. Windows 시작 직후 네트워크가 늦게 붙어도 스스로 뜬다. 30초 제한은 로그인 화면을 부를 때도 같고, 화면이 뜨면 풀린다. 한 번 뜬 뒤에는 화면의 서비스 워커가 오프라인 껍데기를 주므로, 이 안내 페이지는 주로 첫 실행에서 보인다.
- 앱이 알림 화면과 로그인 화면을 부를 때는 `Cache-Control: no-cache`를 붙여 저장된 응답을 쓰지 않는다(`src/main.js`의 `loadPage`). Chromium은 410과 301을 저장해 두고 다시 묻지 않아서, 없으면 서버가 정상으로 돌아와도 안내에 갇힌다. 화면의 서비스 워커가 다시 보내는 요청에도 이 헤더가 남는다. 세션 캐시와 쿠키는 지우지 않으므로 로그인은 그대로다.
- 401 응답은 안내가 아니라 로그인 화면으로 보낸다. 로그인 화면을 다녀와서도 401이면 끝없이 오가지 않게 안내에서 멈추고, "다시 시도"를 누르면 다시 로그인으로 보낸다. 소셜 로그인 제공자(카카오, 구글)의 4xx는 그 화면이 까닭을 직접 말하므로 그대로 둔다(`src/lib/load-policy.js`).
- 안내 페이지의 "다시 시도"는 누르면 "다시 시도하는 중…"으로 바뀌고 또 눌리지 않는다. 또 실패하면 "아직 연결되지 않았어요(시각)" 한 줄이 나오고 화면 읽기 프로그램에 읽힌다. 안내 페이지의 스크립트는 `offline.js` 하나고 Node·IPC가 없다: `myworld-notify://retry`로 가면 main이 그 이동을 가로채 알림 화면을 다시 부르고, 또 실패한 시각은 안내 페이지 주소의 쿼리로 준다. 단추에 초점이 있는지는 안내 페이지가 자기 주소 끝에 `#retry`로 적는다. 30초마다 저절로 다시 불렀다가 실패하면 있던 초점만 돌려주고, 줄을 소리로 다시 알리지 않으며, 창을 앞으로 가져오지 않는다.
- 안내 페이지의 색은 공통 UI의 디자인 토큰(`themeTokens.css`)을 옮겨 적은 것이다. 토큰이 바뀌면 `src/offline/offline.test.js`가 실패하므로 `offline.css`를 같이 고친다.
- 안 하는 것: 코드 서명, 자동 업데이트, 내려받기 페이지, 알림 내용이 든 토스트(T-57r), macOS·Linux 빌드.

### 안 읽은 수: 배지와 토스트

- 화면이 문서 제목에 넣는 안 읽은 수(`(3) 알림`, 위 "웹 화면")를 읽는다. `src/lib/title-watch.js`가 문서의 `document.title`이 바뀌는 것을 직접 지켜본다(화면의 스크립트와 섞이지 않는 isolated world의 `MutationObserver`). 화면과 앱 사이에 다른 통로(preload, IPC)는 없다.
- Electron의 `page-title-updated`는 쓰지 않는다. 그 제목은 문서가 아니라 히스토리 항목의 것이다. 방에서 `history.back()`으로 돌아오면 `document.title`은 그대로인데 앞 항목의 옛 제목이 오고, 그 뒤 새 제목이 옛 제목과 같으면 이벤트가 오지 않아 토스트를 놓친다. `title-watch.test.js`가 이 순서를 지킨다. 창 제목도 같은 까닭으로 앱이 직접 넣는다.
- 읽는 함수는 `src/lib/unread.js`의 `parseUnreadTitle`이다. `알림`은 0, `(n) 알림`은 n, 그 밖은 null이다. null이면(로그인 화면, 안내 페이지, 형식이 바뀐 제목) 배지를 지운다. 틀린 수를 보이지 않기 위해서다. 창이 알림 화면 출처가 아닌 곳에 있을 때의 제목도 null로 본다.
- 제목 형식은 화면과 앱이 따로 갖고 있다. 앱의 테스트가 화면의 `documentTitle`을 불러 `parseUnreadTitle`로 되읽으므로, 화면에서 형식을 바꾸면 `npm run verify`의 desktop 단계가 실패한다. 그때 `unread.js`를 같이 고친다.
- 작업 표시줄 겹침 아이콘은 1~99는 숫자, 100 이상은 `+` 하나, 0이면 없다. 겹침 아이콘은 16px라 `99+` 세 글자는 읽히지 않는다. 모니터 배율에 맞는 크기로 그려 Windows가 줄이며 흐려지지 않게 한다. 툴팁과 화면 읽기 프로그램에 주는 글은 100 이상도 `99+`다. 트레이 툴팁은 `myworld 알림 · 안 읽은 알림 3개`고, 안 읽은 알림이 있으면 트레이 아이콘에 빨간 점이 붙는다. 겹침 아이콘은 창이 보일 때만 붙으므로(숨긴 창은 작업 표시줄에 없다) 숨겨져 있는 동안은 트레이가 알린다.
- 토스트 "새 알림 n개"(n은 늘어난 수)는 안 읽은 수가 늘었고 창이 보이지 않거나 포커스가 없을 때 띄운다(`src/lib/toast.js`의 `toastCount`). 누르면 창이 앞으로 온다. 새 토스트를 띄울 때 앞의 것은 닫는다. 알림 제목·본문은 넣지 않는다.
- 토스트를 띄우지 않는 때: 앞의 수를 모를 때(앱 시작 직후, 로그인 화면에서 돌아온 직후)와 화면이 뜬 지 10초(`SETTLE_MS`)가 안 됐을 때. 화면은 처음에 `알림`(0)을 보였다가 서버에서 받은 수로 바꾸는데 제목만으로는 "아직 모름"과 0을 가를 수 없어서 시간으로 가른다. 한계: 화면이 뜨고 10초가 넘어서야 첫 수가 오면(느린 네트워크) 이미 있던 알림 수로 토스트가 한 번 뜬다. 화면이 앱에 직접 알려 주게 되면(T-57r) 없앤다.
- Windows가 방해 금지 상태면 토스트는 배너 없이 알림 센터로만 간다.
- 아이콘과 배지 그림은 저장소에 파일로 두지 않고 `src/lib/icon.js`가 실행 때 그려 PNG로 만든다(설치 파일 아이콘은 `scripts/make-icon.mjs`가 `build/icon.png`로).

### 보안 설정

Electron security checklist를 따른다. 원격 화면에는 Node와 IPC를 주지 않는다.

- 창: `contextIsolation: true`, `sandbox: true`, `nodeIntegration: false`, `webviewTag: false`, preload 없음, `webSecurity`는 기본값(켬). 창 안의 화면에서 `require`, `process`, `module`이 모두 없다.
- 창 안에서 갈 수 있는 주소는 허용 목록뿐이다(`src/lib/navigation.js`의 `isAllowedInApp`): https의 `zemnnni.com`과 `*.zemnnni.com`, 소셜 로그인이 거치는 `kauth.kakao.com`, `accounts.kakao.com`, `accounts.google.com`. 계정 정보가 든 주소(`https://zemnnni.com@다른곳`)는 받지 않는다. 로그인 제공자를 더하면 이 목록에 더한다. `MYWORLD_NOTIFY_URL`이 이 PC의 주소일 때만 loopback의 http(로컬 로그인 화면·게이트웨이)도 된다.
- 그 밖의 주소로 가는 이동(`will-navigate`, `will-redirect`)은 막고, 새 창(`window.open`, `target="_blank"`)은 만들지 않는다. 둘 다 http·https일 때만 기본 브라우저로 넘긴다(`externalTarget`). `file:`, `javascript:`, 다른 앱을 여는 주소는 버린다.
- 권한 요청은 알림 화면 출처가 요청한 `notifications`만 허용하고 나머지(위치, 카메라, 마이크, 클립보드 등)는 거절한다. 내려받기는 받지 않는다. `<webview>`는 붙지 않는다.
- 개발자 도구는 패키징한 앱에서 꺼져 있다. 환경 변수 `MYWORLD_NOTIFY_DEVTOOLS=1`로 켜면 F12로 연다(개발 실행은 늘 켜져 있다).
- Electron 배포 설정(fuse)을 조였다(`package.json`의 `electronFuses`). 그래서 패키징한 앱에는 `--inspect`가 붙지 않는다. main 프로세스를 들여다보는 시험은 패키징하지 않은 앱(`npm start`)으로 한다.
- 앱에 비밀값·API 키가 없다. 설치 파일에 서명이 없어 Windows SmartScreen이 경고한다.

### 개발 실행과 빌드

이 앱은 루트 `package.json`의 `workspaces`에 넣지 않았다. 자기 `package-lock.json`으로 따로 설치한다. 넣으면 Electron과 electron-builder의 의존성(283개, 약 98MB)이 루트 lockfile에 들어가 화면 앱 Dockerfile 9개와 CI의 `npm ci`가 모두 그만큼 더 받는다. lint `web-workspace-registered`는 Vite 앱만 보므로 걸리지 않는다. Electron 바이너리 자체는 Electron 42부터 `npm ci` 때 받지 않고(postinstall이 없다) 처음 실행할 때 받는다.

```bash
cd apps/myworld-notify-desktop
npm ci
MYWORLD_NOTIFY_URL=http://localhost:5181 npm start   # 로컬 알림 화면(npm run notify:dev)을 띄운다
npm test                                             # 순수 함수 테스트(node:test)
npm run dist                                         # dist/MyWorld-Notify-Setup-<버전>.exe (NSIS, Windows x64)와 dist/win-unpacked/
```

- `npm start`는 Node 22.12 이상에서 된다(npm의 `electron` 45 패키지가 요구한다. Node 20.14에서는 바이너리를 받는 단계에서 실패한다). `npm test`와 `npm run dist`는 Node 20에서 된다. Node 20에서는 `npm run dist`가 만든 `dist/win-unpacked/myworld 알림.exe`를 `MYWORLD_NOTIFY_URL`과 함께 실행해 로컬 화면을 본다.
- 개발 실행은 설정·쿠키·실행 잠금을 `%APPDATA%\myworld-notify-desktop-dev`에 따로 둔다. 설치한 앱과 같이 띄울 수 있다.
- 산출물(`dist/`, `build/`)은 커밋하지 않는다. 설치 파일은 약 120MB다.
- 이 앱만 바뀌면 `npm run verify`는 lint와 desktop 단계(앱 폴더의 lockfile로 `npm ci`, 이어서 `npm test`)만 돌고, 화면 앱 빌드와 `verify:e2e`는 돌지 않는다(`scripts/verify-scope.mjs`). 알림 화면(`apps/myworld-notify-ui-web`)이나 웹 전부가 골라질 때도 desktop 단계가 돈다. 이 앱의 시험이 화면의 제목 형식과 공통 UI의 색 토큰을 읽기 때문이다. Electron을 띄우지 않는 시험이라 Node 20에서도 되고, 설치 스크립트는 돌리지 않는다.
- 시험으로 켠 앱은 트레이의 "끝내기"로 끈다. 패키징한 앱(설치한 것이든 `win-unpacked`의 실행 파일이든)을 한 번 켜면 자동 실행이 등록되고, 토스트를 처음 띄울 때 시작 메뉴에 "myworld 알림" 바로 가기가 생긴다. 시험 뒤에는 Run 값, 바로 가기(`%APPDATA%\Microsoft\Windows\Start Menu\Programs\myworld 알림.lnk`), `%APPDATA%\myworld-notify-desktop`을 지운다.

### 제거

- `installer/installer.nsh`가 electron-builder의 제거 스크립트에 끼어, 자동 실행 등록(Run 값과 작업 관리자가 적은 켬·끔)과 `%APPDATA%\myworld-notify-desktop`(로그인 정보, 창 위치, 설정)을 지운다. 제거 확인 창에 "로그인 정보도 지워집니다"가 나온다.
- 새 버전이나 같은 버전을 덮어 설치하면 옛 제거 프로그램이 먼저 돌지만(`--updated`, `/KEEP_APP_DATA`), 그때는 아무것도 지우지 않는다.
- 지우는 폴더는 그 하나다. `%APPDATA%` 경로가 드라이브 경로 꼴이 아니거나 폴더가 링크(junction)면 지우지 않는다. 제거할 때 링크를 따라가지 않는다. 제거할 때 이름이 특이한 항목은 건너뛴다. 건너뛴 것이 있어도 제거는 끝까지 되고, 그 항목과 그것이 든 폴더는 남는다. electron-builder의 `deleteAppDataOnUninstall`은 설치 폴더 이름과 `productName`의 폴더까지 지우므로 쓰지 않는다.
- `%LOCALAPPDATA%\myworld-notify-desktop-updater`(설치 파일 사본, 로그인 정보 없음)는 남는다.

### 한계와 남은 일

- 서명이 없다. 자동 업데이트가 없어 새 버전은 설치 파일을 다시 받아 깐다.
- 토스트에 알림 내용이 없다(개수만). 화면이 받은 알림을 앱에 넘겨 내용을 보이는 것은 T-57r이다.
- 구글 로그인은 앱 안에 든 브라우저(Electron)를 막을 수 있다. 실제 계정으로는 확인하지 않았다. 막히면 기본 브라우저로 로그인해 돌아오는 흐름이 따로 필요하다.
- 창이 숨겨져 있어도 화면의 실시간 연결은 끊기지 않는다(위 "실시간 연결 붙이기").

## 데스크톱 앱 릴리스

태그 `notify-desktop-v<버전>`을 올리면 GitHub Actions(`.github/workflows/notify-desktop-release.yml`, T-57s)가 Windows 설치 파일을 빌드해 그 태그의 GitHub 릴리스에 올린다. 태그 push에서만 돌고, PR과 브랜치 push에서는 돌지 않는다. 첫 릴리스는 `notify-desktop-v0.1.0`(2026-12-26)이다.

| 올라가는 파일 | 쓰임 |
|---|---|
| `MyWorld-Notify-Setup.exe` | 사람이 받는 설치 파일. 이름에 버전이 없어 `https://github.com/so01057/Zemnnni-MyWorld/releases/latest/download/MyWorld-Notify-Setup.exe`가 늘 최신을 받는다. 이름을 바꾸면 이 주소가 깨진다 |
| `MyWorld-Notify-Setup-<버전>.exe` | 내용이 같은 파일. `latest.yml`이 가리킨다 |
| `MyWorld-Notify-Setup-<버전>.exe.blockmap`, `latest.yml` | 자동 업데이트(electron-updater)가 읽는 파일. 앱에는 아직 자동 업데이트가 없다(T-57t) |

### 릴리스 절차

1. `apps/myworld-notify-desktop`에서 `npm version <버전> --no-git-tag-version`으로 `package.json`과 `package-lock.json`의 버전을 올린다. 버전은 `X.Y.Z`만 쓴다(`1.0.0-beta`처럼 쓰면 `latest.yml`이 생기지 않아 워크플로가 거절한다).
2. PR로 main에 머지한다.
3. 머지된 main 커밋에 태그를 달아 올린다. 태그는 myworld-ops가 올린다.

   ```bash
   git fetch origin
   git tag notify-desktop-v<버전> origin/main
   git push origin notify-desktop-v<버전>
   ```

4. 워크플로가 통과했는지 본다: `gh run list --workflow notify-desktop-release.yml`. 릴리스에 위 네 파일이 있는지 본다: `gh release view notify-desktop-v<버전>`.
5. 위 `latest` 주소로 설치 파일을 받아 설치하고, 켜지는지와 제거되는지 확인한다.

- 태그의 버전이 `package.json`과 다르거나, 태그가 가리키는 커밋이 main에 없으면 빌드 전에 실패한다. 잘못 올린 태그는 지우고(`git push origin --delete <태그>`) 고친 뒤 다시 올린다.
- 이미 공개한 버전은 덮어쓰지 않는다. 같은 태그의 릴리스가 있으면 워크플로가 실패한다. 고칠 것이 있으면 버전을 올려 새로 낸다.
- 태그는 늘 버전을 올려서만 단다. 저장소 설정의 immutable releases를 2026-12-26에 켰다. 공개한 릴리스의 파일과 태그를 바꾸지 못한다. 공개한 버전의 태그를 지우거나 옮겨 다시 쓰지 않는다.

### 권한과 한계

- 설치 파일을 만드는 `build` job은 읽기 권한만 갖는다. 저장소와 npm 패키지의 코드를 돌리기 때문이다. 쓰기 권한(`contents: write`)은 만든 파일을 릴리스에 올리기만 하는 `release` job에만 있고, 그 job은 checkout도 npm도 하지 않는다. 비밀값은 `GITHUB_TOKEN`뿐이다.
- 태그 push는 그 태그가 가리키는 커밋에 든 워크플로로 돈다. 저장소에 쓸 수 있는 사람이 워크플로를 고친 커밋에 태그를 달면 위 확인을 비켜 갈 수 있다. 포크에서는 이 저장소에 태그를 올릴 수 없다. 더 막으려면 저장소 설정의 태그 규칙으로 `notify-desktop-v*`를 만들 수 있는 사람을 좁힌다.
- 이 저장소에서 GitHub 릴리스를 만드는 것은 이 앱뿐이다. `releases/latest`는 저장소 전체에서 하나라, 다른 것의 릴리스가 생겨 최신이 되면 위 `latest` 주소와 자동 업데이트가 깨진다. 다른 릴리스를 만들어야 하면 `gh release create --latest=false`로 만든다.
- 코드 서명이 없다. 처음 실행할 때 Windows SmartScreen이 경고하고, "추가 정보" → "실행"을 눌러야 설치된다. 릴리스 글에 설치 파일의 SHA-256이 있다.
- `npm run dist`는 `--publish never`라 로컬이나 CI에서 돌려도 아무것도 올리지 않는다. `package.json`의 `publish`는 `latest.yml`과 앱 안의 `app-update.yml`을 만들기 위한 값이다.

## 알림 캐릭터 시제품

`apps/myworld-notify-pet/`(Rust, T-57aa). 작업 표시줄 위를 걸어 다니다 알림이 오면 말풍선으로 알리는 Windows 앱의 시제품이다. 주인이 캐릭터와 움직임을 고르는 데 쓴다. 로그인과 네트워크가 없고 알림은 지어낸 것이다. 위 Electron 앱을 바꾸지 않는다.

- 받기: PR의 `notify-pet` 워크플로 실행에서 artifact `myworld-notify-pet`을 받는다. 설치하지 않고 실행 파일 하나를 켠다. 끝낼 때는 캐릭터를 오른쪽 단추로 눌러 "끝내기"를 고른다.
- 남기는 것은 `%APPDATA%\myworld-notify-pet\settings.txt`(고른 캐릭터, 모니터, 자리) 하나다. 자동 실행을 등록하지 않고 레지스트리에 쓰지 않는다.
- 캐릭터의 발은 늘 작업 표시줄을 향한다. 작업 표시줄이 왼쪽·오른쪽이면 옆으로, 위면 거꾸로 걷는다. 모니터가 여럿이면 끌어다 놓거나 메뉴에서 고른다.
- 어느 모니터든 전체 화면 창이 보이면 숨는다. 숨은 동안 온 알림은 말풍선 없이 숫자로만 남는다.
- 알림을 주는 곳은 `src/notice.rs`의 `NoticeSource` 하나다. 진짜 앱은 이것을 새로 만들어 `src/win/mod.rs`의 `FakeSource` 자리에 넣는다.
- 그림은 `src/art.rs`가 도형으로 그린다. 그림 파일이 없어 배율마다 새로 그린다. 창은 투명한 창(`UpdateLayeredWindow`)이라 그림이 없는 곳은 뒤 창이 눌린다.
- 빌드와 시험은 GitHub의 windows runner가 한다(`.github/workflows/notify-pet.yml`). `ci/smoke.ps1`은 마우스와 Windows 설정을 바꾸므로 사람이 쓰는 PC에서 돌리지 않는다.
- 이 폴더만 바뀌면 `npm run verify`와 CI의 `verify`는 lint만 돈다(`scripts/verify-scope.mjs`). `notify-pet` 워크플로는 필수 check가 아니므로 머지하기 전에 그 결과를 따로 본다.
- 한계: 목록과 말풍선은 직접 그린 것이라 화면 읽기 프로그램이 읽지 못한다. 서명이 없어 SmartScreen이 경고한다.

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

- smoke: `scripts/e2e-smoke.mjs`가 `/notify/health` 200, 토큰 없이 `/api/v1/notify/rooms` 401, `?access_token=`만으로 401, 로그인한 새 사용자의 빈 방 목록을 보고(T-57i), 나에게 알림 보내기로 시스템 방에 알림이 하나 생기는 것을 본다(T-159c). 두 사용자가 각자 자기 알림만 보는지는 스모크에 없다. 그 확인은 `TestIntegration`이 한다.
- 실시간 연결의 남은 일: 지워진 알림을 다른 창에 알리는 이벤트, 운영에서 Traefik과 중간 프록시가 heartbeat 25초로 연결을 유지하는지 확인.
- 휴대폰 푸시.
- 대화: `internal/chat`, 테이블 `nt_chat_*`.
- 화면: 남은 것은 대화 방을 같은 목록에 더하기다.
- 데스크톱 앱: 뼈대는 있다(T-57q). 남은 것은 알림 내용이 든 토스트(T-57r), 코드 서명, 자동 업데이트, 구글 로그인이 앱 안에서 되는지 확인이다. 공통 헤더의 제품 이동 메뉴에는 "알림"이 있다(T-57i, `apps/myworld-ui-common/src/Header.jsx`의 `SERVICES`).
- 운영 반영: 매니페스트와 절차는 저장소에 있다(아래 "운영 배포"). 운영에 실제로 올리는 일은 ops의 배포 워커가 그 절차대로 한다.
- 홈 포털의 서비스 목록(`/api/v1/portal/services`, auth DB)에는 알림이 auth 마이그레이션 V6 시드로 들어간다(T-57p). 이름·설명 같은 글은 관리자 화면의 서비스 탭에서 고칠 수 있다. [auth-gateway.md](auth-gateway.md) "포털 서비스 목록"을 본다.

## 운영 배포

저장소에 있는 것(T-57i)과, 그것을 운영에 올리는 순서다. 값(비밀번호, 사용자 ID)은 어디에도 적지 않는다.

| 무엇 | 어디 |
|---|---|
| 백엔드 Deployment·Service | `k8s/30-notify-backend.yaml`. ClusterIP `myworld-notify-service:8087`만 연다(NodePort·Ingress 없음). `runAsNonRoot`, 루트 파일시스템 읽기 전용(파일을 쓰지 않아 볼륨이 없다), probe `/health`, 레플리카 1(소비자 이름이 고정이고 실시간 연결의 사용자당 상한이 파드별이라 하나로 둔다. 아래 "게이트웨이와 배포에서 지킬 것"), 실시간 연결 설정은 기본값이라 매니페스트에 없다(`NOTIFY_STREAM_MAX_AGE_MS` 15분, `NOTIFY_STREAM_MAX_PER_USER` 5, heartbeat 25초), requests 32Mi/20m, limits 128Mi/200m(blog 백엔드와 같은 값) |
| 화면 Deployment·Service | `k8s/31-notify-ui.yaml` (`myworld-notify-ui-service:80`), 이미지 `myworld-notify-ui-web` |
| 도메인 | `k8s/33-notify-ingress.yaml`: Ingress `myworld-ingress-notify`, `notify.zemnnni.com` → 화면, TLS 시크릿 `tls-notify-zemnnni`(cert-manager, HTTP-01). 다른 도메인의 `k8s/10-ingress-prod.yaml`에는 넣지 않았다. 백엔드는 어떤 ingress에도 없다 |
| 설정 | ConfigMap `myworld-notify-config`: `DB_URL`(`myworld_notify`), `REDIS_HOST`, `REDIS_PORT` |
| DB 계정 | 시크릿 `myworld-notify-db-secret`: `DB_USERNAME`, `DB_PASSWORD`. 없으면 파드가 뜨지 않는다 |
| Redis 비밀번호 | 기존 시크릿 `myworld-redis-secret`의 `REDIS_PASSWORD`. 새로 만들지 않는다 |
| 게이트웨이 | ConfigMap `myworld-gateway-config`의 `NOTIFY_SERVICE_URL`(`http://myworld-notify-service:8087`)을 `k8s/03-gateway.yaml`이 읽는다. CORS Origin `https://notify.zemnnni.com`은 ConfigMap이 아니라 이미지 안 `application.yml` 기본값이라, 게이트웨이 이미지를 새로 넣어야 반영된다 |
| yuunnmy 알림 스위치 | `k8s/32-yuunnmy-redis.yaml`: ConfigMap `myworld-yuunnmy-redis-config`(`YUUNNMY_NOTIFY_ENABLED=Y`, `REDIS_HOST`, `REDIS_PORT`). `k8s/28-yuunnmy-backend.yaml`이 optional로 읽는다 |
| 배포 스크립트 | `k8s/deploy.sh`: 이미지 `myworld-notify`, `myworld-notify-ui-web`과 `30`·`31`·`33` 적용. `32`(yuunnmy 스위치)는 `--enable-yuunnmy-notify`를 줄 때만 맨 끝에 적용한다(아래 "`deploy.sh`의 적용 순서") |

### 나눠서 켜는 것 두 가지

- **yuunnmy 알림과 Redis 연결은 `deploy.sh --apply`만으로는 켜지지 않는다.** `28-yuunnmy-backend.yaml`은 `YUUNNMY_NOTIFY_ENABLED`·`REDIS_HOST`·`REDIS_PORT`를 ConfigMap `myworld-yuunnmy-redis-config`에서 optional로 읽고, 그 ConfigMap은 `32-yuunnmy-redis.yaml`에만 있다. `deploy.sh`는 `--enable-yuunnmy-notify`를 줄 때만 그 파일을 적용한다. ConfigMap이 없으면 세 값이 비어 yuunnmy는 지금처럼 뜬다(알림 꺼짐, 탈퇴 소비자 안 돎). 이렇게 한 까닭: yuunnmy에 Redis를 붙이는 순간 초안 알림 발행과 탈퇴 정리(되돌릴 수 없다)가 함께 시작되는데, 둘 다 운영에서 확인을 마친 뒤에만 시작돼야 한다. 순서를 문서의 약속에만 두면 누군가 `deploy.sh --apply`를 돌릴 때 한꺼번에 켜진다.
- **`32`를 apply하는 순간 켠 것으로 본다.** env는 컨테이너를 만들 때마다 읽힌다. `32`를 apply한 뒤 `rollout restart` 전이라도 yuunnmy 컨테이너가 죽었다 살아나면(OOM, probe 실패, 노드 재시작) 그때 켜진다. 그래서 모든 사전 확인(탈퇴 스트림 `XLEN`, 겹침, DB 백업)은 `32` apply 전에 끝내고, apply 뒤에는 바로 `rollout restart`한다. 끌 때도 같다: ConfigMap을 지워도 돌고 있는 컨테이너는 계속 켜져 있고, `rollout restart`가 끝나야 꺼진다.
- **notify 도메인의 ingress는 따로 둔 파일에 있다.** `notify.zemnnni.com`과 `tls-notify-zemnnni`는 `10-ingress-prod.yaml`이 아니라 `33-notify-ingress.yaml`(Ingress `myworld-ingress-notify`)에 있다. 인증서를 HTTP-01로 받으므로 DNS가 풀리기 전에 적용하면 challenge가 실패를 되풀이한다. 그래서 처음 배포할 때는 `deploy.sh` 적용 목록에 넣지 않고 DNS 뒤에 손으로 적용했다. DNS와 인증서가 생긴 뒤(2026-12-24)부터는 적용 목록에 있다(T-57o).
- 화면 `31-notify-ui.yaml`은 `deploy.sh` 적용 목록에 있다. DNS와 ingress가 없어도 떠 있는 것만으로는 밖에서 닿지 않아 해가 없다. 이미지를 아직 넣지 않았으면 파드가 `ErrImageNeverPull`로 기다리기만 하고, `deploy.sh`는 화면의 준비를 기다리지 않으므로 멈추지 않는다.
- 백엔드 `30-notify-backend.yaml`은 DB 시크릿 `myworld-notify-db-secret`이 없으면 파드가 뜨지 못한다. `deploy.sh --apply`는 그 시크릿이 클러스터에 없으면 `30`을 건너뛰고 한 줄 알린다(420초를 기다리다 실패하지 않는다). 나머지는 그대로 적용된다. 건너뛰는 것은 없다는 것이 분명할 때뿐이다(`kubectl get secret ... --ignore-not-found -o name`이 성공했고 출력이 비었을 때. 이름만 묻고 값은 읽지 않는다). ssh가 끊기거나 kubectl이 다른 오류를 내 확인하지 못하면 `30`과 그 뒤(게이트웨이와 다른 백엔드)를 적용하지 않고 실패로 끝난다.

### `deploy.sh`의 적용 순서

2026-12-24 운영에 손으로 적용한 순서는 `02` → `30` → `03` → `28` → `31` → `33` → 다른 화면 → `32`였다. `deploy.sh --apply`는 같은 규칙을 지킨다(T-57o).

1. `00`, (파일이 있을 때만) 시크릿, `02-configmaps`, Redis(`23`), MinIO(`26`).
2. 화면 묶음(`31-notify-ui` 포함)과 ingress 묶음. `33-notify-ingress`는 ingress 묶음의 끝에 있다. Ingress가 클러스터와 같고 인증서가 이미 Ready면 cert-manager는 다시 발급하지 않는다(2026-12-24 운영에서 `33`의 `kubectl diff` 0줄, `apply --dry-run=server`는 `unchanged`).
3. `30-notify-backend` → 준비 대기. 게이트웨이가 `NOTIFY_SERVICE_URL`로 부르므로 게이트웨이보다 먼저다. 시크릿 `myworld-notify-db-secret`이 없으면 건너뛴다. `30`을 적용했는데 준비되지 못하면(`rollout status` 실패) 경고 한 줄을 찍고 4번의 서비스들을 이어서 적용한 뒤, 맨 끝에 무엇이 안 됐는지 찍고 실패로 끝난다(종료 코드 1). 알림 백엔드 하나 때문에 다른 서비스의 배포가 막히지 않는다. 게이트웨이는 알림 백엔드가 없어도 뜬다(2026-12-24 운영에서 본 것: 알림 백엔드가 없을 때 `/notify/health`만 500이고 다른 경로는 정상이었다).
4. `03-gateway`부터 `28-yuunnmy-backend`까지 하나씩, 앞 서비스가 준비된 뒤.
5. `32-yuunnmy-redis`: `--enable-yuunnmy-notify`를 줬을 때만 적용하고 곧바로 `rollout restart deploy/myworld-yuunnmy` → 준비 대기까지 한다. ConfigMap이 클러스터와 같아도 인자를 줄 때마다 yuunnmy가 다시 뜬다. 다시 뜨면 만들던 초안이 끊기고, 알림이 켜져 있으면 끊긴 초안마다 실패 알림이 하나씩 나간다. 그래서 이미 켜진 운영에서는 평소 배포에 이 인자를 주지 않는다. 인자가 없으면 건너뛰고 까닭과 켜는 인자를 한 줄 찍는다. 건너뛸 때 클러스터의 ConfigMap은 지우지도 바꾸지도 않으므로, 이미 켜진 운영은 켜진 그대로다. 인자를 줬는데 `30`을 건너뛰었거나 알림 백엔드가 준비되지 못한 경우에는 `32`를 적용하지 않고(클러스터의 ConfigMap은 그대로) 실패로 끝난다. `32`를 apply한 뒤 `rollout restart`나 준비 대기가 실패하면 ConfigMap은 이미 들어간 상태다. yuunnmy 컨테이너가 다시 뜨는 순간 켜지므로, 스크립트가 그 사실과 켜는 방법(`rollout restart`를 다시), 끄는 방법(ConfigMap을 지우고 곧바로 `rollout restart`)을 찍고 실패로 끝난다. 인자는 `--apply`와 함께만 쓸 수 있다.

- 화면과 ingress가 알림 백엔드보다 먼저 적용되는 것은 손으로 한 순서와 다르지만 해가 없다(위 `31` 설명). 기존 서비스끼리의 순서는 바뀌지 않았다.
- `--enable-yuunnmy-notify`는 확인을 대신하지 않는다. 아래 "순서" 6번의 확인(탈퇴 스트림 `XLEN`, 겹침, DB 백업)을 마친 뒤에만 준다.
- `--apply`는 `--only`를 줘도 적용 목록을 모두 적용한다(`--only`는 이미지 범위만 줄인다).
- `kubectl diff`가 0줄이어도 `apply`가 `configured`를 찍을 수 있다. 2026-12-24 `02-configmaps.yaml` apply가 ConfigMap `myworld-yuunnmy-config`를 `configured`로 찍었는데, 값은 같고 `kubectl.kubernetes.io/last-applied-configuration` 주석만 옛 값이어서였다(데이터와 파드는 바뀌지 않았다).

매니페스트의 `REGISTRY`는 `deploy.sh`가 바꿔 넣는 자리다. 파일을 하나씩 적용할 때는 직접 바꾼다.

```bash
sed 's|REGISTRY|ghcr.io/so01057|g' k8s/30-notify-backend.yaml | ssh myworld-srv 'sudo k3s kubectl apply -f -'
```

### 탈퇴 스트림과 yuunnmy 데이터의 겹침

yuunnmy의 탈퇴 정리(`myworld-yuunnmy/internal/cleanup/cleanup.go`의 `RemoveUser`)는 탈퇴한 `userId`마다 아래를 지운다. "겹침"은 탈퇴 스트림(`myworld:events:user-withdrawn`)에 있는 `userId` 가운데 이 네 칸 어디에든 줄이 있는 것을 말한다. 표 하나만 봐서는 안 된다. 사용 신청만 하고 정회원이 아닌 사람은 `yu_access_request`에만 있다.

| 사용자로 찾는 칸 | 함께 지워지는 것 |
|---|---|
| `yu_access_request.user_id` | 그 사용 신청 줄 |
| `yu_service_member.user_id` | 그 정회원 줄 |
| `yu_review.owner_user_id` | 그 리뷰와, 같은 `review_id`의 `yu_review_save_result`·`yu_review_draft`·`yu_review_photo`, 버킷의 그 리뷰 폴더(사진) |
| `yu_notify_outbox.user_id` | 아직 보내지 않은 그 사용자의 알림 줄 |

세는 방법(서버에서만 한다. `userId` 값은 화면 기록·보고·PR에 남기지 않고 개수만 적는다): 스트림의 `userId`를 임시 표에 넣고 네 칸과 견준다.

```sql
CREATE TEMP TABLE w (user_id text PRIMARY KEY);
-- 스트림에서 읽은 userId 를 w 에 넣는다(XRANGE myworld:events:user-withdrawn - + 의 userId 칸)
SELECT
  (SELECT count(*) FROM yu_access_request r JOIN w ON r.user_id = w.user_id)        AS requests,
  (SELECT count(*) FROM yu_service_member m JOIN w ON m.user_id = w.user_id)        AS members,
  (SELECT count(*) FROM yu_review v JOIN w ON v.owner_user_id = w.user_id)          AS reviews,
  (SELECT count(*) FROM yu_notify_outbox o JOIN w ON o.user_id = w.user_id)         AS outbox;
```

네 수가 모두 0일 때만 "겹침 0"이다. 그때는 첫 실행이 DB에서도 버킷에서도 아무것도 지우지 않는다(리뷰가 없으면 버킷에서 지울 폴더도 없다). 하나라도 0이 아니면 그 줄들은 붙이는 순간 지워지고 되돌릴 수 없다.

버킷 백업 없이 붙여도 되는 것은 탈퇴 스트림 `XLEN`이 0이고 네 수도 모두 0일 때뿐이다. 둘 다 확인한다. `XLEN`이 0이 아니면 겹침이 0으로 세어져도 붙이지 않고 주인에게 묻는다. 되돌릴 수 없는 삭제라, 센 결과 하나에만 기대지 않는다.

### 순서

각 단계는 앞 단계의 확인이 끝난 뒤에 한다. 1~3은 DNS 없이 할 수 있다. **머지 뒤 1~3(DB, 시크릿, 알림 백엔드, 게이트웨이)을 끝내기 전에는 다른 배포가 `deploy.sh --apply`를 쓰지 않는다.** ops가 그동안 다른 배포를 멈춘다(위 "나눠서 켜는 것").

1. 준비(운영을 바꾸지 않는다)
   - 머지된 `main`에서 `npm run verify`.
   - 되돌릴 때 쓸 것을 서버의 저장소 밖 폴더에 뽑아 둔다: Deployment `myworld-gateway`·`myworld-yuunnmy`, ConfigMap `myworld-gateway-config`의 지금 YAML(`kubectl -n myworld get <종류> <이름> -o yaml`).
   - 게이트웨이의 지금 이미지 이름을 읽고(myworld-deploy 스킬 2번) 백업 태그를 단다: `sudo k3s ctr -n k8s.io images tag <이미지>:latest <이미지>:backup-t57i-<날짜>`. 태그 이름을 배포 보고에 적는다. 운영 게이트웨이에는 notify 라우트(#301)와 토큰 시각 헤더(#307)가 이 배포와 따로 먼저 나간다. 백업 태그는 그 배포가 끝난 뒤의 이미지에 달아야 되돌렸을 때 그 둘이 빠지지 않는다. 그 배포가 아직이면 이 배포의 게이트웨이 이미지가 #301·#307도 함께 내보내게 되므로 ops와 순서를 먼저 맞춘다.
   - `kubectl diff`로 바뀔 리소스가 아래 "이 변경이 운영에서 바꾸는 것"과 같은지 본다.
2. DB와 시크릿
   - 운영 Postgres에 DB `myworld_notify`와 같은 이름의 사용자를 만든다. 서버의 `~/myworld/blog-db-bootstrap.sh`와 같은 방식이다: 관리자 시크릿 계정으로 role과 DB(주인은 그 사용자)를 만들고, 무작위 비밀번호를 클러스터 시크릿 `myworld-notify-db-secret`(`DB_USERNAME`, `DB_PASSWORD`)에만 넣는다. 테이블은 서비스가 goose로 만든다.
   - `~/myworld/myworld-secrets.sh status`로 키가 채워졌는지 본다(값은 출력하지 않는다).
3. 백엔드와 게이트웨이
   - 이미지: `./k8s/deploy.sh --remote myworld-srv --only myworld-notify,myworld-gateway`(빌드와 주입만 한다).
   - `02-configmaps.yaml` apply. `03-gateway.yaml`과 `30-notify-backend.yaml`이 `configMapKeyRef`로 읽으므로 반드시 먼저다. ConfigMap만 바꿔서는 아무 파드도 다시 뜨지 않는다.
   - `30-notify-backend.yaml` apply → `rollout status deploy/myworld-notify`. 로그에 마이그레이션과 `[inbox.Consumer]` 오류가 없는지, `XINFO GROUPS myworld:events:notification`에 그룹 `myworld-notify`가 생겼는지 본다(스트림은 이 서비스가 처음 뜰 때 만든다).
   - `03-gateway.yaml` apply → `rollout status deploy/myworld-gateway`. env가 하나 늘어 파드가 새로 뜨면서 새 이미지(CORS Origin)를 쓴다. `NOTIFY_SERVICE_URL` 키가 ConfigMap에 없으면 새 파드가 뜨지 못한다.
   - 게이트웨이를 거쳐 확인: `https://api.zemnnni.com/notify/health` 200, 토큰 없는 `/api/v1/notify/rooms` 401, `?access_token=<아무 값>`만으로 401, `Origin: https://notify.zemnnni.com` preflight(`OPTIONS`)가 허용되는지(배포 전에는 403).
   - 8087이 밖에 열리지 않았는지: `myworld-notify-service`가 ClusterIP이고 ingress에 notify 백엔드가 없다.
   - `28-yuunnmy-backend.yaml`도 이때 apply해도 된다. optional env 네 개가 늘어 yuunnmy가 한 번 다시 뜨지만 스위치 ConfigMap이 없어 알림과 탈퇴 소비자는 꺼진 그대로다. 다시 뜰 때 만들고 있던 초안은 끊긴다(지금도 재시작마다 그렇다).
4. 화면과 도메인(DNS가 풀린 뒤)
   - `notify.zemnnni.com` A 레코드는 주인이 넣는다(와일드카드가 없다). 다른 서브도메인과 같은 주소로 풀리는지 보고, 서버의 `~/myworld/myworld-ddns.sh`가 갱신하는 레코드에 이 이름이 들어 있는지도 본다. 빠져 있으면 공인 IP가 바뀔 때 이 도메인만 끊긴다.
   - 이미지 `--only myworld-notify-ui-web` → `31-notify-ui.yaml` apply → `rollout status deploy/myworld-notify-ui`.
   - `notify.zemnnni.com`이 풀리는 것을 본 뒤 `33-notify-ingress.yaml` apply(`33`이 `deploy.sh` 적용 목록에 있으므로 DNS 전에는 `deploy.sh --apply`를 쓰지 않는다) → `kubectl -n myworld get certificate`에서 `tls-notify-zemnnni`가 Ready인지 본다. `10-ingress-prod.yaml`은 건드리지 않는다.
   - `https://notify.zemnnni.com` 접속, 로그인하고 돌아오기(auth-ui의 `VITE_REDIRECT_ALLOWED`가 `https://*.zemnnni.com`이라 맞는다), 빈 방 목록.
   - 다른 화면의 제품 이동 메뉴에 "알림"이 보이려면 공통 헤더를 쓰는 화면 이미지(admin, portfolio, invest, plan, blog, yuunnmy, home)를 다시 빌드해 내보낸다. 알림 화면이 열린 뒤에 한다. 먼저 내보내면 메뉴가 없는 주소를 가리킨다.
5. 알림 서비스가 스트림을 받는지 확인(시험 알림)
   - 운영 스트림에 주인 계정 앞으로 `system` 서비스의 시험 알림 한 건을 넣는다. 사용자 ID는 서버에서만 읽어 셸 변수로 쓰고, 명령 기록·보고·PR에 남기지 않는다. 칸은 [계약](../notification-events.md) 그대로다: `version 1`, `eventId <새 ULID>`, `userId`, `service system`, `type deploy.test`, `title`, `level info`, `dedupeKey deploy.test:<날짜>`, `occurredAt <UTC RFC3339>`. Redis 비밀번호는 `redis-cli`에 인자로 주지 않고 파드 안 환경 변수(`REDISCLI_AUTH`)로 넘긴다.
   - `XLEN myworld:events:notification`이 0으로 돌아오는지(받고 지웠는지), 로그에 `[inbox.Consumer] 알림 이벤트 처리`가 있는지, 화면의 "시스템" 방에 뜨는지 본다. 본 뒤 화면에서 지운다.
   - 실시간 연결(T-57h)이 운영의 게이트웨이와 Traefik을 지나는지 잰다: 주인 토큰으로 `curl -N -H "Authorization: Bearer <토큰>" https://api.zemnnni.com/api/v1/notify/stream`(토큰은 셸 변수로만 쓰고 기록에 남기지 않는다). 첫 덩어리 `unread`가 오고, `: ping`이 25초마다 오며, 5분 넘게 끊기지 않는지 본다. 15분(900초)에 서버가 끊는 것은 정상이다(로그 `reason=max-age`). 토큰 만료가 그보다 이르면 그 시각에 끊기는 것도 정상이다(`reason=token-expired`, T-57n). 그 밖의 이유로 그 전에 끊기면 어디서 몇 초에 끊겼는지 적고, 시간 제한 설정은 후속 PR로 한다(게이트웨이에는 `response-timeout`이 없고 Traefik에는 시간 제한·Buffering 미들웨어가 없다. Traefik v3 문서의 기본값은 `readTimeout` 60초, `writeTimeout` 0, `idleTimeout` 180초다). 이 매니페스트에는 시간 제한 설정을 넣지 않았다.
   - 이 확인만을 위해 실제 Claude를 불러 초안을 만들지 않는다. 주인이 시험용 리뷰로 초안을 만들 일이 있을 때 "노트" 방에 알림이 뜨는지 본다.
6. yuunnmy를 Redis에 붙이고 알림 켜기(5까지 끝난 뒤)
   - `32`를 apply하는 순간 켠 것으로 본다(위 "나눠서 켜는 것"). 아래 확인은 모두 `32` apply 전에 끝낸다. 하나라도 아니면 apply하지 않는다.
     - 운영 yuunnmy 이미지가 T-57j(#299)와 탈퇴 정리(#303)를 담고 있다. T-57j 없이는 켜지 않는다.
     - goose 버전이 20 이상이고 `yu_notify_outbox`가 있다.
     - `XLEN myworld:events:user-withdrawn`을 다시 본다. 그리고 위 "탈퇴 스트림과 yuunnmy 데이터의 겹침"대로 네 칸(`yu_access_request.user_id`, `yu_service_member.user_id`, `yu_review.owner_user_id`, `yu_notify_outbox.user_id`)과의 겹침을 서버에서만 센다(값은 기록에 남기지 않는다). 둘 다 본다.
     - (가) yuunnmy DB 백업은 붙이기 직전에 늘 받는다.
     - (나) 탈퇴 스트림 `XLEN`이 0이고 네 칸의 겹침이 모두 0일 때만 버킷 백업 없이 붙인다(둘 다 확인한다).
     - (다) 둘 중 하나라도 0이 아니면 붙이지 않고 주인에게 묻는다. `XLEN`이 0이 아닌데 겹침이 0인 경우도 여기에 든다. 그때 버킷 `yuunnmy-review`의 버전 보관(T-61a. 지운 사진이 지난 버전으로 30일 남는다)이 켜져 있는지, 버킷 백업(T-61b)이 있는지를 함께 알린다. 탈퇴 정리는 되돌릴 수 없다. 물을 때는 `[확인]`으로, `XLEN`과 칸별 겹친 개수(값 없이)를 적는다.
   - 켜기: (`28`을 아직 apply하지 않았으면 `28`을 먼저 apply한다.) `32-yuunnmy-redis.yaml` apply, 곧바로 `rollout restart deploy/myworld-yuunnmy` → `rollout status`. apply와 restart 사이에 다른 일을 끼우지 않는다. `deploy.sh --apply --enable-yuunnmy-notify`도 맨 끝에 같은 두 가지를 하지만, 그 앞에 적용 목록의 다른 매니페스트를 모두 다시 적용한다.
   - 켠 뒤 시작 로그: ERROR `[app] yu_notify_outbox 를 쓸 수 없어 알림을 끄고 뜬다`가 없어야 하고, `[notifyevent.Relay] 알림 이벤트 발행 시작`이 있어야 하고, WARN `[app] REDIS_HOST 가 비어 있어 ...` 두 줄이 없어야 한다. outbox 표가 깨져 있으면 설정이 Y여도 알림이 조용히 꺼진다. 표를 고친 뒤에는 다시 띄워야 켜진다.
   - 탈퇴 소비자: `XINFO GROUPS myworld:events:user-withdrawn`에 그룹 `yuunnmy`가 있고 `pending`·`lag`이 0인지, `[Service] 탈퇴 회원 데이터 삭제` 줄의 지운 개수가 0인지(스트림이 비어 있었으면 줄 자체가 없다), WARN `userId 모양이 아닌 탈퇴 이벤트` 수를 한 번 본다(모양이 틀린 이벤트는 지우지 않고 ACK된다).
   - 그 뒤 지켜볼 것: `yu_notify_outbox` 줄 수가 0 근처인지, WARN `[notifyevent.Relay] 발행 실패`가 이어지지 않는지, WARN `[Repository] 알림을 적지 못해 건너뜀`이 나오는지(나오면 그 알림은 빠진 것이고 다시 보내지 않는다. `kind` 값으로 원인을 본다), `XLEN myworld:events:notification`이 0으로 돌아오는지.
7. 배포 보고에 적는다: 단계별 결과, 이미지 백업 태그와 뽑아 둔 옛 매니페스트 위치, 되돌리는 방법, yuunnmy DB 백업 위치, 탈퇴 스트림 길이와 겹침 수(값 없이 개수만), 아래 "켠 뒤 알아둘 것".

### 켠 뒤 알아둘 것

- 알림이 켜진 채 yuunnmy가 다시 뜨면 끊긴 초안마다 실패 알림이 하나씩 나간다(의도된 동작).
- 로그아웃하면 이미 열려 있던 실시간 연결은 확인 주기(`NOTIFY_STREAM_LOGOUT_CHECK_MS`, 기본 10초) 안에 끊긴다(`reason=logged-out`, T-57n. 위 "실시간 연결"). 그 사이에는 알림(제목·본문 포함)을 받을 수 있다. 같은 토큰으로 새 연결과 다른 API는 401이다. Redis를 읽지 못하는 동안이나 발급 시각 헤더가 없는 연결은 토큰 만료 시각과 최대 15분(`NOTIFY_STREAM_MAX_AGE_MS`)까지 남는다. T-57n 이전 이미지에서는 로그아웃 뒤에도 최대 15분 동안 남았다(#305 검증에서 확인).
- 응답을 읽지 않고 멈춘 실시간 연결이 끊길 때 로그의 이유는 `slow`다(T-57n. 쓰기 10초 제한에 걸린 것도 `slow`로 적는다). `write-failed`는 상대가 이미 끊어 쓰기가 실패한 것이다. 그 연결만 끊기는 동작은 같다. T-57n 이전 이미지에서는 읽지 않고 멈춘 연결이 `write-failed`로 찍혔다.
- 화면이 읽지 않아 쓰기가 막힌 연결은 토큰 만료나 로그아웃 뒤 바로 끊기지 않는다. 막힌 쓰기가 끝나거나 10초 제한에 걸린 뒤 끊긴다.
- 알림 스트림 항목(받는 사람 id, 가게 이름, 리뷰 id)과 탈퇴 스트림의 `userId`가 운영 Redis AOF에 남는다([auth-gateway.md](auth-gateway.md) "Redis").
- 붙인 뒤부터 탈퇴 정리는 다른 서비스와 같은 의도된 동작이다. 소비자는 이벤트를 하나씩 처리하고, 버킷이나 DB가 멈추면 리뷰 하나에 최대 1분쯤 기다린다([yuunnmy.md](yuunnmy.md) "탈퇴 정리").
- 알림 서비스가 오래 멈춰 스트림이 10000건을 넘으면 오래된 알림부터 잘린다(위 "받기 규칙").

### 이 변경이 운영에서 바꾸는 것

| 파일 | 리소스 | 바뀌는 것 |
|---|---|---|
| `02-configmaps.yaml` | ConfigMap `myworld-gateway-config` | 키 `NOTIFY_SERVICE_URL` 추가 |
| `02-configmaps.yaml` | ConfigMap `myworld-notify-config` | 새로 만듦 |
| `03-gateway.yaml` | Deployment `myworld-gateway` | env `NOTIFY_SERVICE_URL` 추가(파드가 다시 뜬다) |
| `10-ingress-prod.yaml` | Ingress `myworld-ingress-prod` | 바뀌지 않는다(차이 0) |
| `28-yuunnmy-backend.yaml` | Deployment `myworld-yuunnmy` | optional env 네 개 추가(파드가 다시 뜬다, 동작은 그대로) |
| `30-notify-backend.yaml` | Deployment `myworld-notify`, Service `myworld-notify-service` | 새로 만듦 |
| `31-notify-ui.yaml` | Deployment `myworld-notify-ui`, Service `myworld-notify-ui-service` | 새로 만듦 |
| `32-yuunnmy-redis.yaml` | ConfigMap `myworld-yuunnmy-redis-config` | 새로 만듦(손으로 적용하거나 `deploy.sh --apply --enable-yuunnmy-notify`일 때만) |
| `33-notify-ingress.yaml` | Ingress `myworld-ingress-notify` | 새로 만듦(DNS 뒤) |

PVC, Redis, MinIO, 다른 서비스의 Deployment, 기존 Ingress는 바뀌지 않는다. `kubectl diff -f k8s/`처럼 폴더를 통째로 넘기면 `32`와 `33`도 새 리소스로 나온다.

### 되돌리기

- 게이트웨이: `revisionHistoryLimit`이 0이라 `rollout undo`가 안 된다. 이미지 백업 태그를 `latest`로 되돌리고(`ctr images tag --force <이미지>:backup-t57i-<날짜> <이미지>:latest`) 뽑아 둔 옛 Deployment를 apply한다. ConfigMap의 `NOTIFY_SERVICE_URL`은 남아 있어도 옛 게이트웨이가 읽지 않는다.
- yuunnmy 알림과 Redis 연결: `kubectl -n myworld delete configmap myworld-yuunnmy-redis-config`, 곧바로 `rollout restart deploy/myworld-yuunnmy`. ConfigMap을 지운 것만으로는 꺼지지 않는다. 돌고 있는 컨테이너는 이미 읽은 값으로 계속 돌고, `rollout restart`가 끝나야 알림이 꺼지고 탈퇴 소비자가 멈춘다. 이미 지운 탈퇴 데이터는 돌아오지 않는다(백업으로만 되살린다). 보내지 못한 outbox 줄은 남아 있다가 다시 켜면 나간다. yuunnmy Deployment 자체를 되돌릴 때는 뽑아 둔 옛 매니페스트를 apply한다(`revisionHistoryLimit` 0).
- 알림 백엔드: Deployment `myworld-notify`를 지우거나 레플리카를 0으로 둔다. DB `myworld_notify`와 스트림은 남는다. 그동안 온 알림은 스트림에 쌓였다가(10000건까지) 다시 띄우면 받는다. yuunnmy 알림을 켠 채 오래 내려 둘 거면 yuunnmy 알림을 먼저 끈다.
- 화면과 도메인: `kubectl -n myworld delete ingress myworld-ingress-notify`로 `notify.zemnnni.com` 라우팅이 빠진다. 다른 도메인의 Ingress는 그대로다. Deployment `myworld-notify-ui`는 지워도 다른 것에 영향이 없다. 인증서 시크릿 `tls-notify-zemnnni`는 남겨 둬도 된다.
- 헤더 메뉴의 "알림": 화면 이미지를 앞 커밋으로 다시 빌드해 내보낸다.

## 게이트웨이와 배포에서 지킬 것

#295 검증에서 정한 조건이다. 라우트와 매니페스트를 만드는 PR이 지킨다.

- `/api/v1/notify/**`를 `JwtAuthorizationFilter`의 공개 경로에 넣지 않는다(`NotifyRouteTest`가 본다). 이 서비스는 게이트웨이가 넣는 사용자 헤더(`X-User-Id`)를 그대로 믿는다.
- 서비스 8087은 ClusterIP로 두어 게이트웨이만 닿게 한다. Ingress를 직접 붙이지 않는다.
- 로그인 없이 여는 것은 health(`/notify/health`) 하나뿐이다.
- 운영 게이트웨이의 `NOTIFY_SERVICE_URL`(ConfigMap `myworld-gateway-config`)과 CORS Origin `https://notify.zemnnni.com`은 저장소에 있다(T-57i). 값이 없으면 notify 라우트가 `localhost:8087`로 가서 500이 난다.
- 화면은 `title`과 `body`를 글자로만 보이고(HTML로 넣지 않는다), `path`는 `service`로 정한 도메인 뒤에만 붙인다. 서버는 받은 글자를 바꾸지 않고 그대로 돌려준다.
- 레플리카는 하나로 운영한다. 둘이면 결과는 맞지만 같은 메시지를 둘 다 처리하려 한다(소비자 이름이 같아서다. `dedupe_key`가 한 줄만 남기고, 실시간 신호도 줄을 넣은 쪽만 낸다). 실시간 연결은 레플리카 수에 기대지 않는다(Redis Pub/Sub으로 모든 파드에 간다).
- 실시간 연결은 오래 열려 있다. 게이트웨이와 ingress에 응답 시간 제한이나 응답을 모으는 설정을 notify 라우트에 걸지 않는다([auth-gateway.md](auth-gateway.md) "notify 라우트와 오래 열린 연결(SSE)"). 파드 `terminationGracePeriodSeconds`는 기본값(30초)이면 된다. 연결은 `SIGTERM` 때 바로 끝난다.
