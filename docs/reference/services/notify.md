# notify

어느 봇이든 notify 서비스를 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 이 서비스는

- 알림 서비스다. 다른 서비스가 Redis Stream에 보낸 알림 이벤트를 받아 사용자별로 저장하고, 서비스별 "방"으로 묶어 보여 준다. 이벤트 계약은 [`../notification-events.md`](../notification-events.md)이고, 이 문서와 다르면 계약 문서를 따른다.
- MyWorld 사용자 누구나 자기 알림을 본다(주인 결정 2026-12-23). 가입 절차와 멤버십 표가 없다. 로그인한 사용자(`X-User-Id`)면 되고, 늘 그 사용자 것만 읽고 바꾼다.
- 서비스: `myworld-notify/` (Go, 모듈 `github.com/so01057/Zemnnni-MyWorld/myworld-notify`). 구성은 yuunnmy와 같다: `cmd/server`, `internal/app`(라우터·백그라운드 조립), `internal/platform`(설정·DB·Redis·마이그레이션), `migrations/`(embed + goose, 버전 테이블 `nt_goose_db_version`).
- 포트 `8087`, DB `myworld_notify`(사용자 `myworld_notify`). yuunnmy(8086) 다음 빈 값이다.
- 테이블 접두: `nt_` + 기능. 기능은 `internal/<기능>/`에 둔다. 지금은 `internal/inbox`(받은 알림, `nt_notification`)뿐이고, 대화는 `internal/chat`(`nt_chat_*`)으로 나란히 붙인다.
- 1단계(T-57b)는 받기·저장·목록 API까지다. 실시간 연결(SSE), 휴대폰 푸시, 대화, 화면, 배포는 아래 "열린 과제".

```bash
cd myworld-notify
test -z "$(gofmt -l .)" && go vet ./... && go test ./...
NOTIFY_IT_ADMIN_URL="postgres://postgres@127.0.0.1:55432/postgres?sslmode=disable" go test -count=1 -run TestIntegration ./internal/app/
```

- `go.work`에 등록돼 있다(T-57c). `npm run verify`의 go 단계가 이 모듈의 gofmt·vet·단위 테스트를 돌리고, `npm run verify:e2e`가 `TestIntegration`과 `go-common/notifyevent`의 통합 테스트를 로컬 스택의 Postgres·Redis로 돌린다.
- 로컬 스택: `bash scripts/dev-stack.sh up gateway notify`(서비스를 적지 않으면 notify도 같이 뜬다). DB `myworld_notify`를 만들고 8087에 띄운다. 새 알림을 1초 주기로 받는다(`NOTIFY_CONSUME_INTERVAL_MS=1000`). 확인은 `curl http://127.0.0.1:8087/health`.
- `TestIntegration`은 `NOTIFY_IT_ADMIN_URL`(버려도 되는 Postgres의 관리자 연결)이 없으면 건너뛴다. Redis는 `NOTIFY_IT_REDIS_ADDR`(기본 `127.0.0.1:56379`, 비밀번호 없음)이고 DB 14번을 쓴다. 스트림 이름이 계약으로 고정이라 다른 것과 섞이지 않게 번호를 따로 잡았다(`go-common/notifyevent` 시험은 15번).

## 테이블

| 테이블 | 내용 |
|---|---|
| `nt_notification` | 알림 한 줄 = 사용자 한 명의 알림 하나. `id`(ULID), `user_id`, `service`, `type`, `title`, `body`, `path`, `level`, `dedupe_key`, `occurred_at`, `read_at`(읽기 전 NULL), 기본 컬럼 |
| `nt_goose_db_version` | goose 버전 |

- 고유 `uq_nt_notification_dedupe (user_id, service, dedupe_key)`: 같은 일은 한 줄만 남는다.
- 색인 `idx_nt_notification_room (user_id, service, id)`: 방 목록·방 안 목록·읽음 처리가 모두 이 색인을 쓴다. `idx_nt_notification_occurred_at`은 보관 정리용이다.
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

숫자 변수에 1 이상의 정수가 아닌 값을 넣으면 경고 로그를 남기고 기본값을 쓴다. 보관 일수 0은 첫 정리에서 모든 알림을 지우므로 받지 않는다.

## API

모두 `/api/v1/notify` 아래이고 로그인이 필요하다(`X-User-Id` 없으면 401 `COMMON401`). 응답은 `{"success": true, "data": ...}`, 실패는 problem+json이다. 시각은 UTC RFC3339다.

| 요청 | 하는 일 |
|---|---|
| `GET /rooms` | 알림이 있는 서비스마다 방 하나. `{unreadCount, rooms: [{service, unreadCount, last: {id, title, occurredAt}}]}`. 바깥 `unreadCount`는 전체 안 읽은 수. 방은 마지막 알림이 새로운 순서 |
| `GET /rooms/{service}/notifications?before=<id>&limit=<n>` | 그 방의 알림을 새것부터. `limit` 기본 30, 100보다 크면 100. `{items: [{id, service, type, title, body, path, level, occurredAt, readYn, readAt}], hasNext, nextBefore}`. 다음 쪽은 `before=<nextBefore>` |
| `POST /rooms/{service}/read` 본문 `{"upTo": "<id>"}` | 그 방에서 `upTo`까지(포함) 읽음으로 바꾼다. `{service, unreadCount}`(읽은 뒤 그 방의 안 읽은 수). 여러 번 불러도 같고, 이미 읽은 알림의 `read_at`은 바뀌지 않는다 |
| `DELETE /notifications/{id}` | 자기 알림 하나를 지운다. 남의 것이거나 없으면 똑같이 404 `COMMON404` |

- `limit`이 1 이상의 정수가 아니거나 `before`·`upTo`가 ULID가 아니면 400 `COMMON400`.
- `upTo`는 찾는 값이 아니라 위치다. 남의 알림 id를 넣어도 바뀌는 것은 부른 사용자의 알림뿐이다.
- 알림이 없는 방을 물으면 빈 목록이 나온다. `service` 값이 계약의 목록에 있는지는 보지 않는다(모양만 본다).
- 게이트웨이 라우트가 있다(T-57d): `/api/v1/notify/**`와 `/notify/health`가 `NOTIFY_SERVICE_URL`(기본 `http://localhost:8087`)로 간다. 로컬은 `http://127.0.0.1:8080/api/v1/notify/rooms`에 `Authorization: Bearer <토큰>`으로 부른다. 토큰은 헤더로만 받는다. `?access_token=` 쿼리는 notify에서 통하지 않는다([auth-gateway.md](auth-gateway.md) "notify 라우트와 오래 열린 연결(SSE)").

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

- 탈퇴: `go-common/withdrawal`로 `myworld:events:user-withdrawn`을 소비자 그룹 `myworld-notify`로 읽어 그 사용자의 알림을 모두 지운다. 두 번 와도 결과가 같다.
- 탈퇴 처리 뒤에 그 사용자 앞으로 늦게 도착한 알림은 저장된다(탈퇴한 사용자를 기억하는 표가 없다). 아무도 읽지 못하고 보관 기간이 지나면 지워진다.
- 보관: 서비스가 뜰 때 한 번, 그 뒤 하루 한 번 `occurred_at`이 `NOTIFY_RETENTION_DAYS`(기본 90일)보다 오래된 알림을 지운다. 실패하면 로그만 남기고 다음 날 다시 한다.
- 사용자가 지운 알림과 같은 `dedupeKey`의 이벤트가 다시 오면 알림이 다시 생긴다. 지운 기록을 남기지 않기 때문이다. 다시 오는 경우는 발행 쪽 재전송뿐이라 드물다.

## 열린 과제

- smoke 단계: 게이트웨이 라우트가 생겼으니 `scripts/e2e-smoke.mjs`에 notify 단계를 더한다(`/notify/health` 200, 토큰 없이 `/api/v1/notify/rooms` 401, 두 사용자가 각자 자기 알림만 보는지). `scripts/dev-stack.sh`의 "게이트웨이 라우트는 아직 없어" 주석도 그때 고친다.
- 실시간 연결(SSE): 새 알림을 화면에 바로 밀어 준다. 받기 주기(`NOTIFY_CONSUME_INTERVAL_MS`)가 지연의 상한이다. 게이트웨이는 응답 시간 제한이 없고 `text/event-stream`을 모으지 않고 흘려 보낸다(T-57d에서 확인). 쿼리 토큰을 받지 않으므로 화면은 `EventSource`가 아니라 헤더를 붙일 수 있는 `fetch` 스트림으로 연결한다.
- 휴대폰 푸시.
- 대화: `internal/chat`, 테이블 `nt_chat_*`.
- 화면(메신저형 데스크톱 앱).
- 운영 배포: k8s 매니페스트, DB·사용자 만들기, 이미지 빌드. Dockerfile은 있다(`docker build -f myworld-notify/Dockerfile -t myworld-notify .`, 빌드 컨텍스트는 저장소 루트).

## 게이트웨이와 배포에서 지킬 것

#295 검증에서 정한 조건이다. 라우트와 매니페스트를 만드는 PR이 지킨다.

- `/api/v1/notify/**`를 `JwtAuthorizationFilter`의 공개 경로에 넣지 않는다(`NotifyRouteTest`가 본다). 이 서비스는 게이트웨이가 넣는 사용자 헤더(`X-User-Id`)를 그대로 믿는다.
- 서비스 8087은 ClusterIP로 두어 게이트웨이만 닿게 한다. Ingress를 직접 붙이지 않는다.
- 로그인 없이 여는 것은 health(`/notify/health`) 하나뿐이다.
- 운영 게이트웨이에 `NOTIFY_SERVICE_URL`(ConfigMap `myworld-gateway-config`)과 CORS Origin `https://notify.zemnnni.com`을 더한다. 둘 다 아직 없다.
- 화면은 `title`과 `body`를 글자로만 보이고(HTML로 넣지 않는다), `path`는 `service`로 정한 도메인 뒤에만 붙인다. 서버는 받은 글자를 바꾸지 않고 그대로 돌려준다.
- 레플리카는 1개를 권한다. 둘이면 같은 메시지를 둘 다 처리하려 하는 일이 잦다(결과는 맞다).
