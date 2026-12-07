---
title: "게이트웨이는 Spring, 서비스는 아무 언어: 헤더 기반 인증 흐름"
slug: gateway-header-auth
date: 2026-12-08
category: architecture
tags: [auth, jwt, gateway, spring-cloud-gateway, go]
series: myworld-platform
seriesOrder: 1
summary: "myworld는 JWT를 게이트웨이에서 한 번만 검증하고, 서비스에는 X-User-Id 헤더만 넘긴다. 그래서 서비스를 Go로 바꿔도 인증 코드를 다시 짤 필요가 없다."
---

myworld의 백엔드 서비스는 로그인 토큰(JWT)을 직접 보지 않는다. 게이트웨이가 토큰을 검증하고, 결과만 헤더로 넘긴다.

이 글은 그 흐름을 정리하고, 이 구조 덕분에 서비스를 Go로 바꿔도 되는 이유를 설명한다.

## 요청 하나가 지나가는 길

```mermaid
sequenceDiagram
    autonumber
    actor B as 브라우저
    participant G as 게이트웨이 (Spring Cloud Gateway)
    participant R as Redis
    participant S as 서비스 (Java 또는 Go)
    B->>G: Authorization: Bearer <JWT>
    G->>G: 외부에서 온 X-User-Id, X-User-Role 삭제
    G->>G: 서명, 만료 검증
    G->>R: 이 사용자의 마지막 로그아웃 시각?
    R-->>G: 시각 (없으면 빈 값)
    G->>S: X-User-Id, X-User-Role 붙여서 전달
    S-->>B: 응답
```

:::steps
1. 브라우저는 메모리에 든 access token을 `Authorization` 헤더에 실어 보낸다.
2. 게이트웨이의 `HeaderSanitizerFilter`가 가장 먼저 돌아 바깥에서 넣은 `X-User-*` 헤더를 지운다.
3. `JwtAuthorizationFilter`가 서명과 만료를 확인하고, Redis의 로그아웃 시각보다 먼저 발급된 토큰이면 막는다.
4. 통과하면 토큰 안의 사용자 ID와 역할을 헤더로 붙여 서비스에 넘긴다.
:::

## 왜 서비스는 JWT를 보지 않나

서비스가 JWT를 직접 검증할 수도 있다. 하지만 그러면 서명 키가 모든 서비스에 퍼진다.

:::compare
| | 게이트웨이만 검증 (지금) | 서비스마다 검증 |
|---|---|---|
| 서명 키 위치 | auth, 게이트웨이 두 곳 | 모든 서비스 |
| 서비스 코드 | 헤더 한 줄 읽기 | JWT 라이브러리, 키, 로그아웃 확인 |
| 언어를 바꿀 때 | 다시 짤 것 없음 | 검증 로직을 언어마다 다시 |
:::

저장소에는 이 규칙을 지키는 lint 규칙(`jwt-verify-only-in-gateway`)도 있다.

## 헤더는 위조할 수 있지 않나

헤더는 누구나 넣을 수 있다. 그래서 두 겹으로 막는다.

:::callout{type=warn}
첫째, 게이트웨이가 바깥에서 온 `X-User-*` 헤더를 무조건 지운다. 둘째, 백엔드 서비스는 `ClusterIP`라 클러스터 밖에서는 게이트웨이를 거치지 않고 닿을 수 없다. 남은 구멍은 클러스터 안에서의 직접 호출이고, NetworkPolicy로 막을 계획이다.
:::

## Go 서비스에서는

헤더를 읽어 요청 컨텍스트에 넣는 미들웨어 하나면 된다.

::::tabs
:::tab{label="Java (지금)"}
```java
String userId = request.getHeader("X-User-Id");
String role = request.getHeader("X-User-Role");
// HeaderAuthenticationFilter가 AuthUser로 바꿔 SecurityContext에 넣는다
```
:::
:::tab{label="Go"}
```go
func UserFromHeader(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        id := r.Header.Get("X-User-Id")
        role := r.Header.Get("X-User-Role")
        ctx := context.WithValue(r.Context(), userKey{}, User{ID: id, Role: role})
        next.ServeHTTP(w, r.WithContext(ctx))
    })
}
```
:::
::::

:::callout{type=java-vs-go}
Spring의 `OncePerRequestFilter`가 Go에서는 `func(http.Handler) http.Handler` 모양의 미들웨어다. 요청마다 값을 들고 다니는 `SecurityContext` 자리는 `context.Context`가 맡는다.
:::

## 그래도 서비스가 해야 하는 일

게이트웨이는 "누구인지"만 확인한다. "이 사람이 이걸 해도 되는지"는 서비스 몫이다.

| 위치 | 맡는 일 |
|---|---|
| 게이트웨이 | 누구인지 확인 |
| auth | 로그인, 토큰 발급 |
| 각 서비스 | 회원 여부, 등급, 관리자 경로, 내 데이터인지 확인 |

## 정리

- JWT 검증은 게이트웨이 한 곳에서만 한다. 서비스는 헤더만 믿는다.
- 헤더 위조는 게이트웨이의 헤더 삭제와 ClusterIP로 막는다.
- 그래서 서비스 언어를 바꿔도 인증은 그대로고, 권한 확인만 새 언어로 옮기면 된다.
