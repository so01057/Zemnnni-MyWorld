---
title: "1분에 3개 제한이 안 걸렸다: 시간대 없는 timestamp와 Go의 time.Time"
slug: timestamp-without-timezone-rate-limit
date: 2026-12-09
category: troubleshooting
tags: [go, postgres, pgx, timezone]
summary: "댓글 속도 제한이 테스트에서 한 번도 걸리지 않았다. 작성 시각은 DB 시계로 넣고, 비교 기준 시각은 Go 프로세스 시계로 만들어 넘긴 탓이었다. 시간 계산을 SQL 안으로 옮겨 고쳤다."
---

블로그에 로그인 없이 쓰는 댓글을 붙이면서 같은 IP에서 1분에 3개, 하루에 30개까지만 쓰게 했다. 통합 테스트는 같은 IP로 네 번 쓰고 네 번째가 429인지 본다. 그런데 네 번째도 201이었다.

## 원래 코드

```go
since := s.now().Add(-time.Minute)
n, err := repo.CountSince(ctx, ipHash, since)
```

```sql
SELECT count(*) FROM bl_comment WHERE ip_hash = $1 AND create_dt >= $2
```

`create_dt`는 `INSERT ... now()`로 넣었고, 칼럼 타입은 시간대가 없는 `TIMESTAMP`다.

## 왜 0개였나

`TIMESTAMP`(without time zone)에는 "몇 시 몇 분"이라는 벽시계 값만 있다. 어느 시간대 기준인지는 저장하지 않는다.

- DB의 `now()`는 세션 시간대(로컬 스택은 UTC)의 벽시계로 들어갔다. 예: `14:45`.
- Go의 `time.Now()`는 이 PC의 시간대(KST)다. 1분을 빼서 넘긴 기준은 `23:44`였다.
- pgx는 시간대 없는 칼럼과 비교할 때 `time.Time`의 벽시계 값을 그대로 쓴다.

그래서 쿼리는 `14:45 >= 23:44`를 물었고, 답은 언제나 0개였다. 서버를 UTC로 돌리는 CI나 운영에서는 우연히 맞았을 수도 있다. 이 PC에서 테스트한 덕분에 드러났다.

## 고친 방법

시각 하나는 DB 시계에서, 다른 하나는 Go 시계에서 오는 게 문제였다. 비교를 SQL 안으로 옮겨 둘 다 DB 시계를 쓰게 했다.

```sql
-- 넣을 때
INSERT INTO bl_comment (..., create_dt) VALUES (..., now() AT TIME ZONE 'UTC')

-- 셀 때
SELECT count(*) FROM bl_comment
WHERE ip_hash = $1 AND create_dt >= (now() AT TIME ZONE 'UTC') - make_interval(secs => $2)
```

`now() AT TIME ZONE 'UTC'`는 세션 시간대와 상관없이 UTC 벽시계를 준다. 운영 DB의 시간대 설정이 바뀌어도 저장 값이 흔들리지 않고, 화면에 보일 "2026.12.09 00:30" 같은 문구도 Go에서 UTC로 읽어 KST로 바꾸면 그대로 맞는다.

Go는 이제 시각이 아니라 기간(초)만 넘긴다. 30일이 지난 IP 해시를 지우는 쿼리도 같은 식으로 `make_interval(days => $1)`로 바꿨다.

:::callout{type=tip}
시간대 없는 `TIMESTAMP` 칼럼과 비교할 때는 양쪽 시각이 같은 시계에서 나오게 한다. 저장을 `now()`로 했다면 비교도 SQL에서 `now()`로 한다. 앱이 시각을 만들어 넘겨야 한다면 저장도 앱 시각으로 하거나, 칼럼을 `TIMESTAMPTZ`로 둔다.
:::
