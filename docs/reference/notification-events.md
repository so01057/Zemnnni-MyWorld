# 알림 이벤트 계약

서비스가 사용자에게 알릴 일이 생기면 알림 이벤트를 Redis Stream에 보낸다. 알림 서비스가 그 스트림을 읽어 알림을 만든다. Go 서비스는 `go-common/notifyevent` 패키지로 보낸다. 다른 언어에서 보낼 때는 이 문서의 계약을 그대로 따른다(Java는 아래 "Java에서 보내기").

## 스트림

- 키: `myworld:events:notification`
- 메시지 하나가 사용자 한 명에게 가는 알림 하나다. 여러 명에게 알리려면 사람 수만큼 보낸다.
- 모든 필드는 문자열이다. 없는 필드는 빈 문자열과 같다.

| 필드 | 필수 | 규칙 | 뜻 |
|---|---|---|---|
| `version` | 예 | `1` | 계약 버전. 아래 "버전" 참고 |
| `eventId` | 예 | ULID 26자 | 이벤트 하나의 ID. 보내는 쪽이 보낼 때마다 새로 만든다 |
| `userId` | 예 | 50자까지, 제어 문자 없음 | 알림을 받을 사용자 |
| `service` | 예 | `plan`, `invest`, `portfolio`, `blog`, `yuunnmy`, `system` 중 하나 | 보낸 서비스. 화면이 이 값으로 도메인을 정한다 |
| `type` | 예 | `[a-z0-9_.-]` 1~60자 | 무슨 일인지. 보낸 서비스가 정한다 (`calendar.invited`) |
| `title` | 예 | 200자까지, 공백만으로 채울 수 없음, 제어 문자 없음 | 알림 제목 |
| `body` | 아니오 | 1000자까지, 줄바꿈 가능 | 알림 본문 |
| `path` | 아니오 | 빈 값이거나 `/`로 시작, 500자까지 | 눌렀을 때 열 곳. 그 서비스 화면 안의 경로 |
| `level` | 예 | `info` 또는 `important` | `important`는 놓치면 안 되는 알림 |
| `dedupeKey` | 예 | 200자까지, 제어 문자 없음 | 같은 일을 가리키는 키 (`calendar.invited:<초대 ID>`) |
| `occurredAt` | 예 | RFC3339, UTC (`2026-12-23T01:02:03Z`), UTC로 1년~9999년 | 일이 일어난 시각 |

길이는 글자 수로 센다(한글 한 글자가 1). 모든 값은 올바른 UTF-8이고 NUL 문자와 방향 바꿈 문자(U+202A~U+202E, U+2066~U+2069)를 담지 않는다. 방향 바꿈 문자는 제목이나 경로를 실제와 다르게 보이게 만들 수 있어서 막는다.

### 버전

- 지금 버전은 `1`이다. 보내는 쪽은 `version`을 늘 넣는다. Java에서 보낼 때도 같은 값을 넣는다.
- 받는 쪽은 `version`이 비었거나 모르는 값인 메시지를 버리고, 로그에 `eventId`, `service`, `type`, `version`만 남긴다. Go에서는 `Parse`가 `ErrUnknownVersion`(`ErrInvalid`이기도 하다)을 돌려주고, 로그에 쓸 네 값은 함께 돌려준 `Event`에 들어 있다.
- 선택 칸을 더하는 것은 같은 버전이다. 받는 쪽은 모르는 칸을 무시한다.
- 칸의 뜻을 바꾸거나 칸을 빼면 버전을 올린다. 받는 쪽이 새 버전을 알게 된 뒤에 보내는 쪽을 바꾼다.
- `service`나 `level`에 값을 더하는 것은 같은 버전이지만, 옛 받는 쪽은 그 메시지를 버린다. 받는 쪽을 먼저 배포한다.

### 넣어도 되는 내용

제목과 본문은 Redis(AOF, 디스크)와 알림 DB에 암호화 없이 남는다. 그래서 이렇게 정한다.

- 절대 넣지 않는다: 토큰, 비밀번호, 인증 코드, API 키. `path`에 비밀값이 든 주소도 넣지 않는다. 어느 칸에도 넣지 않는다.
- 넣어도 되는 것은 받는 사람이 그 서비스 화면에서 이미 볼 수 있는 내용뿐이다(일정 제목, 댓글 내용, 자기 투자 금액).
- 다른 사람의 이메일, 전화번호, 사용자 ID는 넣지 않는다.

### path

`path`는 전체 주소가 아니라 경로만 받는다. 화면이 `service`로 도메인을 정하고 그 뒤에 `path`를 붙이므로, 알림을 눌러 myworld 밖으로 나가는 링크는 만들 수 없다. 아래 값은 거절한다.

- `/`로 시작하지 않는 값 (`https://...`, `javascript:...`, `events/1`)
- `//`로 시작하는 값 (브라우저가 다른 호스트로 읽는다)
- 역슬래시가 든 값 (`/\host`도 브라우저가 다른 호스트로 읽는다)
- 제어 문자(탭, 줄바꿈 포함)가 든 값
- 500자를 넘는 값

### 검사는 한 곳에서

보내는 쪽과 받는 쪽이 같은 검사를 쓴다. Go에서는 `Event.Validate`이고, 받는 쪽은 `notifyevent.Parse`가 메시지를 읽으며 같은 검사를 한다. 실패는 모두 `notifyevent.ErrInvalid`로 감싸져 있어, 받는 쪽은 "다시 해도 안 되는 메시지"로 보고 버릴 수 있다. Java에서 보낼 때도 위 표와 같은 검사를 보내기 전에 한다.

## 두 번 올 수 있다

전달은 "적어도 한 번"이다. 같은 이벤트가 두 번 올 수 있고, 받는 쪽이 `(userId, service, dedupeKey)`로 하나만 남긴다. 그래서 `dedupeKey`는 같은 일이면 언제나 같은 값이어야 한다. 시각이나 난수를 넣으면 거르지 못한다.

## 순서는 보장하지 않는다

스트림에 들어가는 순서가 outbox에 적은 순서와 다를 수 있다. Relay가 여러 개일 때, 먼저 적고 늦게 커밋한 트랜잭션이 있을 때, 같은 밀리초 안에 여러 줄을 적었을 때 그렇다. 받는 쪽은 도착 순서에 기대지 않고 `occurredAt`으로 보여 준다.

## Go 서비스에서 보내기 (outbox)

업무 데이터를 바꾸는 트랜잭션 안에서 알림을 outbox 테이블에 한 줄 적고, 뒤에서 도는 Relay가 그 줄을 스트림으로 옮긴다. 업무가 롤백되면 알림도 남지 않고, 커밋되면 알림도 반드시 남는다.

```go
const outbox = "pl_notify_outbox"

/* 업무 트랜잭션 안에서 */
_, err := notifyevent.Enqueue(ctx, tx, outbox, notifyevent.Event{
	UserID: memberID, Service: notifyevent.ServicePlan, Type: "calendar.invited",
	Title: "달력에 초대받았다", Path: "/calendars/" + calendarID,
	Level: notifyevent.LevelInfo, DedupeKey: "calendar.invited:" + inviteID,
})

/* 서비스가 뜰 때 한 번 */
go notifyevent.Relay(ctx, pool, rdb, outbox, 2*time.Second)
```

- `Enqueue`가 `eventId`를 부를 때마다 새로 만들고, `version`과 비어 있는 `occurredAt`(지금 시각)을 채운다. `EventID`를 채워서 넘기면 거절한다.
- 검사에 걸리면(`ErrInvalid`) DB에 닿기 전에 오류를 돌려주므로 호출한 트랜잭션은 그대로 쓸 수 있다.
- 그 밖의 오류 뒤에는 트랜잭션을 더 쓸 수 없다. PostgreSQL은 오류가 난 트랜잭션을 중단시키고, 커밋해도 롤백으로 끝난다. 같은 `eventId`가 이미 있어 기본 키에 걸린 경우는 `ErrDuplicateEvent`로 알려 준다. `Enqueue`가 ID를 늘 새로 만들므로 평소에는 나지 않는다.
- 같은 일을 두 번 알리지 않으려면 `eventId`가 아니라 `dedupeKey`를 쓴다.
- 테이블 이름은 코드에 적은 상수만 넘긴다. 이름은 `<접두>_notify_outbox` 모양인지 검사한 뒤 인용해서 쓴다.
- `Relay`는 대체로 오래된 줄부터 50개씩 `FOR UPDATE SKIP LOCKED`로 잡아 `XADD`하고, 성공한 줄만 지운다. 레플리카 여러 개가 같이 돌아도 한 줄을 둘이 동시에 잡지 않는다.
- Redis가 죽어 있으면 줄이 그대로 남고 다음 주기에 다시 보낸다.
- DB가 연결만 된 채 답하지 않아도 `Relay`는 멈추지 않는다. 단계마다 제한 시간이 있고, 넘으면 그 회차를 실패로 끝낸 뒤 다음 주기에 다시 한다. 제한에 걸린 연결은 닫고 풀에 돌려주지 않는다.
  - 읽기(트랜잭션 시작과 줄 잡기): 5초.
  - 지우기와 커밋: 합쳐서 10초. 앱이 꺼지는 중에도 이 시간 안에서는 끝까지 한다. 넘으면 이미 보낸 알림이 다음에 한 번 더 나갈 수 있고, 받는 쪽이 거른다.
  - 일찍 끝난 회차의 롤백: 5초.
  - 회차 전체에는 제한을 두지 않는다. 보낸 뒤 지우기 전에 끊기면 같은 알림이 되풀이해 나가기 때문이다. Redis로 보내는 시간은 Redis 클라이언트의 제한을 따른다.
- 실패가 이어지는 동안 `Relay`는 주기마다 로그를 남기지 않는다. 아래 "Relay 실패 로그"를 본다.
- `XADD` 뒤, 줄을 지우는 커밋 전에 프로세스가 죽으면 그 이벤트는 다음에 한 번 더 간다. 위의 "두 번 올 수 있다"가 이 경우다.
- `Relay`는 읽은 줄을 다시 검사하지 않는다. `Enqueue`를 거치지 않고 outbox에 직접 넣은, 검사에 걸릴 줄도 그대로 내보내고 받는 쪽 `Parse`가 거절한다. 그래서 잘못된 줄 하나 때문에 뒤의 줄이 못 나가는 일이 없다. outbox에는 `Enqueue`로만 적는다.
- 로그에는 `eventId`, `service`, `type`만 남긴다. 제목과 본문은 남기지 않는다.

### Relay 실패 로그

Redis나 DB가 죽어 있거나 답하지 않으면 `Relay`는 주기마다(기본 2초) 실패한다. 답하지 않을 때는 제한 시간까지 기다리므로 회차 사이가 그만큼 길어진다. 다시 보내는 주기는 그대로지만, 로그는 같은 실패가 이어지는 동안 1분에 한 줄만 남긴다.

| 언제 | 레벨 | 문구 | 함께 남는 값 |
|---|---|---|---|
| 처음 실패했을 때 | WARN | `[notifyevent.Relay] 발행 실패, 다음 주기에 다시 시도` | `table`, `step`, `error` |
| 같은 실패가 이어질 때, 1분에 한 번 | WARN | `[notifyevent.Relay] 발행 실패가 이어짐` | 위 값, `failuresSinceLastLog`(앞 줄 뒤로 실패한 횟수), `failures`(처음부터 실패한 횟수), `for`(처음 실패한 뒤 지난 시간) |
| 다른 종류의 실패로 바뀌었을 때, 바로 | WARN | `[notifyevent.Relay] 발행 실패, 오류가 바뀜` | 위 값, `before`(앞의 실패 종류), `failures`, `for` |
| 다시 성공했을 때(기준은 아래) | INFO | `[notifyevent.Relay] 발행이 다시 됨` | `table`, `failures`, `for` |

- `step`은 실패한 곳이다. `read`(outbox 읽기), `xadd`(Redis로 보내기), `delete`(보낸 줄 지우기). `xadd`에서 실패한 줄에는 못 보낸 이벤트의 `eventId`, `service`, `type`이 함께 남는다.
- `error`는 오류의 문구가 아니라 갈래다: `timeout`, `net.dial`, `pg.<코드>`, `redis.<코드>`, `eof`처럼 적는다. 어디에도 들지 않으면 `other`이고, 오류의 Go 타입 이름을 `errorType`에 더한다. 문구에는 호스트, 포트, 사용자 이름이 들어 있어서 어느 수준의 로그에도 남기지 않는다.
- "같은 실패"는 `step`과 오류의 갈래가 같은 것이다. 갈래는 시간 초과, 연결 오류(`dial`·`read`·`write`), Redis 오류 응답의 코드(`READONLY`, `OOM` 등), PostgreSQL 오류 코드, 그 밖으로 나눈다. 오류 문구는 보지 않는다. 같은 장애라도 문구는 주기마다 달라지기 때문이다(연결 오류에는 그때의 포트가 들어간다).
- 횟수와 시간은 `Relay` 하나가 센 것이다. 레플리카가 여럿이면 저마다 따로 남긴다.
- 회복 기준은 이어진 실패에 무엇이 있었는지에 따른다. `read` 실패만 있었으면 오류 없이 끝난 빈 회차도 회복이다. `xadd`나 `delete` 실패가 한 번이라도 있었으면 그 `Relay`가 한 줄이라도 실제로 보내야 회복이다(빈 회차는 다른 `Relay`가 줄을 잡고 있어서일 수 있다). 그래서 이때는 장애가 풀려도 다음에 보낼 때까지 회복 줄이 남지 않고, 그 전에 난 실패는 앞 장애에 이어서 센다.
- 실패가 이어지는지 볼 때는 `발행 실패가 이어짐` 줄의 `for`를 보거나 outbox 테이블의 줄 수를 본다.

### outbox 테이블

서비스마다 자기 접두사로 하나 만든다(접두사는 루트 `CLAUDE.md`의 표). 아래는 plan의 예다. 다른 서비스는 `pl`만 바꾼다.

```sql
-- +goose Up
CREATE TABLE pl_notify_outbox (
    event_id    VARCHAR(26)   NOT NULL,
    version     VARCHAR(10)   NOT NULL,
    user_id     VARCHAR(50)   NOT NULL,
    service     VARCHAR(20)   NOT NULL,
    type        VARCHAR(60)   NOT NULL,
    title       VARCHAR(200)  NOT NULL,
    body        VARCHAR(1000) NOT NULL DEFAULT '',
    path        VARCHAR(500)  NOT NULL DEFAULT '',
    level       VARCHAR(10)   NOT NULL,
    dedupe_key  VARCHAR(200)  NOT NULL,
    occurred_at TIMESTAMP(6)  NOT NULL,
    creator     VARCHAR(50),
    create_dt   TIMESTAMP(6),
    modifier    VARCHAR(50),
    modify_dt   TIMESTAMP(6),
    CONSTRAINT pk_pl_notify_outbox PRIMARY KEY (event_id)
);

-- +goose Down
DROP TABLE pl_notify_outbox;
```

- 기본 키 `event_id`가 ULID라서 기본 키 순서가 대체로 만든 순서다. Relay는 이 순서로 읽으므로 따로 인덱스를 두지 않는다. 정확한 순서는 아니다(위 "순서는 보장하지 않는다").
- 표는 이 DDL 그대로 만든다. `NOT NULL`을 빼서 `NULL`이 들어가면 Relay가 그 줄을 읽지 못해 그 표의 발행이 멈춘다.
- 시각 컬럼은 UTC로 넣는다. `creator`에는 보낸 서비스 이름이 들어간다.
- 줄은 보내면 지워지므로 평소에는 거의 비어 있다. 줄이 쌓여 있으면 Redis에 닿지 못하고 있다는 뜻이다.

## Java에서 보내기

지금 Java에서 보내는 곳은 auth 하나다(개인 API 키가 만들어졌을 때, T-159g). 코드는 auth의 `domain/apikey`에 있고, 둘째 Java 서비스가 보내게 되면 `myworld-common`으로 옮긴다.

- `NotificationEvent`가 위 표와 같은 검사를 한다. 맞지 않으면 만들 때 `IllegalArgumentException`이고, 문구에는 칸 이름만 있다. `eventId`는 보낼 때마다 새로 만들고 `version`은 늘 `1`이다. 검사를 바꿀 때는 Go의 `Event.Validate`와 함께 바꾼다(`NotificationEventTest`가 Go 시험과 같은 값을 본다).
- `NotificationEventPublisher`가 `MAXLEN ~ 10000`을 붙여 `XADD`하고 2초까지만 기다린다. 실패하면 예외다.
- outbox 표는 두지 않았다. 알릴 일이 표의 한 줄(만든 키)이라, 그 줄의 "보낸 시각" 칸이 outbox를 대신한다. 업무 트랜잭션이 커밋된 뒤 보내고, 성공하면 시각을 적고, 비어 있는 줄은 주기가 다시 보낸다. 알림의 내용을 그 줄에서 다시 만들 수 있을 때만 쓸 수 있는 방법이다.
- 트랜잭션 안에서 보내지 않는다. 롤백되면 없는 일의 알림이 간다.
- 로그에는 업무의 id와 예외 이름만 남긴다.

## 운영에서 알아둘 것

- `Relay`는 `XADD`에 `MAXLEN ~ 10000`을 붙인다. 받는 쪽이 오래 멈춰 있어도 스트림이 Redis 메모리를 다 쓰지 않게 하는 상한이고, 넘으면 가장 오래된 메시지부터 사라진다. Java에서 보낼 때도 같은 상한을 붙인다.
- 스트림에 들어간 뒤의 보존은 Redis 설정에 달려 있다. outbox는 Redis에 넣는 데까지만 책임진다. 운영 Redis(`k8s/23-redis.yaml`)는 AOF(`--appendonly yes`, `--appendfsync everysec`)와 PVC를 쓰므로, 스트림이 재시작 뒤에도 남는다. 파드가 새로 떠도 아직 읽지 않은 메시지와 소비자 그룹이 그대로다. 노드가 갑자기 꺼지면 마지막 1초 안의 쓰기는 잃을 수 있다. 그래도 받는 쪽이 10000건 넘게 밀리면 `MAXLEN` 때문에 오래된 알림부터 잘린다. 로컬 스택과 e2e의 Redis는 휘발성이라 재시작하면 사라진다.
- `MAXLEN` 상한은 이 알림 스트림에만 있다. 같은 Redis의 탈퇴 스트림(`myworld:events:user-withdrawn`)에는 상한이 없다.
- AOF 파일에는 알림 제목과 내용, `userId`가 암호화 없이 노드 디스크에 남는다. 받는 쪽이 처리하고 지운 메시지도 AOF를 다시 쓸 때까지는 파일에 남는다. 보호 수준은 알림 DB와 같고 노드 접근 권한으로 지킨다. 위 "넣어도 되는 내용"을 지키는 까닭이다.
- 운영 Redis에 영속 볼륨을 처음 적용할 때는 Redis가 한 번 비워진다. 그때 스트림에 남아 있던 읽지 않은 알림은 사라지므로, 적용 직전에 `XINFO GROUPS myworld:events:notification`의 `pending`과 `lag`이 0인지 본다. 절차와 되돌리는 명령은 [`services/auth-gateway.md`](./services/auth-gateway.md)의 Redis 절에 있다.
