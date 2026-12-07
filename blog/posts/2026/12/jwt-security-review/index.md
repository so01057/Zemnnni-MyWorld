---
title: "JWT 보안 점검: 이미 된 것과 남은 위험 여섯 가지"
slug: jwt-security-review
date: 2026-12-08
category: architecture
tags: [auth, jwt, security, xss, csp]
series: myworld-platform
seriesOrder: 2
summary: "브라우저가 들고 있는 JWT는 탈취될 수 있다. myworld가 이미 막고 있는 것과, 아직 남은 위험을 우선순위대로 정리했다."
pr: 26
---

JWT는 가진 사람이 곧 그 사용자다. 그래서 목표는 탈취를 어렵게 하고, 탈취되더라도 짧게 끝나게 하는 것이다.

이 글은 myworld 코드를 직접 읽고 점검한 결과다. 코드는 고치지 않았고, 할 일을 정리했다.

## 토큰은 어디에 있나

```mermaid
flowchart LR
    subgraph browser[브라우저]
        at["access token<br/>화면 메모리"]
        rt["refresh token<br/>HttpOnly 쿠키"]
    end
    at -- "요청마다 Bearer" --> gw[게이트웨이]
    rt -- "만료되면 silent 재발급" --> auth[auth]
    auth -- "새 access token" --> at
```

서버는 로그인 상태를 저장하지 않는다. 예외는 로그아웃 시각 하나로, Redis에 남겨 두고 게이트웨이가 토큰 발급 시각과 비교한다.

## 이미 되어 있는 것

| 보호 장치 | 막는 것 |
|---|---|
| access token을 메모리에만 둔다 | localStorage를 읽어 가는 공격 |
| refresh 쿠키 `HttpOnly`, `Secure`, `SameSite=Strict` | 스크립트로 쿠키 읽기, HTTP 전송, 다른 사이트에서 보낸 요청 |
| refresh token 회전과 재사용 감지 | 훔친 refresh token을 계속 쓰기 |
| 로그아웃 시각 이전 토큰 일괄 무효화 | 로그아웃 뒤에도 살아 있는 토큰 |
| 서명 키는 auth와 게이트웨이에만 | 서비스 하나가 털려 키가 새는 것 |

:::callout{type=tip}
refresh token 재사용 감지에는 30초 유예가 있다. 탭 두 개가 동시에 재발급을 요청하면 하나가 "재사용"으로 오해받아 로그아웃되는 일을 막기 위해서다.
:::

## 남은 위험 (큰 것부터)

:::steps
1. **XSS 대비가 없다.** 화면에 악성 스크립트가 끼면 메모리의 토큰을 꺼내거나 사용자 대신 API를 부를 수 있다. CSP(Content-Security-Policy) 헤더가 아직 없다.
2. **SSE 요청은 토큰을 URL에 싣는다.** `EventSource`는 헤더를 못 붙여서 `?access_token=`을 쓴다. URL은 접근 로그에 남는다.
3. **클러스터 안에서는 헤더 위조가 된다.** NetworkPolicy가 없어서 다른 pod가 서비스를 직접 부를 수 있다.
4. access token 수명이 기본 60분이다.
5. refresh 쿠키가 모든 경로에 붙어 나간다(`path=/`).
6. 서명 키가 대칭 키 하나다. 새면 누구 토큰이든 만들 수 있다.
:::

## 무엇을 하면 되나

| 위험 | 대응 |
|---|---|
| XSS | nginx나 Traefik에서 CSP 헤더 추가. 효과가 가장 크다 |
| SSE 쿼리 토큰 | 수명이 아주 짧은 일회용 스트림 토큰, 또는 로그에서 쿼리 가리기 |
| 내부 위조 | 백엔드는 게이트웨이 pod에서 온 요청만 받도록 NetworkPolicy |
| 토큰 수명 | 15~30분. silent refresh가 있어 사용자는 차이를 못 느낀다 |
| 쿠키 경로 | `/api/v1/auth`로 좁히기 |
| 대칭 키 | 운영 서버를 옮길 때 키 교체 검토. 모든 사용자가 한 번 다시 로그인한다 |

:::callout{type=note}
이 점검은 Java든 Go든 똑같이 적용된다. 대부분 게이트웨이, auth, 화면 쪽 설정이라 서비스 언어와 상관없다.
:::

## 정리

- 토큰 저장과 refresh 회전은 이미 잘 되어 있다.
- 가장 큰 구멍은 CSP가 없다는 것, 다음은 URL에 실리는 SSE 토큰이다.
- 자세한 표는 저장소의 `docs/explanation/jwt-security.md` 4장에 있다.
