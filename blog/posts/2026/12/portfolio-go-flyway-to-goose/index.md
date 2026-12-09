---
title: "portfolio를 Go로 옮기며 Flyway 이력을 goose로 넘긴 방법"
slug: portfolio-go-flyway-to-goose
date: 2026-12-09
category: go-study
tags: [go, goose, flyway, postgresql, migration]
series: go-intro
seriesOrder: 3
summary: "운영 중인 Java 서비스를 Go로 바꾸면 DB에는 Flyway 이력이 남아 있다. 같은 SQL을 goose 파일로 옮기고, 기동할 때 한 번만 Flyway 이력을 goose 이력으로 옮기게 했다."
---

블로그에 이어 두 번째 Go 서비스로 portfolio를 옮겼다. 처음부터 Go로 만든 블로그와 달리 portfolio는 이미 운영 DB가 있다. 그 DB에는 Java 서비스의 Flyway가 V1~V6을 적용한 기록이 남아 있다.

## 왜 Flyway를 그대로 쓰지 않았나

Flyway는 Java 라이브러리다. Spring Boot에서는 앱이 뜰 때 자동으로 돌았지만, Go 바이너리 안에는 넣을 수 없다. 계속 쓰려면 k8s init container로 Flyway 이미지를 따로 띄워야 한다.

:::compare
| | goose로 전환 | Flyway 유지 |
|---|---|---|
| 실행 위치 | Go 앱 안, 기동할 때 | 별도 init container |
| 이미지 | 바이너리 하나 | JVM이 든 Flyway 이미지 추가 |
| blog와 방식 | 같다 | 다르다 |
| 전환 비용 | 기존 이력을 한 번 옮긴다 | 없다 |
:::

Go로 옮기는 목적이 가볍고 단순한 서비스인데, 마이그레이션 때문에 JVM을 다시 붙이면 그 이점이 줄어든다. 그래서 goose를 택했다.

## 같은 SQL, 다른 이력 테이블

goose 파일은 Flyway 파일과 **같은 SQL**이다. 이름만 `V4__indexes...sql`에서 `00004_indexes...sql`로 바꾸고, 맨 위에 `-- +goose Up`을 붙였다. `DO $$ ... $$` 블록은 goose가 세미콜론으로 자르지 않게 `StatementBegin`/`StatementEnd`로 감쌌다.

문제는 이력이다. 운영 DB에서 goose를 그냥 돌리면 이력 테이블이 비어 있어서 V1의 `CREATE TABLE`부터 다시 실행하다 실패한다.

## 한 번만 이력을 옮긴다

`go-common/pgdb`에 `AdoptFlyway`를 두었다. 기동할 때 goose보다 먼저 돈다.

:::steps
1. goose 이력 테이블(`pf_goose_db_version`)이 이미 있으면 아무것도 하지 않는다. 이미 옮긴 DB다.
2. `flyway_schema_history`도 없으면 빈 DB다. 아무것도 하지 않고 goose가 1번부터 전부 돌린다.
3. Flyway 이력만 있으면, Flyway가 **성공한** 버전만 goose 이력에 "적용됨"으로 적는다.
4. 그다음 goose가 그보다 새 버전만 돌린다.
:::

이 모든 작업을 한 트랜잭션 안에서 `pg_advisory_xact_lock`을 잡고 한다. 두 파드가 동시에 떠도 한쪽만 옮긴다. `flyway_schema_history`는 지우지 않았다. 스키마가 어떻게 여기까지 왔는지 보여 주는 기록이라서다.

:::callout{type=warn}
Flyway가 goose 파일보다 높은 버전까지 적용한 DB라면 옮기지 않고 멈춘다. 그 버전의 SQL을 goose가 모르기 때문이다. 조용히 넘어가면 [기준선이 숨긴 스키마 차이](/posts/flyway-baseline-drift)와 같은 일이 생긴다.
:::

통합 테스트는 이 상황을 그대로 만든다. 빈 DB에 스키마를 만든 뒤 goose 이력을 지우고, Flyway가 V5까지 성공하고 V6은 실패한 이력을 넣는다. 그다음 `Prepare`를 돌려 1~5는 기록만 하고 6만 실행되는지, 데이터는 그대로인지 확인한다.

## 같이 옮긴 공통 코드

portfolio, invest, plan은 같은 정회원·등급·접근 정책 구조를 쓴다. Java에서는 `myworld-common`의 자동 구성이 필터를 붙였다. Go에서는 `go-common/membership`의 `Guard`가 그 역할을 한다.

- 정책 행을 30초 캐시하고, 첫 번째로 맞는 정책의 접근 레벨을 쓴다.
- 경로에 `/admin` 세그먼트가 있으면 정책과 상관없이 관리자만 들어온다.
- 등급·접근 정책 관리 API와 가입·탈퇴 API도 함께 있어서, 서비스는 테이블 이름과 경로만 넘긴다.

경로 규칙은 Spring의 `AntPathMatcher` 문법(`/**`, `*`)으로 이미 DB에 저장돼 있다. 그래서 Go에서도 같은 문법을 읽는 작은 매처를 만들고, `/api/v1/portfolios/**`가 `/api/v1/portfolios` 자체에도 맞는 것처럼 Spring과 같은 결과가 나오는지 표 테스트로 고정했다.

:::callout{type=java-vs-go}
Spring의 `@CreatedDate`, `@LastModifiedBy`가 해 주던 감사 컬럼은 Go에서 서비스가 직접 채운다. JVM이 UTC로 돌았기 때문에 기존 행은 UTC 시각이다. Go도 `time.Now().UTC()`로 같은 기준을 지킨다.
:::

## 정리

- Java에서 Go로 바꿀 때 마이그레이션 SQL은 그대로 두고, 이력만 한 번 옮긴다.
- 옮길 때는 "이미 옮김", "빈 DB", "Flyway가 더 앞섬"을 모두 구분한다.
- 서비스마다 반복되는 정회원·접근 정책 코드는 공통 모듈로 모아, 다음 전환(plan, invest)에서는 테이블 이름만 넘기면 된다.
