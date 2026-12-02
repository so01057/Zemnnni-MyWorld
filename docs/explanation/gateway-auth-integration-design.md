# 구글 스타일 API 게이트웨이 및 포트폴리오 서비스 인증/인가 통합 설계서

> [!NOTE]
> 본 설계서는 Google Identity-Aware Proxy(IAP) 아키텍처와 Zanzibar 데이터 소유권 기반 세부 인가 모델을 참조하여, `myworld` 플랫폼의 인증 및 인가 흐름을 통합 설계한 문서입니다.

---

## 1. 아키텍처 개요 (Architecture Overview)

`myworld` 통합 플랫폼은 외부 인터넷 경계에 위치한 **API Gateway**가 사용자의 신원 검증(인증, Authentication)을 전담하고, 내부 망의 **개별 마이크로서비스**가 요청의 권한 판정(인가, Authorization)을 분산 처리하는 **Identity-Aware Proxy (IAP)** 보안 모델을 채택합니다.

```mermaid
sequenceDiagram
    autonumber
    actor Client as 클라이언트 (React Web)
    participant Gateway as API 게이트웨이 (8080)
    participant Auth as 인증 서비스 (8081)
    participant Portfolio as 포트폴리오 서비스 (8082)
    participant DB as 원격 PostgreSQL (15432)

    Client->>Gateway: POST /api/v1/auth/login (인증 요청)
    Gateway->>Auth: 라우팅 위임 (POST /api/v1/auth/login)
    Auth->>DB: 사용자 정보 조회 및 비밀번호 대조 (DelegatingPasswordEncoder)
    DB-->>Auth: 사용자 정보 리턴
    Auth-->>Client: JWT 토큰 발급 (userId, role 포함)

    Note over Client, Gateway: 이후 모든 보호된 리소스 요청 시 Authorization Header (Bearer JWT) 동반

    Client->>Gateway: GET /api/v1/portfolios/{id} (JWT 포함)
    Note over Gateway: HeaderSanitizerFilter: 외부 위조 X-User-* 헤더 강제 세척
    Note over Gateway: JwtAuthorizationFilter: JWT 서명/만료 유효성 검증
    Gateway->>Portfolio: 라우팅 위임 (X-User-Id, X-User-Role 헤더 주입)
    
    Note over Portfolio: PortfolioService: 전달받은 X-User-Id와 자산 Owner ID 대조 (세부 인가)
    Portfolio->>DB: 포트폴리오 상세 조회
    DB-->>Portfolio: 포트폴리오 데이터 리턴
    Portfolio-->>Gateway: DTO 가공 완료 데이터 반환 (Thin Client 데이터 포맷팅 완료)
    Gateway-->>Client: 200 OK (가공 완료된 JSON 데이터 반환)
```

---

## 2. 세부 설계 및 구성 요소 (Detailed Components)

### 2.1 API Gateway 보안 레이어 (Google IAP 모방)
*   **역할**: 게이트웨이(`myworld-gateway`)는 내부 마이크로서비스의 보안 방화벽 역할을 수행합니다.
*   **HeaderSanitizerFilter (최전방 위조 차단)**:
    *   외부 공격자가 임의로 HTTP 헤더에 `X-User-Id` 또는 `X-User-Role`을 삽입하여 권한을 위조하려는 인젝션 시도를 완벽히 차단합니다.
    *   유입되는 즉시 해당 헤더들을 강제로 제거(Sanitize)합니다.
*   **JwtAuthorizationFilter (인증 위임)**:
    *   `Authorization: Bearer <JWT>` 헤더가 없거나 토큰 서명/만료일이 올바르지 않으면 하위 마이크로서비스로 요청을 전파하지 않고 `401 Unauthorized`로 차단합니다.
    *   검증을 성공적으로 마친 JWT의 클레임에서 `Subject`(userId, ULID) 및 `role` 정보를 디코딩하여, 하위 마이크로서비스로 전파할 안전한 HTTP 헤더(`X-User-Id`, `X-User-Role`)를 다시 바인딩하여 위임합니다.

### 2.2 마이크로서비스 세부 인가 레이어 (Zanzibar 지향 데이터 소유권 검증)
*   **역할**: 개별 마이크로서비스(`myworld-portfolio` 등)는 API 게이트웨이가 주입한 `X-User-Id`와 `X-User-Role` 헤더를 100% 신뢰(Trusted Context)하고 비즈니스 수준의 권한 검증에만 전념합니다.
*   **소유권 기반 미세 인가 (Fine-grained Authorization)**:
    *   자산 및 개인정보와 같이 민감한 도메인은 데이터베이스 조회 결과인 엔티티 내 `userId` 소유자 값과, 요청 헤더로 위임받은 `X-User-Id`가 정확히 대조되는지 검사합니다.
    *   일치하지 않는 경우 `403 Forbidden` 예외를 즉각 발생시켜 자원 접근을 차단합니다.
*   **관리자 인가 우회 (Admin Bypass)**:
    *   요청 헤더 `X-User-Role`이 `ADMIN` 또는 `ROLE_ADMIN`인 경우에는 본인 소유의 리소스가 아니더라도 관리 목적의 조회가 가능하도록 예외 인가를 처리하여 관리자 운영 기능을 제공합니다.

### 2.3 Thin Client & 서버 주도 UI 데이터 포맷팅 정책
*   프론트엔드 컴포넌트는 수신한 데이터를 결함 없이 그대로 화면에 그리는 역할에만 집중해야 합니다.
*   소수점 처리, 백분율 계산, 날짜 포맷팅(예: `yyyy-MM-dd HH:mm:ss`), 가격 금액 단위 3자리 쉼표 표기(예: `50,000,000`) 등 모든 가공 연산은 백엔드 서비스의 DTO 변환 시점(`PortfolioDetailResponse`, `PortfolioResponse`)에서 완전하게 처리한 후 최종 문자열(`String`) 형태로 프론트엔드로 전달합니다.

---

## 3. 포트폴리오 서비스 API 명세 및 흐름 예시

### 3.1 포트폴리오 상세 조회 (GET `/api/v1/portfolios/{id}`)
1.  **클라이언트**: `Authorization: Bearer <token>` 헤더를 담아 API 게이트웨이(8080)의 `/api/v1/portfolios/01h8x1234567890abcdefghijk`로 요청.
2.  **API 게이트웨이**: JWT 검증 후 `X-User-Id: 01h8user9999999999abcdefgh` 및 `X-User-Role: USER` 헤더를 포함하여 포트폴리오 서비스(8082)로 포워딩.
3.  **포트폴리오 서비스**:
    *   `PortfolioDao.findById("01h8x1234567890abcdefghijk")`를 수행하여 해당 포트폴리오 엔티티 획득.
    *   엔티티의 `userId`(`01h8owner8888888888abcdefg`)와 헤더 `X-User-Id`(`01h8user9999999999abcdefgh`)를 비교.
    *   서로 다르고 역할이 `ADMIN`이 아니므로 `403 Forbidden` 에러 반환.
    *   만약 일치한다면, 최종적으로 날짜와 총금액이 포맷팅된 DTO(`PortfolioDetailResponse`)를 빌드하여 반환.

---

## 4. 보안 및 예외 처리 아키텍처

### 4.1 에러 응답 공통 표준
플랫폼 내의 모든 마이크로서비스는 동일한 형태의 에러 응답 JSON 포맷을 유지하여 클라이언트 단의 통일된 에러 핸들링을 보장합니다.

```json
{
  "success": "N",
  "error": {
    "code": "ERR_FORBIDDEN",
    "message": "해당 자원에 대한 접근 권한이 없습니다."
  }
}
```

### 4.2 주요 예외 상태 코드 매핑

| HTTP Status | 발생 사유 | 대응 방안 |
|---|---|---|
| **401 Unauthorized** | JWT 토큰 누락, 위조, 만료 또는 서명 불일치 | 게이트웨이 단에서 차단하며 로그인 화면으로 강제 리다이렉트 유도 |
| **403 Forbidden** | 토큰은 유효하나 타인 소유의 리소스에 접근 또는 승인되지 않은 역할 등급 | 리소스 소유권 및 역할 권한 재검토 메시지 반환 |
| **404 Not Found** | 리소스가 존재하지 않거나 이미 완전 삭제된 데이터 접근 시도 | 리소스 식별자 유효성 재검토 유도 |
| **500 Internal Error** | 플랫폼 데이터베이스 장애 또는 예상치 못한 런타임 시스템 예외 | 로그 트래킹용 ID 반환 및 관리자 문의 유도 |

---

## 5. 사용자 개인화 설정(Preferences) 분산 관리 설계 (Database-per-Service 적용)

플랫폼의 무한 확장성을 확보하고 마이크로서비스 간 느슨한 결합(Loosely Coupled)을 달성하기 위해, **사용자 설정 데이터는 각 마이크로서비스가 필요한 정보만 각자의 DB에 격리하여 저장하는 분산 데이터 관리 패턴**을 채택합니다.

```mermaid
graph LR
    subgraph Client [클라이언트 레이어]
        UI[React / RN App]
    end
    subgraph Gateway [API Gateway]
        GW[Gateway]
    end
    subgraph MSA [마이크로서비스 레이어]
        Auth[Auth 서비스]
        Portfolio[Portfolio 서비스]
    end
    subgraph Database [데이터베이스 레이어]
        AuthDB[(Auth DB - user_preferences)]
        PortDB[(Portfolio DB - portfolio_preferences)]
    end

    UI -->|API 호출| GW
    GW -->|글로벌 인증 및 인젝션| Auth
    GW -->|글로벌 인증 및 인젝션| Portfolio
    Auth -->|1:1 글로벌 설정 저장| AuthDB
    Portfolio -->|1:1 도메인 특화 설정 저장| PortDB
```

### 5.1 공통 글로벌 설정 (Global Preferences)
*   **보관 모듈**: `myworld-auth`
*   **테이블**: `user_preferences` (1:1 관계 분리)
*   **주요 대상 정보**: 다크모드 설정(`dark_mode_yn`), 글로벌 언어(`language`) 등 플랫폼 전역 UI 테마 설정.
*   **기본값 자동 생성**: 사용자가 가입(`POST /api/v1/users`)을 완료하는 시점에 `user_preferences` 레코드가 기본값(`dark_mode_yn='N'`, `language='ko'`)으로 자동 생성(Service Transaction 내 생성)됩니다.

### 5.2 도메인 특화 설정 (Domain-Specific Preferences)
*   **보관 모듈**: 해당 설정을 요구하는 마이크로서비스 (예: `myworld-portfolio` 포트폴리오 서비스)
*   **테이블 예시**: `portfolio_preferences` (소유자 회원 `user_id`를 외래키(FK) 또는 조인키로 지님)
*   **주요 대상 정보**: 특정 서비스 화면 내 정렬 순서, 기본 노출 통화(USD/KRW), 대시보드 커스텀 차트 위젯 배치 방식 등.
*   **장점**: 글로벌 인증 정보 이외의 도메인 맞춤형 UI 상태 데이터를 계정(Auth) DB에 억지로 집어넣지 않음으로써, 데이터베이스 모델링 병목을 방지하고 향후 서비스 추가 및 개별 변경 시 독립적 배포/갱신을 보장합니다.

### 5.3 신규 마이크로서비스 추가 시 개인화 설정 적용 가이드라인
신규 마이크로서비스(`myworld-xxxx`)를 플랫폼에 확장하고 해당 도메인의 사용자 개인화 설정을 개발할 때 아래의 표준 절차를 준수합니다.

1.  **설정 데이터 격리 (Database-per-Service)**
    *   신규 서비스 고유의 사용자 설정 정보(예: 정렬 순서, 필터 조건, 커스텀 위젯 정보 등)는 반드시 해당 서비스가 직접 관리하는 전용 데이터베이스 테이블(`xxxx_preferences`)에 저장합니다.
    *   `myworld-auth` 서비스의 `user_preferences` 테이블은 전역적인 기본 속성(다크모드 여부, 언어 등)에 한해서만 사용하며, 도메인 특화 설정을 담는 용도로 무단 확장하지 않습니다.
2.  **테이블 설계 표준**
    *   설정 테이블은 사용자의 고유 ID(`user_id`, VARCHAR/ULID)를 주키(PK) 또는 유니크 키(UK)로 지정하여 각 사용자당 1:1 관계의 격리된 설정을 보장합니다.
    *   물리적 무결성 제약조건(FK)은 마이크로서비스 간 DB가 완전히 격리되어 있으므로 설정하지 않으며, 비즈니스 로직 및 API Gateway에서 유효성이 검증된 `X-User-Id`를 기준으로 조회/매핑을 수행합니다.
3.  **인증 정보 수신 및 인가 처리**
    *   클라이언트로부터의 요청 시 API 게이트웨이(`myworld-gateway`)가 JWT 토큰을 해독해 HTTP Header에 `X-User-Id`를 안전하게 바인딩하여 주입해 줍니다.
    *   신규 서비스 컨트롤러는 해당 `X-User-Id`를 `@RequestHeader("X-User-Id")`로 받아 로직에 주입하며, 타인의 설정 정보를 무단 조회/수정하지 못하도록 데이터 소유권(Zanzibar 아키텍처) 기반 검증을 거칩니다.
4.  **설정 조회 시 기본값 처리 전략 (On-demand Initialization)**
    *   새로운 서비스가 추가되었을 때, 기존 사용자가 신규 서비스를 최초 조회하는 시점에는 설정 테이블에 레코드가 존재하지 않을 수 있습니다.
    *   이를 방지하기 위해 신규 서비스 내 설정 조회 로직은 다음과 같이 처리합니다:
        *   `xxxx_preferences`에서 `user_id`로 조회 시 데이터가 없으면, 에러를 반환하지 않고 기본값(Default Value) 객체를 가공하여 리턴합니다.
        *   사용자가 처음으로 설정을 변경(PUT)하여 저장하는 시점에 `xxxx_preferences` 레코드를 온디맨드로 인서트(Insert)하여 영속화합니다.
5.  **API 엔드포인트 표준 명명법**
    *   모든 서비스는 자신들의 설정 제어를 위해 아래와 같은 표준 API 경로를 구현해야 합니다.
        *   설정 조회: `GET /api/v1/xxxx/preferences`
        *   설정 갱신: `PUT /api/v1/xxxx/preferences`

---

## 6. 미인증 사용자(Guest) 및 공통 로그인/가입 유도 정책 (Guest Access & Authentication Directives)

모든 플랫폼 내 마이크로서비스 및 웹 프론트엔드는 비회원 또는 미인증(Guest) 사용자에 대한 접근 유연성을 확보하고, 개인화 기능 접근 시 자연스럽게 가입/로그인을 유도하도록 다음 공통 UI/UX 및 아키텍처 규칙을 적용합니다.

### 6.1 기본 화면의 미인증 조회 허용 (Guest Mode)
*   사용자가 로그인하지 않은 미인증 상태(AccessToken 미보유)에서도 서비스의 기본 레이아웃 및 조회 가능한 화면(예: 포트폴리오 메인 대시보드, 템플릿 목록 등)은 에러 없이 부드럽게 렌더링되어야 합니다.
*   비로그인 상태에서는 로컬 스토리지 또는 인메모리(Temporary) 객체를 통해 간이 기능을 체험해 볼 수 있도록 처리하여 사용자의 진입 장벽을 최소화합니다.

### 6.2 마이페이지 및 쓰기/변경 기능의 인증 통제
*   마이페이지, 개인 설정 변경(다크모드 클라우드 동기화 등), 본인 소유의 리소스 등록(POST)/수정(PUT)/삭제(DELETE)와 같은 **회원 정보 기반의 비공개 데이터 및 변경 작업(CUD)** 영역을 "인증 전용 영역"으로 명확히 구분 및 통제합니다.
*   미인증 상태로 해당 기능에 진입하거나 트리거 버튼을 클릭하는 경우, 시스템 오류나 예기치 않은 오작동 대신 **명시적인 경고 및 로그인 유도 플로우**를 실행합니다.

### 6.3 로그인 유도 사용자 시나리오 (Alert -> Redirect/Auth Modal)
1.  **비인가 인지 및 경고**: 유저가 인증 전용 영역에 접근하거나 변경 작업을 시도할 시, *"로그인 후 사용하실 수 있는 서비스입니다. 로그인하시겠습니까?"* 와 같은 직관적이고 친절한 다이얼로그(Alert 또는 토스트/모달)를 제공합니다.
2.  **인증 유도 및 가입 리다이렉트**: 사용자가 확인을 클릭할 시, 플랫폼 공통 인증 서비스 화면(예: 포트 5173의 `myworld-auth-ui-web` 로그인/가입 페이지)으로 사용자의 화면을 자연스럽게 전송합니다.
3.  **세션 복원 (Return URI)**: 로그인을 성공적으로 마친 후에는 원래 탐색 중이던 서비스 화면(예: 포트폴리오 관리 화면)으로 돌아와 작업 흐름이 끊기지 않도록 로그인 요청 시 리다이렉션 URL 파라미터(예: `?redirect_uri=...`)를 함께 동반하여 보냅니다.

### 6.4 API Gateway 및 백엔드 예외 조율
*   게이트웨이(`myworld-gateway`)는 조회성 공개 API(예: `GET /api/v1/portfolios`)에 대해서는 비인증 요청이라도 즉시 `401 Unauthorized`로 차단하지 않고 백엔드로 라우팅 위임합니다.
*   백엔드 마이크로서비스는 `X-User-Id` 헤더가 없는 경우 Guest Context로 인식해 일반 기본 조회 데이터만 리턴합니다.
*   프라이빗 변경 API 호출 시 게이트웨이 및 백엔드가 반환하는 `401 Unauthorized` 공통 에러 응답에 대해 프론트엔드가 전역 인터셉터(HTTP Interceptor)를 두어 캐치하고, 위 로그인 유도 시나리오(6.3)를 일괄적으로 기동하도록 공통 구현합니다.



