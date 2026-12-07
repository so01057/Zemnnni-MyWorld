---
title: "Spring 백엔드를 Go로 옮길까: 얻는 것과 잃는 것"
slug: go-migration-review
date: 2026-12-08
category: architecture
tags: [go, spring, migration, jvm]
series: go-intro
seriesOrder: 1
summary: "서비스 다섯 개를 Go로 다시 짜면 메모리는 줄지만 비용이 크다. 그래서 게이트웨이와 auth는 Spring으로 두고, 새 서비스(블로그)부터 Go로 시작하기로 했다."
---

myworld 백엔드를 Go로 옮길 수 있는지 코드를 읽고 따져 봤다. 결론은 "전부는 아니고, 경계에 맞춰 조금씩"이다.

## 지금 구조

```mermaid
flowchart LR
    gw[게이트웨이<br/>Spring Cloud Gateway] --> auth[auth<br/>Spring Security, OAuth2]
    gw --> pf[portfolio]
    gw --> inv[invest]
    gw --> pl[plan]
    gw -. 새로 .-> blog[blog<br/>Go]
```

게이트웨이와 서비스 사이 약속은 HTTP 헤더뿐이다([앞 글](/posts/gateway-header-auth) 참고). 그래서 서비스 하나만 언어를 바꿔도 나머지는 모른다.

## 서비스별 난이도

| 서비스 | 규모 | 기대는 Spring 기능 | 난이도 |
|---|---|---|---|
| portfolio | 약 2.4천 줄 | JPA, 헤더 인증 | 쉬움 |
| plan | 약 6.9천 줄 | JPA, 스케줄러 3개, 웹 푸시 | 보통 |
| invest | 약 6.8천 줄 | 증권사 연동, SSE, 암호화 | 보통~어려움 |
| auth | 약 4.5천 줄 | Spring Security, OAuth2 소셜 로그인 | 어려움 |
| 게이트웨이 | 약 300줄 | 선언적 라우트, 필터 | 쉬움, 하지만 잃는 게 큼 |

:::callout{type=warn}
auth는 Java로 두는 게 맞다. 로그인, 소셜 로그인, 토큰 발급이 모두 여기 있고, 하나라도 어긋나면 모든 서비스의 로그인이 깨진다.
:::

## 얻는 것과 잃는 것

:::compare
| | 얻는 것 | 잃는 것 |
|---|---|---|
| 메모리 | JVM 서비스 하나 수백 MB → Go 수십 MB | - |
| 기동 | 수 초 → 1초 미만 | - |
| 코드 | 빌드와 Dockerfile이 단순해짐 | JPA가 해 주던 감사 컬럼, 트랜잭션, 검증을 직접 |
| 도구 | - | lint, verify, 규칙 표를 두 언어로 유지 |
| 게이트웨이 | 메모리 | YAML 라우트, 익숙한 운영 경험 |
:::

새 운영 서버는 RAM이 15GB라 메모리가 급하지 않다. 그래서 메모리만 보고 전부 다시 짜는 건 남는 장사가 아니다.

## 그래서 정한 것

:::steps
1. 게이트웨이와 auth는 Spring으로 둔다.
2. 새 서비스인 블로그를 Go로 만들며 Go 공통 모듈(헤더 인증, 응답 형식, 탈퇴 이벤트)을 먼저 갖춘다.
3. 그 모듈로 portfolio처럼 작은 서비스부터 옮겨 본다.
4. 메모리가 실제로 부족해지면 그때 JVM 설정(메모리 상한)부터 손본다.
:::

:::callout{type=java-vs-go}
Spring에서는 `myworld-common`의 자동 구성이 필터, 응답 형식, 탈퇴 소비자를 알아서 붙였다. Go에는 자동 구성이 없어서, `main.go`에서 미들웨어와 소비자를 직접 이어 붙인다. 무엇이 언제 붙는지 코드에 다 보인다는 장점이 있다.
:::

## 정리

- 서비스 사이 약속이 헤더뿐이라 서비스 하나씩 언어를 바꿀 수 있다.
- 보안 핵심(게이트웨이, auth)은 Spring으로 둔다.
- 블로그가 첫 Go 서비스다. 이 시리즈는 그 과정을 따라간다.
