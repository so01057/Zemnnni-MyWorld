# MSA 사용자 인증 아키텍처 가이드 (Auth Architecture)

이 문서는 이 플랫폼에서 구축할 **[인증 서버 - API 게이트웨이 - 마이크로서비스]** 구조의 사용자 인증 및 인가(Authentication & Authorization) 시스템 설계와 데이터 흐름을 정의합니다. 

개발 착수 시 모든 개발자 및 AI는 이 구조를 바탕으로 구현해야 합니다.

---

## 1. 아키텍처 개요 (Architecture Overview)

우리는 시스템의 독립적인 확장성과 고성능 B2C 트래픽 제어를 위해 **게이트웨이 기반 토큰 검증 및 전파 아키텍처**를 채택합니다.

```text
[ 일반 Client (웹/앱) ]                   [ Admin UI (:5173) ]
    │                                            │
    │  Bearer JWT (Authorization 헤더)           │  accessToken (HttpOnly 쿠키)
    ▼                                            ▼
[ API Gateway (:8080) ]              [ myworld-auth (:8081) 직접 ]
    │  (A) X-User-* 헤더 세척                    │  (A) X-User-* 헤더 세척
    │  (B) JWT 서명/만료 검증                     │  (B) 쿠키 JWT 검증
    │  (C) X-User-Id, X-User-Role 주입           │  (C) X-User-Id, X-User-Role 주입
    │                                            │  (D) Spring Security 인가 체크
    ▼                                            ▼
[ Private Network (사설망) ]          [ Spring Security FilterChain ]
  ┌──────────────────────────────┐      └─ hasRole("ADMIN") 자동 체크
  │ Microservices                │
  │  - 사설망 격리               │
  │  - 헤더 기반 비즈니스 처리   │
  └──────────────────────────────┘
```

---

## 2. 레이어별 세부 역할 (Role of Layers)

### 2.1 인증 서버 (Authentication Server)
*   **핵심 역할:** 사용자 신원 검증 및 토큰 생명주기 관리
*   **기능 범위:**
    *   회원가입, 로그인 검증, 소셜 연동(OAuth2).
    *   **Access Token(JWT):** 만료 기간을 짧게(예: 30분) 설정하여 게이트웨이가 바로 파싱할 수 있는 대칭/비대칭 키 기반으로 생성.
    *   **Refresh Token:** 만료 기간을 길게(예: 2주) 설정하여 안전한 저장소(Redis)에 보관 및 토큰 재발급(Silent Refresh) 처리.
*   **DB 사용:** 사용자 계정 정보 데이터베이스에 접근하여 신원 조회.

### 2.2 API 게이트웨이 (API Gateway) - (보안 핵심 전방 방어)
*   **핵심 역할:** 시스템 단일 진입점 확보, 라우팅, 전역 토큰 검증 및 **헤더 인젝션 방어**
*   **기능 범위:**
    *   **외부 인젝션 헤더 강제 세척 (Header Sanitization):** 외부 클라이언트가 직접 헤더에 `X-User-Id`나 `X-User-Role`을 억지로 싣어 관리자 권한 등을 도용하려는 공격을 완전히 무력화하기 위해, **라우팅 전 최전방 필터에서 인입된 `X-User-*` 헤더를 통째로 강제 삭제(Strip / Sanitize)** 처리합니다.
    *   **Global Filter 토큰 검증:** 인증이 필요한 모든 API 라우트에 대해 헤더의 `Authorization: Bearer <JWT>` 토큰의 유효성(서명 검증, 위변조 방지, 만료일 체크)을 판단합니다.
    *   **컨텍스트 전파 (Header Propagation):** 검증을 통과한 JWT 내의 Claims에서만 안전한 `userId` 및 `roles` 정보를 추출하여, 게이트웨이가 직접 신뢰할 수 있는 HTTP Header에 **`X-User-Id`**, **`X-User-Role`**을 덮어씌워 마이크로서비스로 전파합니다.

### 2.3 마이크로서비스 (Microservices)
*   **핵심 역할:** 비즈니스 서비스 로직 수행
*   **기능 범위:**
    *   **보안 단순화:** 인증에 대한 무거운 책임을 게이트웨이에게 위임했기 때문에 매우 가벼워집니다.
    *   게이트웨이가 싣어준 HTTP Header (`X-User-Id`, `X-User-Role`)를 기반으로 내부 스프링 시큐리티 컨텍스트를 즉시 구성하거나 아규먼트 리졸버(HandlerMethodArgumentResolver)를 이용해 로그인 유저 객체를 주입받아 비즈니스 처리를 수행합니다.

---

## 3. 인증 처리 데이터 흐름 (Auth Data Flow Sequence)

```text
클라이언트                 API 게이트웨이             인증 서버              마이크로서비스
   │                            │                         │                       │
   │ 1. /auth/login (ID/PW) ────┼────────────────────────▶│                       │
   │                            │                         │                       │
   │ 2. 검증 완료 후 JWT 발급  ◀┼─────────────────────────│                       │
   │    (Access, Refresh Token) │                         │                       │
   │                            │                         │                       │
   │ 3. GET /api/v1/orders      │                         │                       │
   │    (With Access Token) ───▶│                         │                       │
   │                            │ 4. JWT 검증 및 복호화    │                       │
   │                            │    Claims 추출 (userId) │                       │
   │                            │                         │                       │
   │                            │ 5. GET /api/v1/orders ──┼──────────────────────▶│
   │                            │    (Header: X-User-Id)  │                       │ 6. X-User-Id 기반
   │                            │                         │                       │    주문 등록 처리
   │                            ◀─────────────────────────┼───────────────────────│
   │ 7. 결과 성공 응답 (200 OK)  │                         │                       │
```

---

## 4. 사용자(User), 인증(Auth), 권한(Role) 데이터 모델링 (RDB ERD 예시)

사용자 계정과 권한 등급을 분산 환경에서 안전하게 제어하기 위한 데이터베이스 테이블 모델링 설계입니다. 

**전사 식별자 표준 정책에 따라, 모든 기본키(PK)와 참조키(FK)는 26자리 소문자 문자열 규격인 `VARCHAR(26)` (ULID) 타입을 필수 적용합니다.**

```text
  [ User (사용자 테이블) ]
  ┌─────────────────┬──────────────────┐
  │ PK  │ id        │ VARCHAR(26)      │  <-- ULID 식별자 채용
  │     │ login_id  │ VARCHAR(50)      │
  │     │ password  │ VARCHAR(100)     │
  │     │ nickname  │ VARCHAR(50)      │
  │     │ status    │ VARCHAR(20)      │  <-- ACTIVE, INACTIVE, BLOCKED 등
  │     │ creator   │ VARCHAR(50)      │  <-- BaseModel 상속
  │     │ create_dt │ DATETIME         │  <-- BaseModel 상속
  │     │ modifier  │ VARCHAR(50)      │  <-- BaseModel 상속
  │     │ modify_dt │ DATETIME         │  <-- BaseModel 상속
  └─────┴───────────┴──────────────────┘
            │
            │ 1
            │
            │ 1..N
  [ UserRole (매핑 테이블) ]
  ┌─────────────────┬──────────────────┐
  │ PK  │ id        │ VARCHAR(26)      │  <-- ULID 식별자 채용
  │ FK  │ user_id   │ VARCHAR(26)      │  <-- FK 역시 VARCHAR(26) (ULID) 맵핑
  │ FK  │ role_id   │ VARCHAR(26)      │  <-- FK 역시 VARCHAR(26) (ULID) 맵핑
  └─────┴───────────┴──────────────────┘
            │
            │ 1..N
            │
            │ 1
  [ Role (권한 등급 테이블) ]
  ┌─────────────────┬──────────────────┐
  │ PK  │ id        │ VARCHAR(26)      │  <-- ULID 식별자 채용
  │     │ role_name │ VARCHAR(50)      │  <-- ROLE_USER, ROLE_PREMIUM, ROLE_ADMIN 등
  │     │ desc      │ VARCHAR(100)     │
  └─────┴───────────┴──────────────────┘
```

### 4.1 역할 기반 권한 제어(RBAC)와 서비스 세부 인가 분리 원칙
*   **역할 (Role) ──▶ 중앙 집중 관리 (인증 서버 전담):** B2C 유료 멤버십 상품 등급이나 전반적인 가입 유형(`ROLE_USER`, `ROLE_PREMIUM`, `ROLE_ADMIN`)은 인증 서버에서 관리하고 토큰을 통해 마이크로서비스로 전파합니다.
*   **세부 권한 (Fine-grained Authorization) ──▶ 각 서비스 분산 제어:** 
    *   해당 역할에 따른 기획/비즈니스 세부 제약 사항(예: "Premium 등급은 포트폴리오를 최대 10개까지 생성 가능하지만, Free 등급은 1개만 생성 가능")은 각 마이크로서비스 비즈니스 레이어에서 직접 담당하여 분산 처리합니다.
    *   이를 통해 서비스 간 결합도를 낮추고 비즈니스 규칙 변경의 민첩성을 확보합니다.

---

## 5. 실시간 인가(Authorization) 및 헤더 인젝션(Injection) 원천 차단 방안

외부 클라이언트가 가짜 헤더(`X-User-Id` 등)를 억지로 작성하여 우회 침투하려는 위협에 대처하기 위해 아래의 **네트워크 및 애플리케이션 이중 방어선**을 구축합니다.

### 5.1 방어선 1: 사설망 격리 (VPC Network Isolation)
*   외부 인터넷(Public Internet)에 문이 열려 있는 유일한 중개소는 오직 **API 게이트웨이** 한 대뿐입니다.
*   포트폴리오 분석 서비스, 알림 서비스 등 모든 실제 백엔드 마이크로서비스들은 외부망에서 직접 도달할 수 없는 **VPC 내부 사설망 (Private Subnet)**에 격리되어 실행됩니다.
*   외부 공격자가 다이렉트로 개별 마이크로서비스에 HTTP 요청을 전송하는 루트는 완벽하게 차단됩니다.

### 5.2 방어선 2: 서비스는 게이트웨이가 넣은 헤더만 믿는다

> **2026-12 변경:** 예전에는 어드민 UI가 auth(:8081)에 직접 붙는다고 보고 auth에 `JwtCookieFilter`를 두어 `accessToken` 쿠키의 JWT를 auth가 직접 검증했다. 실제로는 운영 어드민 UI도 게이트웨이(`api.zemnnni.com`)를 거쳐 Bearer로 호출했고, auth 백엔드는 ClusterIP라 클러스터 밖에서 직접 닿을 수 없었다. 그래서 필터와 `accessToken` 쿠키 발급을 없앴다.

JWT 검증은 게이트웨이만 한다. 어드민 UI를 포함한 모든 클라이언트가 같은 길로 들어온다.

```text
[ 모든 UI (어드민 포함) ]
    │  Authorization: Bearer <JWT>
    ▼
[ myworld-gateway ]  HeaderSanitizer → JwtAuthorizationFilter (서명·만료·로그아웃 마커 검증, X-User-* 주입)
    ▼
[ myworld-auth / portfolio / invest / plan ]  (ClusterIP, 외부에서 직접 접근 불가)
  ┌─────────────────────────────────────────────────────┐
  │ 1. HeaderAuthenticationFilter                       │
  │    - 게이트웨이가 넣은 X-User-Id, X-User-Role로       │
  │      SecurityContext Authentication 등록              │
  │ 2. Spring Security FilterChain                      │
  │    - 경로별 인가                                     │
  │ 3. Controller → Service                             │
  └─────────────────────────────────────────────────────┘
```

- 로그아웃은 게이트웨이가 넣어 준 `X-User-Id`로 사용자를 식별하고, 토큰이 없거나 무효면 리프레시 토큰 쿠키로 찾는다.
- 세션 연장은 HttpOnly `refreshToken` 쿠키(`/api/v1/auth/silent`)가 맡는다. 액세스 토큰은 응답 본문으로만 받아 Bearer로 보낸다.
- 게이트웨이 밖에서 `JwtUtils.parseAndValidateToken`을 부르면 lint(`jwt-verify-only-in-gateway`)가 막는다.

### 5.3 방어선 3: 게이트웨이 헤더 세척 필터 (Header Sanitizer Filter)
*   게이트웨이는 클라이언트 요청을 하위 마이크로서비스로 포워딩(라우팅)하기 바로 직전 단계에서 아래 필터 룰을 적용합니다.
*   **세척 룰:** 클라이언트의 원래 HTTP 헤더 중 `X-User-Id`, `X-User-Role` 등 **`X-User-`로 시작하는 모든 외부 유입 커스텀 헤더를 일괄적으로 강제 삭제(Strip)** 처리합니다.
*   **덮어쓰기 룰:** 세척 후, 오직 게이트웨이의 JWT 디코딩 검증 통과 필터에서 서명이 검증된 진짜 토큰의 Claims 값만 추출하여 `X-User-Id` 및 `X-User-Role`로 새롭게 작성(Override)하여 내부 망으로만 쏘아 보냅니다.
*   이 이중 보안 필터 구조를 통해 외부 헤더 위변조 인젝션 공격은 100% 원천 방어됩니다.

---

## 6. 멀티 프론트엔드 SSO 자동 로그인 및 통합 로그아웃 흐름

이 플랫폼은 auth-ui-web/invest-ui-web/portfolio-ui-web/plan-ui-web/admin-ui-web 등 **서로 다른 origin을 가진 여러 프론트엔드 앱**으로 구성되어 있다. 브라우저의 `localStorage`는 origin별로 완전히 격리되므로, 위 2~5장의 "JWT 하나로 게이트웨이를 통과" 모델만으로는 "한 서비스에 로그인하면 나머지 서비스도 자동으로 로그인/로그아웃되는" SSO 경험을 만들 수 없다. 이 장은 그 격차를 메우기 위한 실제 흐름을 정의한다.

### 6.1 SSO 자동 로그인 (Silent Auth) 흐름

```text
[각 서비스 UI (invest/portfolio/plan/admin)]
    │ accessToken 없음 → auth-ui-web으로 리다이렉트 (?redirect_uri=원래 주소)
    ▼
[auth-ui-web]
    │ POST /api/v1/auth/silent  (credentials: include → HttpOnly SSO 쿠키 자동 첨부)
    ▼
[myworld-auth] AuthController.silent() → AuthService.silentAuth()
    │ 쿠키 JWT 검증 → 유저 활성 여부 재확인 → 새 JWT 재발급 (매번 새로 서명, iat도 갱신)
    ▼
[auth-ui-web] → redirect_uri 로 브라우저 리다이렉트 (주소에 토큰을 붙이지 않는다)
    ▼
[각 서비스 UI] 스스로 POST /api/v1/auth/silent 를 불러 토큰을 받아 메모리에 둔다
```

2026-12-23(T-58c)부터 auth-ui는 돌려보내는 주소에 `?accessToken=`을 붙이지 않는다. 주소의 토큰이 화면 서버 접근 로그, 브라우저 기록, Referer에 남기 때문이다. 각 서비스 UI는 먼저 스스로 silent를 부르고, 서버가 분명히 거절할 때만 auth-ui로 간다. 답을 확인하지 못하면 보내지 않고 다시 시도 안내를 보인다. 돌아온 직후의 silent가 또 거절되면 다시 보내지 않고 안내를 보인다. 자세한 흐름과 조건은 [jwt-security.md](jwt-security.md) 4.4에 있다.

**핵심 특성:** 이 흐름을 서비스마다(invest 진입, portfolio 진입 등) 각각 거치기 때문에, 한 유저가 여러 서비스를 열어두면 **서비스별로 서로 다른 JWT 문자열**(서명은 같은 키지만 `iat`/발급 시각이 다름)을 각자 들고 있게 된다. §6.2의 로그아웃 설계는 이 특성을 전제로 한다.

### 6.2 통합 로그아웃 (모든 서비스 즉시 무효화)

과거에는 "로그아웃"이 **그 요청을 보낸 서비스 자신의 localStorage 토큰**과 **auth-ui의 SSO 쿠키**만 지웠기 때문에, 이미 열려있는 다른 서비스 탭은 자신의 JWT가 만료되기 전(최대 1시간)까지 로그인 상태가 유지되는 문제가 있었다. 지금은 아래와 같이 **유저 단위로 전 서비스를 동시에 무효화**한다.

```text
[서비스 UI] 로그아웃 버튼
    │ POST /api/v1/auth/logout  (Authorization: Bearer <자신의 accessToken>, credentials: include)
    ▼
[myworld-auth] AuthController.logout()
    │ Bearer 토큰에서 userId 추출 → AuthService.logout(userId)
    │ Redis: SET auth:logout:{userId} = 현재시각  (TTL = 토큰 최대 수명 1시간)
    │ (+ 기존과 동일하게 SSO 쿠키도 즉시 만료)
    ▼
[API 게이트웨이] JwtAuthorizationFilter — 이후 들어오는 모든 요청마다
    │ JWT 서명/만료 검증 통과 후, Redis에서 auth:logout:{userId} 조회
    │ 토큰의 iat ≤ 로그아웃 시각  →  아직 만료 전이라도 401 즉시 차단
    ▼
다른 서비스 탭에 남아있던 JWT도 다음 요청부터 즉시 거부됨
```

*   상세 구현/키 설계 근거는 `docs/explanation/jwt-security.md` §2.1 참고.
*   인프라: `k8s/23-redis.yaml` (ClusterIP 전용, auth·gateway 공유).
*   현재 invest/portfolio/admin의 로그아웃 버튼은 이 흐름을 사용하도록 연동 완료. **plan-ui-web은 아직 로그아웃 버튼 자체가 없어 이 흐름과 무관** — 별도 UI 작업 필요.
