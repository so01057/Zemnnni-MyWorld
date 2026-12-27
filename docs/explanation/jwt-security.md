# 모바일/웹 크로스 플랫폼 JWT 보안 가이드 (JWT Security Guide)

이 문서는 단순 웹 브라우저 환경을 넘어 **모바일 앱(iOS / Android)** 환경까지 완벽히 대응하는 사용자 인증 시스템 구축을 위해, JWT(JSON Web Token)의 잠재적 취약점을 도출하고 이를 완벽하게 보완하기 위한 고도화된 보안 설계와 대응 방안을 제시합니다.

---

## 1. 모바일 앱 vs 웹 브라우저 토큰 저장 및 탈취 방지 전략

웹 브라우저와 모바일 앱은 해킹 공격(XSS, Reverse Engineering 등)에 노출되는 방식이 사뭇 다르기 때문에 클라이언트 환경에 맞춘 저장소 이원화 전략을 취해야 합니다.

### 1.1 크로스 플랫폼 저장소 표준 가이드

> **현재 상태 (2026-12):** 웹에서 HttpOnly 쿠키에 담는 것은 리프레시 토큰(`refreshToken`)뿐이다. 액세스 토큰은 응답 본문으로 받아 메모리·localStorage에 두고 Bearer로 게이트웨이에 보낸다. 예전의 `accessToken` 쿠키와 그것을 auth가 직접 검증하던 `JwtCookieFilter`는 없앴다(`auth-architecture.md` 5.2). 아래 표의 "어드민 UI 적용 완료"는 그 이전 상태다.

| 클라이언트 환경 | 사용 저장소 | 보안 장점 및 위협 대응 |
| :--- | :--- | :--- |
| **웹 브라우저 (Web)** | **HttpOnly, Secure, SameSite=Strict Cookie** | 자바스크립트(`document.cookie`)로의 접근을 완벽히 차단하여 **XSS(크로스 사이트 스크립팅) 공격에 따른 토큰 유출을 원천 방어**합니다. ✅ myworld-auth 어드민 UI 적용 완료 (`localStorage` → HttpOnly 쿠키 전환, 2026-06-05) |
| **모바일 네이티브 앱 (App)** | **iOS Keychain / Android Keystore (EncryptedSharedPreferences)** | 단순 내부 DB나 SharedPreferences는 디바이스 루팅 시 평문 노출 위험이 큽니다. OS 레벨에서 하드웨어 암호화 칩셋을 활용하는 **키체인 및 암호화 공유 저장소**를 강제하여 물리적 추출을 방어합니다. |

---

## 2. JWT 핵심 취약점 및 아키텍처적 대응 방안 (Core Countermeasures)

JWT는 Stateless한 특성 때문에 생기는 여러 치명적 보안 위협이 존재합니다. 인증 서버와 API 게이트웨이 수준에서 구현할 4가지 보안 핵심 기법을 명문화합니다.

### 2.1 [위협 1] Access Token 탈취 시 실시간 강제 로그아웃 불가 (Stateless의 한계)
*   **문제점:** JWT는 한 번 발급되면 서버가 상태를 추적하지 않으므로, 유저가 비밀번호를 변경하거나 로그아웃을 수행하고 해킹 피해를 인지하더라도, 이미 유출된 Access Token은 만료시간(Time-To-Live)까지 정상 토큰으로 통과됩니다.
*   ✅ **구현 완료 (2026-07-21):** Redis 기반 **로그아웃 시각 마커** 방식으로 전 서비스 통합 로그아웃을 구현.
    *   **왜 토큰 문자열 블랙리스트가 아닌 "유저별 로그아웃 시각"인가:** myworld는 auth-ui-web의 SSO 자동 로그인(`/api/v1/auth/silent`)을 통해 invest/portfolio/plan/admin 등 각 프론트엔드 서비스가 **서로 다른 origin에서 각자 독립적으로 발급받은 JWT**를 자신의 `localStorage`에 저장한다(§6 참고). 즉 한 유저가 로그아웃하는 시점에 여러 서비스에 걸쳐 서로 다른 토큰 문자열이 동시에 살아있을 수 있어, 로그아웃한 토큰 1건만 블랙리스트에 올리는 방식으로는 나머지 서비스의 토큰을 무효화할 수 없다. 대신 "이 유저는 T 시각에 로그아웃했다"를 기록해두고, 게이트웨이가 토큰의 발급시각(`iat`)과 비교하는 방식을 채택하면 그 유저에게 발급된 **모든 토큰을 한 번에** 무효화할 수 있다.
    *   **Redis 키 포맷:** `auth:logout:{userId}` → value: 로그아웃 처리 시각(epoch millis)
    *   **기록 시점:** `POST /api/v1/auth/logout` 호출 시 요청의 `Authorization: Bearer <token>`을 파싱해 `userId`를 추출하고, `AuthService.logout()`이 Redis에 현재 시각을 기록 (`myworld-auth/.../auth/service/AuthService.java`, `myworld-auth/.../auth/controller/AuthController.java`).
    *   **만료 시간(TTL):** Access Token의 최대 수명(`JwtUtils.getExpirationTimeMs()`, 1시간)과 동일하게 설정 — 그 이후에는 어차피 모든 토큰이 자연 만료되므로 마커를 계속 들고 있을 필요가 없다.
    *   **검증 시점:** API 게이트웨이의 `JwtAuthorizationFilter`가 서명/만료 검증에 성공한 직후, `ReactiveStringRedisTemplate`로 `auth:logout:{userId}` 마커를 조회해 토큰의 `iat`(발급시각)이 마커 시각보다 이르면(= 로그아웃 이전에 발급된 토큰이면) 만료 전이라도 즉시 401로 차단한다.
    *   **인프라:** 이 마커 전용 Redis는 `k8s/23-redis.yaml`에 ClusterIP 전용 파드로 신규 배포했으며(AOF와 PVC `myworld-redis-data`를 써서 파드가 새로 떠도 로그아웃 기록이 남는다. 기록은 TTL이 지나면 스스로 사라진다), auth·gateway 양쪽 모두 `REDIS_HOST/PORT/PASSWORD` 환경변수로 접속한다.
    *   **디스크에 남는 것:** AOF를 쓰므로 사용자 ID와 로그아웃 시각이 암호화 없이 노드 디스크에 남고, TTL이 지나 사라진 기록도 AOF를 다시 쓸 때까지는 파일에 남는다. 같은 Redis의 탈퇴 스트림(`userId`)과 알림 스트림(제목·내용)도 마찬가지다. 보호 수준은 DB와 같고 노드 접근 권한으로 지킨다. 토큰 자체는 Redis에 넣지 않는다.
    *   **한 번 비워지는 때:** 영속 볼륨을 처음 적용할 때와 옛 매니페스트로 되돌릴 때 Redis가 한 번 비워진다. 그 직전 1시간 안에 로그아웃한 사용자의 옛 토큰은 만료(최대 1시간)까지 다시 통한다. 절차와 되돌리는 명령은 [`../reference/services/auth-gateway.md`](../reference/services/auth-gateway.md)의 Redis 절에 있다.

### 2.2 [위협 2] Refresh Token 탈취에 따른 반영구적 토큰 재발급 피해
*   **문제점:** 탈취당한 Refresh Token을 해커가 사용해 지속적으로 새로운 Access Token을 갱신받아 유저 계정을 도용할 수 있습니다.
*   **보안 대책: RTR (Refresh Token Rotation) 기법 및 재사용 감지(Replay Detection)**
    1.  **일회용 토큰화:** 클라이언트가 Refresh Token을 제출하여 Access/Refresh Token을 갱신할 때, **기존의 Refresh Token은 즉시 파기(무효화)** 처리하고 **완전히 새로운 Refresh Token과 Access Token 세트를 통째로 새로 발급**해 줍니다.
    2.  **탈취 시도 감지 및 전체 세션 파기:** 만약 이미 무효화된(이미 사용된) 옛날 Refresh Token이 다시 갱신 요청으로 서버에 인입되면, 이는 **"토큰 복제 및 탈취 시도"**로 즉각 간주합니다.
    3.  **대응 액션:** 서버는 해당 유저의 보안을 보호하기 위해 **Redis에 등록된 해당 사용자의 모든 Refresh Token을 즉각 강제 삭제(전체 로그아웃)** 처리하여 이미 유출된 정상 토큰까지 일괄 비활성화합니다.

```text
[정상 시나리오: RTR 작동]
유저 (Refresh-A) ──▶ 인증서버 ──▶ 검증 완료 후 기존 A 삭제 후 (Refresh-B, Access-B) 발급

[비정상 시나리오: 탈취 및 Replay Attack 감지]
해커 (탈취한 Refresh-A 제출) ──▶ 인증서버 ──▶ "이미 사용된 A 감지!" ──▶ 해당 유저의 모든 토큰 일괄 무효화 및 강제 로그아웃
```

### 2.3 [위협 3] 서명 우회 공격 (Signature Bypass - `alg: none`)
*   **문제점:** 해커가 JWT 헤더의 암호화 알고리즘(`alg`) 필드를 `none`으로 조작하고 서명(Signature) 부분을 공백으로 제거해 검증 필터를 통과시키는 알려진 보안 홀입니다.
*   **보안 대책: API 게이트웨이의 강력한 화이트리스트 알고리즘 검증 규칙**
    *   API 게이트웨이의 JWT 파싱 및 서명 검증 라이브러리는 헤더의 `alg` 값을 확인하여, 우리가 약속한 알고리즘(예: `RS256` 또는 `HS256`)이 아닐 경우(특히 `none` 또는 빈 값) **예외 처리 과정 없이 즉각 요청을 폐기**하도록 하드코딩 처리합니다.

### 2.4 [위협 4] 대칭 키 유출 시 토큰 위조 가능성 및 무차별 대입 공격 (Brute-Force)
> **현재 상태 (2026-12):** 아래 비대칭 키(RS256) 설계는 아직 구현되지 않았다. 지금은 HS256 대칭 키 하나를 auth(발급)와 gateway(검증)가 같이 쓴다. 키는 k8s secret `myworld-jwt-secret`의 `JWT_SECRET`으로만 받고, 없거나 32바이트보다 짧으면 두 서비스가 기동하지 않는다(`JwtUtils`). 코드에 박혀 있던 기본 키는 제거했고, 그 키는 git 히스토리에 남아 있으므로 운영 키는 새로 만들어야 한다.

*   **문제점:** 단일 대칭 키(HS256)를 사용하면 게이트웨이나 다른 연동 서버 중 단 한 곳이라도 소스 코드나 설정 환경 변수가 탈취될 시 전체 시스템의 토큰 위조 권한이 해커에게 넘어갑니다. 또한 키 길이가 충분히 길지 않으면 사전 공격(Dictionary Attack)으로 대칭 키가 뚫립니다.
*   **보안 대책: 비대칭 키(RS256 / ES256) 알고리즘 강제 및 주기적 키 로테이션**
    *   **비대칭 키 도입:** **인증 서버는 오직 개인 키(Private Key)로만 토큰을 생성**하고, **API 게이트웨이는 공개 키(Public Key)로만 토큰을 해독 및 검증**합니다.
    *   이렇게 하면 최전방에 노출되어 해킹 위협이 상대적으로 높은 API 게이트웨이 서버의 환경 변수나 소스 코드가 털려도, 개인 키가 없기 때문에 토큰을 마음대로 생성(위조)하는 것은 절대 불가능해집니다.
    *   공개 키 배포는 JWKS(JSON Web Key Set) 엔드포인트를 노출하여 게이트웨이가 주기적으로 갱신하도록 처리합니다.

---

## 3. 기기 바인딩을 통한 2차 방어선 구축 (Device Binding / Fingerprinting)

웹브라우저의 위장 IP 및 모바일 앱 복제를 원천 방어하기 위해 토큰에 요청 기기의 고유 지문을 강제로 맵핑합니다.

1.  **디바이스 지문(Device Fingerprint) 추출:**
    *   **앱(App):** 모바일 네이티브 UUID (Android ID, iOS IdentifierForVendor)
    *   **웹(Web):** 클라이언트 최초 로그인 시 수집한 브라우저 헤더 정보와 기기 정보를 결합한 고유 식별 해시값
2.  **토큰 바인딩(Binding):**
    *   로그인 및 토큰 발행 시, 이 디바이스 정보를 Refresh Token의 Claim 또는 Redis 세션 객체 내부에 함께 매핑해 둡니다.
3.  **갱신 검증:**
    *   Access Token 갱신 요청이 들어올 때마다, 요청을 보낸 디바이스 고유 UUID를 다시 확인하여 Redis에 바인딩된 식별자와 일치하지 않으면 **토큰 탈취로 판단하고 즉시 갱신을 차단**합니다.

---

## 4. 현재 구현 점검 (2026-12-08)

위 가이드와 실제 코드를 비교한 결과다. 고친 것은 없고, 보완할 일을 기록해 둔다.

### 4.1 인증 흐름 요약

1. 브라우저가 access token(JWT)을 화면 메모리에, refresh token을 HttpOnly 쿠키에 둔다.
2. 요청마다 `Authorization: Bearer <JWT>`를 게이트웨이로 보낸다.
3. 게이트웨이가 외부에서 온 `X-User-Id`, `X-User-Role`, `X-User-Token-Iat`, `X-User-Token-Exp`를 먼저 지우고(`HeaderSanitizerFilter`), JWT 서명·만료·로그아웃 시각을 검증한 뒤(`JwtAuthorizationFilter`) 네 헤더를 토큰 값으로 다시 붙인다. 뒤의 둘은 토큰의 발급 시각(`iat`)과 만료 시각(`exp`)이고 초 단위 유닉스 시각이다.
4. 서비스는 JWT를 보지 않고 헤더만 믿는다. 서비스 언어(Java, Go)와 무관하다.
5. access token이 만료되면 refresh 쿠키로 새 토큰을 받는다(silent).
6. 로그인 화면(auth-ui)은 로그인 뒤 앱으로 돌려보낼 때 주소에 토큰을 붙이지 않는다. 앱은 돌아온 뒤 5와 같은 silent로 첫 토큰을 받는다(4.4).

### 4.2 이미 되어 있는 것

| 항목 | 위치 |
|---|---|
| access token은 메모리에만 둔다(localStorage 미사용) | `useAuthSession` (`@myworld/ui-common`) |
| 로그인 뒤 돌려보내는 주소에 access token을 붙이지 않는다(T-58c) | auth-ui `App.jsx`의 `goToService`, 4.4 |
| refresh 쿠키 `HttpOnly`, `Secure`, `SameSite=Strict` | `AuthCookieWriter` |
| refresh token 회전과 재사용 감지(30초 유예). 답을 받지 못한 갱신은 처음 바뀐 지 10분 안이고 새 토큰이 쓰이지 않았을 때만 이어 가고, 이어 가면서 버린 토큰이 들어오면 그 사용자의 토큰을 모두 끊는다(T-134) | `RefreshTokenService` |
| 로그아웃 시각 이전 토큰 일괄 무효화(Redis). 로그아웃과 탈퇴가 적고, 쓰기는 2초까지만 기다린다 | `JwtAuthorizationFilter`, `AuthConstants.logoutKey`, `LogoutTimeRecorder` |
| 로그인 상태를 서버 세션에 두지 않는다. 세션은 소셜 로그인의 시작부터 콜백까지만 있고 로그인 정보가 없다(T-89) | auth `SecurityConfig` |
| 쓰지 않는 본인 확인 경로는 기본으로 닫혀 있다. 켜려면 `application*.yml`이나 환경 변수로 `auth.identity-verification.enabled`를 켜야 하고, 그 전에 로그인 없이 시작한 확인을 시작한 브라우저에 묶어야 한다(T-89) | `TossVerificationController`, [`auth-gateway.md`](../reference/services/auth-gateway.md) |
| 토큰의 발급·만료 시각을 서비스에 헤더로 넘김(`X-User-Token-Iat`, `X-User-Token-Exp`) | `JwtAuthorizationFilter`, `go-common/authheader`의 `TokenIssuedAt`·`TokenExpiresAt` |
| 공개 인증 경로에 클라이언트 주소마다 요청 수 제한을 둔다(T-86) | `PublicAuthRateLimitFilter`, [`auth-gateway.md`](../reference/services/auth-gateway.md) |
| 서명 키는 auth와 게이트웨이에만 있다 | `JwtUtils`, lint `jwt-verify-only-in-gateway` |
| 백엔드 서비스는 `ClusterIP`, 외부에는 게이트웨이와 UI만 열린다 | `k8s/*.yaml` |

### 4.3 보완할 일 (위험이 큰 순서)

| 순위 | 위험 | 지금 상태 | 대응 |
|---|---|---|---|
| 1 | XSS로 메모리의 토큰을 꺼내거나 사용자 대신 API 호출 | CSP 헤더 없음 | nginx(각 UI) 또는 Traefik 미들웨어로 `Content-Security-Policy` 추가 |
| 2 | SSE 요청이 토큰을 URL에 넣어 접근 로그에 남음 | 해결. 화면은 invest 대시보드 스트림을 fetch로 읽고 토큰은 `Authorization` 헤더로만 보낸다(`apps/myworld-invest-ui-web/src/dashboard/dashboardStream.js`, T-58a). 게이트웨이는 어떤 경로에서도 `?access_token=` 쿼리를 토큰으로 받지 않는다(`JwtAuthorizationFilter`, T-58b) | 없음. 새 실시간 연결도 `EventSource`가 아니라 fetch로 읽고 헤더로 토큰을 보낸다 |
| 2-1 | 로그인 뒤 돌려보내는 주소(`?accessToken=<JWT>`)의 토큰이 화면 서버(nginx) 접근 로그, 브라우저 기록, 첫 JS·CSS 요청의 Referer에 남음 | auth-ui는 붙이지 않게 고침(T-58c). 앱은 돌아온 뒤 silent 로그인으로 토큰을 받는다. ui-common은 옛 auth-ui와 섞여 배포되는 동안을 위해 주소의 `accessToken`을 아직 읽고 바로 지운다 | 모든 화면을 배포한 뒤 ui-common의 읽는 코드 제거(4.4 "읽는 코드를 없앨 때 할 일") |
| 2-2 | 로그인 화면의 "돌아가기" 버튼이 주소의 `redirect_uri`를 검사 없이 `window.location.href`에 넣음. 조작된 링크로 바깥 사이트로 보낼 수 있고, `javascript:` 주소면 로그인 화면 출처에서 스크립트가 돈다 | 고침(T-58c): 버튼은 `redirect.js` 허용 목록을 통과한 주소로만 가고, 통과하지 못하면 버튼을 그리지 않는다. `redirect.test.js`, `loginReturn.test.js`가 본다 | 없음 |
| 3 | 클러스터 내부에서 헤더를 위조해 서비스를 직접 호출 | NetworkPolicy 없음 | 백엔드 서비스는 게이트웨이 pod에서 오는 요청만 받도록 NetworkPolicy 추가 |
| 4 | 탈취된 access token의 유효 시간 | 기본 60분(`JWT_ACCESS_TOKEN_MINUTES`) | 15~30분으로 줄임. silent refresh가 있어 사용자 영향 없음 |
| 5 | refresh 쿠키가 모든 경로에 전송됨 | `path=/` | `/api/v1/auth`로 좁힘 |
| 6 | `JWT_SECRET` 유출 시 임의 토큰 위조 | 단일 대칭 키 | 운영 서버 이전 때 키 교체 검토(전 사용자 재로그인), 장기적으로 2.4의 비대칭 키 |
| 7 | 만료되거나 로그아웃된 토큰으로 연 실시간 연결(SSE)이 열린 채 남음 | 게이트웨이는 연결을 열 때 한 번만 검사한다. 서비스에 발급·만료 시각 헤더는 넘긴다(T-57m) | 연결을 받는 서비스가 만료 시각에 끊고 로그아웃 시각과 비교(T-57n) |

### 4.4 로그인 뒤 토큰을 주소에 붙이지 않음 (T-58c, 2026-12-23)

예전에는 auth-ui가 로그인 뒤 `redirect_uri?accessToken=<JWT>`로 앱에 돌려보냈다. 앱이 주소에서 토큰을 읽고 바로 지워도, 그 주소는 이미 화면 서버(nginx) 접근 로그와 브라우저 기록에 남고, 첫 JS·CSS 요청의 Referer에 실릴 수 있다. 지금 흐름은 이렇다.

1. 앱(`useAuthSession`)이 토큰이 없으면 `/api/v1/auth/silent`를 한 번 부른다. 실패하면 `redirectToLogin`이 "방금 로그인 화면으로 보냄" 표시를 sessionStorage(`myworld.loginReturn`, 값 `1`)에 남기고 auth-ui로 보낸다. 표시에는 토큰이나 사용자 정보가 없다.
2. auth-ui는 로그인(아이디·비밀번호, 가입 뒤 로그인, 소셜 로그인 확인·가입, 이미 로그인된 경우의 silent)이 끝나면 `redirect_uri` 그대로 돌려보낸다. 토큰은 붙이지 않는다. 로그인 응답 본문의 access token은 쓰지 않고 버린다.
3. 앱이 다시 열리면 silent로 토큰을 받는다. 그동안 `LoginRequired`가 "로그인 확인 중…"을 보인다(0.4초 안에 끝나면 보이지 않는다).
4. 돌아온 직후의 silent가 실패하면 로그인 화면으로 다시 보내지 않는다. `useAuthSession`의 `loginStalled`가 true가 되고 `LoginRequired`가 안내("로그인 상태를 이어 가지 못했어요", "다시 로그인해 주세요. 계속 이 화면이 나오면 브라우저가 쿠키를 막고 있는지 확인해 주세요.")와 "다시 로그인" 버튼만 보인다. 표시는 한 번 읽으면 지워지므로 자동으로 오가는 것은 많아야 한 번이다. 주소에 토큰을 다시 붙이는 대체 길은 없다.

silent 로그인이 되는 조건:

| 환경 | 조건 | 되나 |
|---|---|---|
| 운영 | refresh 쿠키는 Domain 없이 `api.zemnnni.com`에 붙는다(`HttpOnly; Secure; Path=/; SameSite=Strict`). 앱(`zemnnni.com`, `*.zemnnni.com`)은 같은 사이트라 `credentials: 'include'` fetch에 실린다. 앱의 출처가 gateway CORS 허용 목록에 있어야 한다 | 됨 |
| 로컬 | `http://localhost`의 포트 사이는 같은 사이트다. Chrome·Firefox는 `http://localhost`의 `Secure` 쿠키를 받는다 | 됨 |
| 소셜 로그인 직후 | auth-ui의 `oauth/confirm`, `oauth/register` 요청이 `credentials: 'include'`여야 서버가 보낸 refresh 쿠키가 저장된다(아래). T-66a부터 `oauth/pending` 조회까지 셋 모두 콜백이 내린 대기 쿠키(`oauthPending`)를 실어야 한다 | 됨(T-58c에서 고침) |
| 쿠키를 막은 브라우저 | refresh 쿠키가 저장되지 않는다. sessionStorage도 함께 막히므로, 저장소를 못 쓰면 표시가 있는 것으로 보고 로그인 화면으로 자동으로 보내지 않는다 | 안 됨. 안내만 보인다 |
| `http://127.0.0.1:*`로 연 앱 | gateway(`localhost`)와 다른 사이트이고 로컬 CORS도 `http://localhost:*`만 허용한다 | 안 됨. 전부터 API가 안 되는 길이라 다루지 않는다 |
| 로컬 Safari | `http://localhost`의 `Secure` 쿠키를 받지 않을 수 있다 | 다루지 않는다(확인하지 않음) |

소셜 로그인 뒤 refresh 쿠키가 저장되지 않던 문제: auth-ui가 gateway(다른 출처)로 보내는 `oauth/confirm`, `oauth/register` fetch에 `credentials: 'include'`가 없어, 서버(`OAuthPendingController`)가 보낸 `Set-Cookie`를 브라우저가 버렸다. 그래서 소셜 로그인 사용자는 주소의 토큰으로만 들어갔고 access token이 만료되면 다시 로그인해야 했다. T-58c에서 두 요청에 `credentials: 'include'`를 넣었다. 서버와 gateway는 고치지 않았다(CORS는 전부터 `allowCredentials: true`). `apps/myworld-auth-ui-web/src/loginReturn.test.js`가 쿠키를 받는 요청마다 이 값이 있는지 본다.

소셜 로그인 대기 정보를 브라우저에 묶음(T-66a, 2026-12-24): 소셜 로그인 콜백 뒤 auth-ui 주소에 붙는 `oauth_pending` 토큰은 그것만으로는 쓸 수 없다. 콜백 응답이 같은 브라우저에 쿠키 `oauthPending`(`HttpOnly; Secure; Path=/api/v1/auth/oauth; Max-Age=600; SameSite=Strict`)을 내리고, 대기 정보 조회·확인·가입은 주소의 토큰과 이 쿠키가 함께 맞을 때만 된다. 그래서 주소가 화면 서버 로그나 브라우저 기록에 남거나 다른 사람에게 전달돼도 그 토큰으로 로그인하거나 남을 로그인시킬 수 없다. 틀린 쿠키·없는 쿠키는 없는 토큰과 같은 410 `AUTH018`이고, 토큰은 한 번 쓰이면 지워진다. 소셜 계정의 이메일이 기존 통합계정의 이메일과 같다는 이유만으로는 그 계정에 로그인되지도 이어지지도 않는다. T-66b(2026-12-25)부터, 지금 소셜 쪽이 그 이메일을 확인했다고 알려 주고 통합계정의 이메일도 확인된 소셜 이메일로 저장된 것(`auth_users.email_verified_yn = 'Y'`)일 때만, 사용자가 확인 화면에서 "이 계정으로 잇기"를 누른 뒤 이어지고 로그인된다. 이 확인도 같은 쿠키 묶음과 한 번 쓰임을 탄다. SameSite 값을 고른 근거와 저장소의 한계(메모리, auth 인스턴스 하나)는 [auth-gateway.md](../reference/services/auth-gateway.md) "소셜 로그인 확인 단계"에 있다. gateway는 이 세 경로(GET `oauth/pending/{token}`, POST `oauth/confirm/{token}`, POST `oauth/register`)만 토큰 없이 auth로 넘긴다(T-66, 2026-12-25). 경로 모양이 정확히 같을 때만이고 `/api/v1/auth/oauth/` 아래의 다른 경로는 로그인이 필요하다. 점 조각, 겹친 빗금, 인코딩된 빗금·점·역빗금, NUL이 든 경로는 gateway가 400으로 거절한다. gateway가 직접 쓰는 로그에 남는 주소에서는 일회용 값을 가린다.

로그인 화면이 주소로 받은 값을 `location`에 넣는 곳은 둘이고 모두 `redirect.js`의 허용 목록 검사를 거친다: 로그인 뒤 돌려보내기(`goToService`)와 "돌아가기" 버튼(`backTarget`). "돌아가기"는 전에는 검사가 없었다(4.3 표 2-2). `javascript:`, `data:`, 바깥 origin, `//evil.example`, `user:pass@` 주소로 로그인 화면을 열면 버튼이 없다. 소셜 로그인 버튼은 주소의 값이 아니라 gateway 주소(`VITE_AUTH_URL`)와 정해진 provider 이름으로만 간다.

알림 앱(`notify.zemnnni.com`)의 출처는 아직 gateway CORS 기본 목록에 없다([auth-gateway.md](../reference/services/auth-gateway.md)). 그 전에 운영에서 열면 silent가 실패해 위 4의 안내에서 멈춘다(끝없이 오가지 않는다).

읽는 코드를 없앨 때 할 일(모든 화면이 T-58c 뒤 버전으로 배포된 다음, 따로 하는 작업):

- ui-common `session.js`의 `readAccessTokenFromUrl`, `clearAccessTokenFromUrl`과 `useAuthSession`에서 그것을 쓰는 줄, `index.js`의 export를 지운다. 지금은 옛 auth-ui가 새 앱으로, 또는 캐시된 옛 로그인 화면이 돌려보내는 경우를 위해 남겨 두었다(읽고 바로 지운다).
- `scripts/e2e-screens.mjs`는 auth-ui를 거치지 않고 앱을 `?accessToken=`으로 바로 연다. 읽는 코드와 함께 바꾼다(예: gateway 로그인으로 refresh 쿠키를 브라우저 컨텍스트에 넣고 앱을 연다).
- `e2e/blog-draft.mjs`의 로그에서 주소의 토큰을 지우는 줄도 그때 필요 없어진다.
