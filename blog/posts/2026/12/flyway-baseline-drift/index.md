---
title: "Flyway 기준선이 숨긴 스키마 차이: 운영 서버 이전에서 실제로 막힌 곳"
slug: flyway-baseline-drift
date: 2026-12-08
category: troubleshooting
tags: [flyway, postgresql, k3s, migration, secrets]
series: myworld-platform
seriesOrder: 4
summary: "새 서버에 서비스를 올렸더니 DB 접속은 되는데 auth, portfolio, plan이 뜨지 않았다. Flyway가 예전 DB를 'V1 적용됨'으로 기록하고 넘어갔는데, 실제 DB는 V1과 달랐다."
---

[운영 서버 옮기기](/posts/prod-server-migration)에서 세운 계획대로 서버를 옮겼다. 계획에 없던 일이 두 가지 있었다. 옮길 시크릿이 없었고, DB 스키마가 코드와 달랐다.

## 옮길 시크릿이 없었다

계획은 예전 클러스터의 시크릿을 SSH 파이프로 새 클러스터에 바로 넣는 것이었다. 그런데 PC의 WSL에 k3s가 없었다. 예전 운영 클러스터가 이미 사라진 상태였고, 시크릿은 그 클러스터에만 있었다.

그래서 전부 새로 만들었다. 서버에 스크립트 하나를 두고 종류별로 다르게 처리했다.

| 종류 | 처리 | 새로 만들면 생기는 일 |
|---|---|---|
| JWT, Redis 비밀번호 | 무작위 생성 | 기존 로그인이 풀린다 |
| 투자 암호화 키 | 무작위 생성 | 예전 키로 암호화한 값을 못 읽는다 |
| 웹 푸시 VAPID 키 | `openssl`로 P-256 키 생성 | 기존 푸시 구독이 끊긴다 |
| DB 계정 | 관리자 계정으로 비밀번호만 재설정 | 데이터는 그대로 |
| 외부 서비스 키 | 숨김 입력으로 받기 | 없음 |

:::callout{type=warn}
시크릿이 한 곳에만 있으면 그곳이 사라질 때 같이 사라진다. 이번에는 클러스터를 실제 사용처로 두고, 원본 백업은 비밀번호 관리자에 두기로 했다. 값은 스크립트가 만들고 화면에 출력하지 않는다.
:::

Vault 같은 비밀 관리 서버도 검토했다. 단일 서버에서는 재시작할 때마다 잠금 해제(unseal)가 필요하다. 그 잠금 해제 키도 결국 어딘가에 백업해야 해서 지금 규모에는 맞지 않았다.

## DB는 붙는데 서비스가 안 뜬다

모든 서비스가 DB 접속에는 성공했다. 그런데 auth는 이런 오류로 계속 재시작했다.

```text
Schema-validation: missing column [absolute_expires_dt] in table [auth_refresh_token]
```

portfolio는 Flyway V4에서 멈췄다.

```text
Migration V4__indexes_foreign_keys_constraint_names.sql failed
ERROR: relation "idx_pf_portfolio_link_portfolio_id" already exists
```

### 원인: 기준선은 확인하지 않는다

서비스들은 이렇게 설정되어 있다.

```yaml
spring:
  flyway:
    baseline-on-migrate: true
    baseline-version: 1
```

이력 테이블이 없는 기존 DB를 만나면 Flyway는 V1(기준선)을 **실행하지 않고** 적용된 것으로 기록한다. 그리고 V2부터 실행한다. "이 DB는 V1과 같다"고 가정하는 설정이다.

운영 DB는 Flyway를 도입하기 전부터 있었다. 그동안 손으로 만든 인덱스가 있었고, 코드에는 있는데 DB에는 없는 컬럼과 테이블도 있었다. 기준선이 이 차이를 덮었고, 그다음 마이그레이션이나 Hibernate 검증에서 터졌다.

## 차이를 찾는 법

V1 SQL에서 `테이블.컬럼` 목록을 뽑고, 운영 DB의 `information_schema.columns`와 비교했다.

```bash
node v1cols.mjs V1__baseline.sql | sort -u > v1.txt
psql ... -At -c "select table_name || '.' || column_name
                 from information_schema.columns where table_schema = 'public'" | sort -u > db.txt
comm -23 v1.txt db.txt   # V1에는 있는데 DB에는 없는 것
```

네 DB 중 둘에서 차이가 나왔다. auth는 컬럼 하나, plan은 테이블 하나가 없었다. portfolio의 인덱스 문제는 컬럼 비교로는 안 보였는데, V4가 만들려는 인덱스가 이미 있었다. 정의는 V4와 똑같았다.

## 고치기 전에 롤백으로 시험하기

운영 DB를 고치기 전에 트랜잭션 안에서 먼저 돌려 봤다. PostgreSQL은 DDL도 트랜잭션으로 묶이니까, 수정과 마이그레이션을 실행한 뒤 롤백하면 DB는 그대로다.

```sql
BEGIN;
DROP INDEX idx_pf_portfolio_link_portfolio_id;
DROP INDEX idx_pf_sync_history_user_id;
\i V4__indexes_foreign_keys_constraint_names.sql
SELECT 1 AS ok;
ROLLBACK;
```

세 DB 모두 끝까지 통과하는 것을 보고 나서 실제로 적용했다. 빠진 컬럼과 테이블은 V1 정의 그대로 추가했고, 중복 인덱스는 지워서 V4가 다시 만들게 했다. 저장소의 마이그레이션은 고치지 않았다. 코드는 맞았고 운영 DB만 어긋나 있었기 때문이다.

## 정리

:::steps
1. **기준선은 검사가 아니라 가정이다.** `baseline-on-migrate`를 켠 서비스를 예전 DB에 처음 붙이기 전에는 V1과 실제 스키마를 비교한다.
2. **DDL은 롤백으로 먼저 시험한다.** PostgreSQL이면 마이그레이션까지 포함해서 트랜잭션 안에서 돌려 볼 수 있다.
3. **시크릿은 두 곳에 둔다.** 쓰는 곳(클러스터)과 백업(비밀번호 관리자). 한 곳뿐이면 서버와 함께 사라진다.
:::

배포 절차의 이 주의 사항은 `myworld-deploy` 스킬에도 적어 두었다.
