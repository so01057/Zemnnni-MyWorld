# auth · gateway

어느 봇이든 auth나 gateway를 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 서비스: `myworld-auth/`, `myworld-gateway/` (Spring Boot, Java)
- 공통 라이브러리: `myworld-common/` (Java). 쓰는 서비스: auth, gateway. invest는 Go로 바뀌어 `settings.gradle`에서 빠졌다.
- 화면: `apps/myworld-auth-ui-web/`, `apps/myworld-admin-ui-web/`
- 테이블: `auth_`, `portal_`. 스키마는 Flyway로 관리하고 Hibernate는 검증만 한다(B-8).

## 지켜야 할 것

- auth와 gateway는 Spring으로 남는다. Go 전환 대상이 아니다(2026-12-11 주인 결정).
- JWT 검증은 gateway에서만 한다(lint `jwt-verify-only-in-gateway`). 플랫폼 멤버십과 서비스별 멤버십은 다르다(zstack `principle-gateway-trust`).
- 이 영역 PR은 모두 CODEOWNERS 경로라 `needs-owner`가 붙고, verifier의 보안 점검을 거친다. 통과하면 첫 줄이 정확히 `보안 점검 통과: <점검한 head SHA 40자>`인 코멘트와 `security-ok`, `automerge`로 자동 머지되고, 걸리면 주인이 확인한다. spec에 `Sensitive: yes`.
- 비밀번호 없는 계정은 비밀번호 로그인을 할 수 없고, 아이디나 비밀번호 값이 빈 로그인 요청은 조회 전에 거절한다(401 `AUTH001`). auth에서 비밀번호를 견주는 곳은 `PasswordMatcher` 하나다(T-87).
- 로그인은 비밀번호가 맞은 뒤에만 계정 상태(401 `AUTH002`)를 알려 준다. 그 밖의 로그인 실패는 모두 401 `AUTH001`이다. 한 아이디로 잇달아 틀리면 429 `AUTH050`이다(T-113, 아래 "로그인을 잇달아 틀리면 잠시 받지 않음"). 요청으로 받는 글자 값은 길이와 문자를 검사한다(아래 "요청 값 검사와 잠금 대기 제한").
- `myworld-common/`을 바꾸면 그 라이브러리를 쓰는 서비스 전부의 verify를 통과해야 한다.
- 실제 PostgreSQL이 필요한 auth 시험(태그 `postgres`)은 `./gradlew :myworld-auth:postgresTest`로만 돈다(`verify.sh`의 e2e 단계). `AUTH_IT_ADMIN_URL`(`127.0.0.1`의 JDBC 주소만) 없이는 실패하고, 건너뛴 시험이 있거나 돈 시험이 0개여도 실패한다.
- 보안·인증 정책 판단은 그 단계의 봇이 Needs you로 주인에게 묻는다.
- gateway의 `INVEST_OWNER_USER_ID`는 시크릿 `myworld-invest-owner-secret`에서 읽는다(optional). 없거나 비면 invest API는 모든 사용자에게 403이다. 값은 서버에만 두고 저장소에 올리지 않는다.
- yuunnmy API(`/api/v1/yuunnmy/**`)는 yuunnmy 정회원만 쓴다(Claude 하루 호출 한도를 아무 가입자나 쓰지 못하게). 정회원은 사용 신청과 관리자 승인으로만 된다([yuunnmy.md](yuunnmy.md) "사용 신청과 승인"). 운영은 그 앞에서 gateway 허용 사용자 검사도 켠다(허용 목록 두 명, 2026-12-19 주인 요청). 목록 밖 사용자는 404를 받는다. 아래 "yuunnmy 허용 사용자 검사"를 본다.
- 운영 gateway의 yuunnmy 값: `YUUNNMY_SERVICE_URL`(`http://myworld-yuunnmy-service:8086`)과 `YUUNNMY_ALLOWED_CHECK_ENABLED`(`true`)는 ConfigMap `myworld-gateway-config`, `YUUNNMY_ALLOWED_USER_IDS`는 시크릿 `myworld-yuunnmy-allowed-secret`(optional)에서 읽는다(`k8s/03-gateway.yaml`). 이 시크릿에 쓸 계정의 user ID를 넣는다(주인 ID 포함). 시크릿이 없거나 비면 yuunnmy API는 모든 사용자에게 404다. 사용자 ID라 값은 서버에만 두고 저장소에 올리지 않는다.
- CORS 기본 Origin 목록에 `https://yuunnmy.zemnnni.com`과 `https://notify.zemnnni.com`이 있다(`CorsConfigurationTest`). 뒤 서비스도 CORS 머리를 보내면 겹친 것을 지우고 gateway의 것 하나만 남긴다(`DedupeResponseHeader`, `CorsResponseHeadersTest`). 이 목록은 ConfigMap이 아니라 이미지 안 `application.yml`의 기본값이다(운영에 `CORS_ALLOWED_ORIGINS` 값이 없다). Origin을 더하면 gateway 이미지를 새로 빌드해 내보내야 운영에 반영된다.
- 운영 gateway Deployment는 `revisionHistoryLimit`이 0이라 `rollout undo`가 안 된다. 되돌릴 때는 배포 전에 단 이미지 백업 태그를 되살리고, 배포 전에 뽑아 둔 옛 매니페스트를 apply한다.

## 로그인 뒤 돌려보내기와 refresh 쿠키 (T-58c)

- auth-ui는 로그인 뒤 `redirect_uri`로 돌려보낼 때 주소에 access token을 붙이지 않는다. 앱은 돌아온 뒤 refresh 쿠키로 `POST /api/v1/auth/silent`를 불러 토큰을 받는다. 흐름, silent가 되는 조건, 고리 막기는 [jwt-security.md](../../explanation/jwt-security.md) 4.4에 있다. `redirect_uri` 허용 목록 검사(`apps/myworld-auth-ui-web/src/redirect.js`)는 그대로다. 이제 토큰 유출이 아니라 오픈 리다이렉트를 막는다. 로그인 화면의 "돌아가기" 버튼도 이 검사를 통과한 주소로만 가고, 통과하지 못하면 버튼이 없다(전에는 검사 없이 `redirect_uri`를 그대로 썼다. `javascript:` 주소가 로그인 화면 출처에서 돌 수 있었다).
- 그래서 auth-ui에서 gateway로 가는 요청 중 쿠키를 받거나 보내는 것(`auth/silent`, `auth/login`, `auth/oauth/pending/{token}`, `auth/oauth/confirm/{token}`, `auth/oauth/register`)은 모두 `credentials: 'include'`여야 한다. 다른 출처 요청이라 이 값이 없으면 브라우저가 응답의 `Set-Cookie`를 버리고 쿠키도 싣지 않는다.
- 소셜 로그인 뒤 refresh 쿠키가 저장되지 않던 문제(2026-12-23 고침): `oauth/confirm`, `oauth/register` 두 fetch에 `credentials: 'include'`가 없어, 서버가 보낸 refresh 쿠키가 저장되지 않았다. 소셜 로그인 사용자는 주소의 토큰으로만 들어갔고 access token이 만료되면(기본 60분) 다시 로그인해야 했다. 화면의 두 요청만 고쳤고 서버와 gateway는 그대로다. `oauth/pending/{token}` 조회는 그때 쿠키가 필요 없었고, T-66a부터 대기 쿠키를 실어야 해서 같은 값을 넣었다(아래 "소셜 로그인 확인 단계").
- 앱의 출처가 gateway CORS 허용 목록에 없으면 그 앱은 silent가 되지 않아 로그인할 수 없다(전에는 주소의 토큰으로 들어간 뒤 API 호출에서 막혔다). 새 화면 앱을 더할 때 CORS Origin을 함께 더한다.

### refresh 토큰 갱신과 끊긴 토큰 (T-75)

`POST /api/v1/auth/silent`는 refresh 토큰을 쓸 때마다 새 토큰으로 바꾼다(`RefreshTokenService.rotate`). 바뀐 옛 토큰은 `revoked_yn = 'Y'`가 되고 `auth_refresh_token.rotated_dt`(V8)에 바뀐 시각이 남는다. 끊긴 토큰이 다시 들어오면 끊긴 까닭에 따라 다르게 답한다. 모두 401이다.

| 끊긴 까닭 | 다시 들어왔을 때 |
|---|---|
| 갱신으로 바뀜, 바뀐 지 30초 안 | 새 토큰을 내준다(200). 여러 탭·앱이 같은 쿠키로 거의 동시에 silent를 부르는 경우다 |
| 갱신으로 바뀜, 30초 지남, 아래 "답을 받지 못한 갱신을 이어 간다"의 조건에 맞음 | 이어 간다. 새 토큰 하나를 내준다(200) |
| 이어 가면서 버림(`discarded_dt`가 있음) | 유예 없이 그 사용자의 refresh 토큰을 모두 끊는다. 401 `AUTH006` |
| 갱신으로 바뀜, 30초 지남, 그 밖 | 재사용으로 보고 그 사용자의 refresh 토큰을 모두 끊는다. 401 `AUTH006`. 끊는 것은 갱신과 같은 트랜잭션에서 하고 이 401은 트랜잭션을 되돌리지 않아, 끊은 것이 커밋된다. 끊긴 뒤 같은 토큰이 또 들어오면 끊을 토큰이 없는 동안은 잠그거나 쓰지 않고 401로 답한다 |
| 로그아웃, 전체 끊기(`revokeAllForUser`, 재사용 감지가 부른 것 포함) | 유예 없이 401 `AUTH003`. 그 사용자의 다른 토큰은 건드리지 않는다 |

- 유예 30초는 갱신으로 바뀐 토큰(`rotated_dt`가 있는 토큰)에만 준다.
- silent(`POST /api/v1/auth/silent`)의 `Retry-After`는 20초를 넘기지 않는다. 이 규칙은 silent 경로에만 해당하고 로그인 제한의 `Retry-After`와는 상관없다.
- 답을 받지 못한 갱신을 이어 간다(T-134, V11). 토큰마다 어느 토큰의 갱신에서 나왔는지를 `parent_id`에 적는다. 로그인으로 처음 나온 토큰은 비어 있다. 유예가 지난 옛 토큰이 다시 들어왔을 때 아래가 모두 맞으면 이어 간다.
  - 갱신으로 처음 바뀐 지(`rotated_dt`) 10분이 지나지 않았다. 이어 가도 이 시각은 그대로라 기간이 늘지 않는다.
  - 그 토큰에서 나온 토큰이 모두 갱신에 한 번도 쓰이지 않았다.
  - 로그아웃이나 전체 끊기로 끊긴 것이 아니다.
- 이어 갈 때는 쓰이지 않은 토큰을 모두 버리고(`discarded_dt`) 새 토큰 하나를 준다. 새 토큰의 만료는 버린 토큰의 만료(여럿이면 이른 쪽)를, 절대 만료는 옛 토큰의 것을 이어받아 늘지 않는다. 이어 간 시각은 옛 토큰의 `resumed_dt`에 남고, 그때부터 30초 안에 같은 옛 토큰이 또 들어오면 앞서 준 것을 버리지 않고 같은 만료의 토큰을 하나 더 준다.
- 버린 토큰은 갱신에 들어오든 로그아웃 쿠키로 들어오든 그 사용자의 토큰을 모두 끊는다. 이 토큰으로는 이어 가지 않는다.
- V11 전에 이미 갱신으로 바뀐 토큰은 거기서 나온 토큰의 부모를 모르므로 이어 가지 않는다.
- 로그: `[RefreshTokenService] 답을 받지 못한 갱신을 이어 감. userId: …`(INFO)와 `[RefreshTokenService] 이어 가면서 버린 토큰이 들어옴. userId: …`(WARN) 한 줄씩이고 토큰은 적지 않는다.
- 테스트: `RefreshTokenResumeTest`(이어 가는 조건과 기간, 버린 토큰, 번갈아 갱신, 만료, 동시 갱신, 로그아웃), `RefreshTokenTransactionTest`, `RefreshTokenRevocationTest`.
- 로그아웃은 그 사용자의 살아 있는 refresh 토큰을 모두 끊는다(`AuthService.logout` → `revokeAllForUser`). 전체 끊기는 만료된 지 하루(`REVOKE_DAYS_AFTER_EXPIRY`)가 넘은 토큰만 건너뛴다. 전체 끊기는 갱신으로 바뀌었거나 이어 간 지 1분 30초(유예 30초 + `GRACE_END_MARGIN_SECONDS`)가 지나지 않은 옛 토큰의 `rotated_dt`와 `resumed_dt`도 비운다. 그래서 전체 끊기 뒤에는 그 전에 나간 토큰이 어느 것이든 바로 401이다.
- 한 사용자의 정보와 토큰을 바꾸는 일은 그 사용자 행(`auth_users`)을 먼저 잠가 차례로 처리한다: 로그인, 소셜 로그인 확인과 잇기, 갱신, 전체 끊기, 탈퇴, 사용 여부 바꾸기, 역할 바꾸기, 개인 설정 만들기·수정·빈 강조색 채우기, 아이콘 올리기, 본인 확인의 요청과 결과 저장, 개인 API 키 만들기·끊기·Redis에 다시 쓰기. 다른 행은 그다음에 다룬다. 잠근 뒤의 값으로 판단하고(`UserRowLock.lockActiveUser`), 이미 탈퇴한 사용자면 아무것도 저장하지 않고 없는 사용자와 같게 답한다(404 `AUTH009`, 로그인은 401 `AUTH001`, 소셜 로그인은 403 `AUTH013`). 비밀번호를 견주거나 파일 저장소와 본인 확인 서비스를 부르는 동안에는 잠그지 않는다. 저장하지 못한 아이콘은 올린 파일을 바로 지운다. 사용자 정보를 바꾸거나 사용자에 딸린 행을 새로 넣는 코드를 더할 때도 이 규칙을 따른다. 저장할 것이 없는 개인 설정 조회는 잠그지 않는다. 역할 바꾸기는 고른 역할의 행이 이미 있으면 그 행을 두고 나머지만 지우며, 없으면 모두 지우고 새로 넣는다. 끝나면 고른 역할 하나만 남는다. 같은 쿠키로 갱신과 로그아웃이 겹쳐도 로그아웃이 끝나면 그 갱신이 내준 refresh 토큰까지 끊겨 있다. 같은 쿠키로 겹친 갱신 둘은 차례로 처리되고 둘 다 새 토큰을 받는다(유예). 요청 하나는 어느 길에서든 DB 커넥션을 하나만 쓴다. 잠금을 기다리는 시간은 5초까지이고 넘기면 503 `AUTH048`이다(아래 "요청 값 검사와 잠금 대기 제한"). 로그아웃·전체 끊기로 끊긴 토큰처럼 다시 들어와도 바뀔 것이 없는 토큰은 잠그지 않고 거절한다.
- 끊는 것은 refresh 토큰이다. 이미 나간 access token은 gateway의 로그아웃 시각 검사(`auth:logout:{userId}`)에 걸리지 않으면 만료(기본 60분)까지 쓸 수 있다. 로그아웃하면 요청에 실린 access token의 사용자와 refresh 쿠키의 사용자가 모두 끝나고(gateway는 `POST /api/v1/auth/logout`에 실려 온 access token이 만료·서명 오류·로그아웃 시각 검사에 걸려도 401로 끝내지 않고 사용자 헤더 없이 auth로 넘긴다. 다른 경로는 로그아웃 시각 검사에 걸리면 공개 경로라도 401이다, T-94a), 쿠키만으로 처리한 로그아웃도 로그아웃 시각을 적는다(T-94b). refresh 쿠키는 살아 있는 값(지금 갱신에 쓰면 새 토큰을 받는 값, 이어 갈 수 있는 옛 토큰도 든다. `RefreshTokenService.statusOf`)과 이어 가면서 버린 값만 받는다. 그 밖에 끊긴 쿠키, 만료된 쿠키, 모르는 값으로는 아무것도 바뀌지 않고 응답은 같다. 로그아웃 시각보다 뒤에 발급된 access token은 이 검사를 지난다.
- V8 전에 있던 행은 `rotated_dt`가 NULL이라 유예가 없다. 끊긴 채 다시 들어오면 401 `AUTH003`이다.
- 탈퇴는 사용자 행을 먼저 잠근 뒤 그 사용자의 refresh 토큰 행을 지운다(`UserWithdrawalService`). 비밀번호를 견주는 동안에는 잠그지 않는다. 잠근 뒤 이미 탈퇴한 회원이면 아무것도 바꾸지 않는다. 지워진 토큰은 없는 토큰과 같은 401 `AUTH003`이다.
- 되돌리기는 마이그레이션 파일 머리말에 있다(칸 삭제, 이전 버전 auth는 이 칸을 읽지 않는다).

## 요청 값 검사와 잠금 대기 제한 (T-82a)

- 로그인(`AuthService.login`): 아이디로 계정을 찾고 비밀번호를 견준 뒤에 계정 상태를 본다. 비밀번호가 맞지 않으면 계정 상태와 상관없이 401 `AUTH001`이고, 맞았는데 쓰지 않는 계정(`use_yn = 'N'`)이면 401 `AUTH002`다. 견줄 비밀번호가 없는 요청(없는 아이디, 비밀번호 없는 계정)도 견주기를 한 번 하고 `AUTH001`로 답한다. 그때 견주는 값은 auth가 뜰 때 만들어 메모리에만 두는 값이고 어느 계정의 것도 아니다.
- 본인 확인(`TossVerificationService.confirmVerification`, 기본으로 꺼져 있음. 아래 "본인 확인은 기본으로 꺼져 있음"): 인증 행의 사용자가 요청한 사용자와 같을 때만 처리한다. 같지 않으면 없는 인증과 같은 404 `AUTH039`다. 로그인 없이 만든 인증 행(사용자 없음)은 로그인 없는 요청만 확인할 수 있다.
- 글자 값 검사(`InputText`): 요청으로 받는 글자 값은 칸 길이(글자 수)를 넘으면 400 `AUTH046`, 제어 문자(NUL 포함, U+0000~U+001F·U+007F~U+009F)가 들면 400 `AUTH047`이다. 조회나 저장 전에 본다.
- 화면에 보이는 값의 새 입력(아래 표의 ◎와 ●)은 보이지 않는 문자도 400 `AUTH047`로 거절한다: 0폭 문자(U+200B, U+2060, U+FEFF), 방향 제어 문자(U+200E, U+200F, U+202A~U+202E, U+2066~U+2069), U+2028, U+2029, 짝 없는 surrogate. 이미 저장된 값은 건드리지 않고, 비밀번호에는 적용하지 않는다.
- U+200C와 U+200D는 값의 성격에 따라 다르다. 자유 글자 값(◎: 닉네임, 포털 서비스의 `name`·`description`·`category`)은 받는다(이은 이모지와 이 문자를 쓰는 글자가 그대로 들어간다). 아이디 성격의 값(●: 포털 서비스의 `serviceKey`)은 받지 않는다. `InputText.checkVisible`·`checkVisibleMultiline`이 앞쪽, `checkIdentifier`가 뒤쪽이다.
- 로그인은 다르다. 아이디는 50자를 넘거나 제어 문자가 들면 다른 로그인 실패와 같은 401 `AUTH001`이다(보이지 않는 문자 검사는 두지 않아 이미 저장된 아이디는 그대로 로그인한다). 비밀번호는 문자를 가리지 않고, 빈 값과 1,024자를 넘는 값만 견주기 전에 401 `AUTH001`로 거절한다. 가입의 비밀번호 검사(200자, 제어 문자)는 로그인에 적용하지 않는다.

  | 요청 | 값(길이) |
  |---|---|
  | 가입 `POST /api/v1/users` | 아이디(4~30, 아래 새 아이디 규칙), 비밀번호(200), 닉네임(50) ◎, 아래 닉네임 규칙 |
  | 아이디 중복 확인 `GET /api/v1/users/check-exists` | 아이디(4~30, 아래 새 아이디 규칙) |
  | 소셜 가입 `POST /api/v1/auth/oauth/register` | 닉네임(50) ◎, 아래 닉네임 규칙 |
  | 회원 목록 검색 `GET /api/v1/users` | 검색어(50) |
  | 개인 설정 수정 | `themeModeCd`(50), `language`(10) |
  | 포털 서비스 등록·수정 | `serviceKey`(50) ●, `name`(100) ◎, `description`(500, 줄바꿈·탭은 받음) ◎, `url`(500), `icon`(100), `category`(50) ◎, `visibleYn`(1), `status`(20) |
  | 시스템 설정 수정 | 키(100), 값(500) |
  | 본인 확인 | `identityVerificationId`(100), `callbackUrl`(500) |

  ◎와 ●는 보이지 않는 문자 검사도 두는 값이다. ◎는 U+200C와 U+200D를 받고 ●는 받지 않는다. 표시가 없는 값(`url`, `icon` 등)과 로그인의 아이디에는 이 검사를 두지 않는다. 가입의 비밀번호는 저장 칸이 해시라 칸 길이가 아니라 받는 길이의 상한(200자)이다. 비밀번호를 바꾸는 API는 지금 없다. 앞뒤 공백을 떼고 쓰는 값(소셜 가입 닉네임, 설정 값, `language`)은 뗀 값을 검사한다.
- 새 아이디 규칙(`InputText.newLoginId`, 가입과 아이디 중복 확인, T-95a, 2026-12-25 주인 결정): 영문 소문자, 숫자, `_` `.` `-`만으로 4~30자다. 대문자는 소문자로 바꿔 받고 소문자로 저장한다. 앞뒤 빈칸은 떼지 않고 거절한다. 쓸 수 없는 글자는 400 `AUTH047`, 30자를 넘으면 400 `AUTH046`, 4자보다 짧으면 400 `AUTH049`다. 이미 있는 아이디와 대소문자만 다른 것도 겹친 것으로 본다(`UserRepository.countByLowerLoginId`).
- 기존 아이디는 그대로다: 이미 만든 아이디는 규칙에 어긋나도 바꾸지 않고 그대로 로그인한다. 로그인은 새 아이디 규칙을 보지 않고, 받은 아이디 그대로 먼저 찾은 뒤 없을 때만 소문자로 바꾼 값으로 한 번 더 찾는다.
- 닉네임 규칙(`InputText.nickname`, 가입과 소셜 가입, T-89): 위 검사에 더해 셋을 본다. 이미 저장된 닉네임은 바꾸지 않는다.
  - 보이는 글자가 하나도 없는 값(공백류, 한글 채움 문자 U+3164·U+115F·U+1160·U+FFA0, U+00AD, U+034F, U+180E, U+2061~U+2064, U+206A~U+206F, 태그 문자, 0폭 문자, 변형 선택자만으로 된 값)은 빈 값과 같은 400 `AUTH016`이다.
  - 채움 문자, U+00AD, U+180E, U+2061~U+2064, U+206A~U+206F, 태그 문자(U+E0000~U+E007F)는 섞여 있어도 400 `AUTH047`이다. 변형 선택자와 U+034F는 섞여 있으면 받는다. 태그 문자로 만드는 지역 깃발 이모지는 받지 않는다.
  - 저장 전에 NFC로 맞추고, 길이도 맞춘 값으로 센다.
- 사용자 행 잠금의 대기 제한(`UserRowLock`): 사용자 행을 잠그는 모든 일(위 "refresh 토큰 갱신과 끊긴 토큰"의 목록)이 사용자 행(`auth_users`) 잠금을 기다리는 시간은 5초까지다. 한 요청이 기다린 시간의 합으로 잰다. 넘기면 503 `AUTH048`과 `Retry-After: 5`로 답하고 그 요청의 트랜잭션은 되돌려진다(토큰은 그대로, 쿠키도 바꾸지 않는다. 탈퇴는 아무것도 지우지 않는다. 잇기 확인의 대기 정보도 남는다). PostgreSQL에서는 잠그는 문장 앞에 `SET LOCAL`로 `lock_timeout`과 `statement_timeout`을 함께 `'5000ms'`(로그아웃은 `'4000ms'`)로 두고, 뒤에 둘 다 `DEFAULT`로 돌려 잠그는 동안에만 제한을 둔다. `statement_timeout`은 기다린 시간의 합을 막는다. 잠금을 하나 더 얻을 때는 `UserRowLock.withRemainingWaitLimit`으로 남은 시간만 기다린다. 다른 문장의 잠금 대기는 전과 같다.
- 로그아웃(`AuthService.logout`): 잠금을 얻지 못하면 바로 끝내지 않고 다시 시도한다. 시도는 3번까지, 한 번에 4초까지 기다리고 사이에 0.5초 쉰다(합쳐 13초). 시도 횟수는 요청 하나로 합쳐서 센다. 시도마다 새 트랜잭션이고, 쉬는 동안에는 잠금도 커넥션도 쥐지 않는다. 요청 하나가 한때에 쥐는 커넥션은 하나다. 끝까지 얻지 못하면 503 `AUTH048`과 `Retry-After: 5`다.
- 로그아웃의 순서: refresh 토큰을 끊는 트랜잭션 안에서, 끊은 것을 DB에 보낸 뒤 커밋 전에 Redis에 로그아웃 시각을 적는다. 잠금을 얻지 못했으면 로그아웃 시각을 적지 않고, 로그아웃 시각을 적지 못했으면 끊은 것이 되돌려진다. 어느 쪽이든 실패한 트랜잭션은 토큰과 로그아웃 시각을 그대로 두고, 실패한 로그아웃은 쿠키를 지우지 않는다. 다시 보내면 마저 끝난다. 남는 경우는 로그아웃 시각만 남는 쪽뿐이다: 로그아웃 시각을 적은 뒤 DB 커밋이 실패했거나, 아래 제한 시간을 넘겨 그만둔 쓰기가 이미 Redis에 보내져 뒤늦게 적힌 경우다(응답은 5xx이고 다시 로그아웃하면 된다).
- 로그아웃 시각 쓰기의 제한(`LogoutTimeRecorder.WRITE_LIMIT_MS`): 로그아웃과 탈퇴는 트랜잭션(커넥션, 행 잠금)을 쥔 채 이 쓰기를 하므로 2초까지만 기다린다. 로그아웃은 넘기면 500 `COMMON500`으로 끝나고 끊은 것이 되돌려지며 다시 시도하지 않는다. 탈퇴는 넘기거나 실패해도 경고 로그를 남기고 끝까지 한다(이미 나간 access token은 만료로 끝난다). auth의 Redis 설정(`application*.yml`)은 그대로다. auth가 Redis를 부르는 나머지 한 곳(탈퇴 이벤트 보내기 `UserWithdrawalPublisher`)은 트랜잭션 밖이라 제한을 두지 않았다. 트랜잭션 안에서 로그아웃 시각을 적을 때는 `StringRedisTemplate`을 직접 부르지 말고 `LogoutTimeRecorder`를 쓴다. 쓰기는 따로 둔 스레드(10개까지)에서 하고 제한을 넘기면 그 스레드를 중단시킨다.
- 로그아웃 시각을 적는 곳은 로그아웃, 탈퇴, 역할 낮추기, 계정 끄기다. 뒤의 둘은 아래 "관리자 계정을 바꾸는 규칙"에 있다.
- 로그아웃 하나의 최악 시간: 잠금 대기만으로는 4초 × 3번 + 쉬는 0.5초 × 2번 = 13초다. 로그아웃 시각 쓰기는 잠금을 얻은 시도에서 한 번만 하므로, 마지막 시도가 4초 끝에 잠금을 얻고 쓰기가 2초를 다 쓰면 13초 + 2초 = 15초다. 쓰기를 두 번 하는 요청은 17초까지다(화면은 20초를 기다린다). Redis가 답하지 않을 때 로그아웃 하나가 사용자 행 잠금과 커넥션을 쥐는 시간은 2초까지다.
- 커넥션 풀 대기 제한(지금 값): auth는 Hikari 설정을 따로 두지 않아 기본값이다. 풀 크기 10(`maximum-pool-size`), 커넥션을 기다리는 시간 30초(`connection-timeout`). 30초 안에 커넥션을 얻지 못한 요청은 500 `COMMON500`이다. 이 값은 이번에 바꾸지 않았다.
- 테스트: `LoginValueCheckTest`(로그인 응답, 길이·문자 검사), `TossVerificationServiceTest`, `InputTextTest`, `UserServiceValueCheckTest`, `UserRowLockTest`(PostgreSQL에 보내는 문장과 순서), `UserRowLockWaitTest`(H2에서 잠금을 얻지 못한 갱신·로그아웃의 503, 다시 시도해 끝나는 로그아웃, 로그아웃 시각을 적지 못한 로그아웃, 로그아웃 시각 쓰기가 제한 시간 안에 끝나지 않은 로그아웃), `AuthServiceTest`(로그아웃의 다시 시도, 로그아웃 시각 쓰기의 제한), `OAuthPendingServiceTest`(잇기 확인의 잠금 대기 제한). 테스트는 H2로 돈다. 실제 PostgreSQL에서 `lock_timeout`이 걸리는지는 검증 단계에서 본다.

## 관리자 계정을 바꾸는 규칙 (T-142)

- 관리자 API(`PATCH /api/v1/users/{id}/role`, `PATCH /api/v1/users/{id}/toggle-status`, `DELETE /api/v1/users/{id}`)로 자기 계정의 역할을 바꾸거나, 사용 여부를 바꾸거나, 탈퇴시킬 수 없다. 409 `AUTH051`. 이미 가진 ADMIN을 다시 고르는 것은 200이다.
- 마지막 남은 관리자는 역할을 낮추거나, 끄거나, 탈퇴할 수 없다. 본인 탈퇴도 같다. 409 `AUTH052`이고 아무것도 바뀌지 않는다. 남은 관리자는 ADMIN 역할이 있고, `use_yn = 'Y'`이고, 탈퇴하지 않은 계정만 센다(`LastAdminGuard`). 계정을 켜는 것과 ADMIN으로 올리는 것은 막지 않는다.
- 이미 꺼진 관리자는 켜진 관리자가 없어도 바꿀 수 있다. 관리자 수를 줄이는 코드를 더할 때는 바꾸기 전에 `LastAdminGuard.requireAnotherAdmin`을 부른다. 기다리는 시간은 합쳐 5초까지이고 넘기면 503 `AUTH048`이다.
- 역할과 사용 여부를 바꾸면 바로 적용된다. 역할을 ADMIN에서 USER로 낮추거나 계정을 끄면 바꾼 것을 DB에 보낸 뒤 커밋 전에 로그아웃 시각을 적는다. 적지 못하면 바꾼 것도 되돌리고 500 `COMMON500`이다. 역할이 그대로이거나 올렸을 때, 계정을 켰을 때는 적지 않는다.
- 역할을 낮춰도 refresh 토큰은 끊지 않는다. 그 사용자의 화면은 401을 받고 갱신해 새 역할의 토큰으로 이어서 쓴다.
- 토큰의 발급 시각은 초 단위이고 로그아웃 시각은 밀리초라서, 같은 초에 새로 받은 토큰은 gateway에서 로그아웃 시각 전의 것으로 보인다. 그래서 역할을 낮추거나 계정을 끌 때는 시각을 적은 뒤 다음 초가 될 때까지 기다렸다가 커밋한다(`LogoutTimeRecorder.recordAndWaitForNextSecond`). 갱신은 사용자 행 잠금에서 기다리므로 그 뒤의 초에 토큰을 받는다. 이 두 요청은 1초쯤 걸릴 수 있다. gateway의 비교 규칙은 그대로다.
- 테스트: `UserServiceAdminChangeTest`, `LastAdminGuardTest`, `UserWithdrawalServiceTest`, 실제 PostgreSQL은 `AdminChangePostgresTest`.

## 본인 확인은 기본으로 꺼져 있음 (T-89)

- `/api/v1/auth/toss/request`, `/api/v1/auth/toss/confirm`을 부르는 화면이 없어 기본으로 닫았다. 컨트롤러와 `TossVerificationService`는 `auth.identity-verification.enabled`가 `true`일 때만 등록된다. 꺼져 있으면 두 경로는 없는 경로와 같은 404 `COMMON404`이고 본인 확인 서비스로 나가는 호출도 없다. 코드와 테이블(`auth_toss_verifications`)은 남아 있고, 탈퇴는 전처럼 이 테이블의 행을 지운다.
- gateway의 공개 경로에도 두 경로가 없다(T-88). 토큰 없는 요청은 gateway에서 401이고, 토큰이 있으면 auth까지 가서 위의 404를 받는다. 로그인 없이 다시 열려면 `JwtAuthorizationFilter`의 공개 경로에도 넣어야 한다.
- 켜려면 auth의 `application*.yml`에 `auth.identity-verification.enabled: true`를 넣거나 환경 변수 `AUTH_IDENTITYVERIFICATION_ENABLED=true`를 준다. 지금 이 값을 켜 둔 설정은 없다.
- 다시 켜기 전에 먼저 할 일: 로그인 없이 시작한 확인을 시작한 브라우저에 묶는다(소셜 로그인 대기 정보를 `oauthPending` 쿠키로 묶는 것과 같은 방식). 이것 없이 켜지 않는다.

## 서버 세션 (T-89)

- auth는 로그인 상태를 서버 세션에 두지 않는다(`SecurityConfig`의 `RequestAttributeSecurityContextRepository`). `sessionCreationPolicy`는 어떤 값으로도 부르지 않는다. 부르면 Spring Security가 `SessionManagementFilter`를 더해, 세션이 있는 브라우저의 응답마다 `JSESSIONID`를 새로 내린다. 요청마다 gateway가 넣은 헤더로 인증을 세우고, 로그인·갱신·보통 API의 응답에는 `JSESSIONID`가 없다.
- 세션은 소셜 로그인 구간에만 있다. `/oauth2/authorization/{provider}`가 만들고 콜백(`/login/oauth2/code/{provider}`)이 읽는다. Spring Security가 `state`를 여기에 두고 콜백에서 맞춰 보기 때문이다. 콜백이 성공하면 세션 id가 바뀌어 콜백 응답에도 `JSESSIONID`가 있다. 이 세션에는 로그인 정보가 없어, 이 쿠키로는 로그인한 것이 되지 않는다.
- 테스트: `ServerSessionTest`(실제 필터 체인과 내장 서버, 지어낸 소셜 서버).

## 소셜 로그인 확인 단계 (T-66a, T-66b)

흐름: 로그인 화면의 소셜 버튼 → `GET /oauth2/authorization/{provider}` → 소셜 사이트 → `GET /login/oauth2/code/{provider}`(콜백) → auth가 대기 정보(pending)를 만들고 auth-ui로 돌려보냄(`?oauth_pending=<토큰>&status=<상태>`) → auth-ui가 `GET /api/v1/auth/oauth/pending/{token}`으로 조회 → `POST .../confirm/{token}`(로그인) 또는 `POST .../register`(가입).

- gateway는 이 확인 단계의 요청 셋을 토큰 없이 auth로 넘긴다(T-66, `JwtAuthorizationFilter`의 공개 경로). 로그인 전이라 access token이 없는 요청이다. auth의 `SecurityConfig`도 셋을 `permitAll`로 둔다.

  | 메서드 | 경로 | 여는 모양 |
  |---|---|---|
  | GET | `/api/v1/auth/oauth/pending/{token}` | `pending/` 아래 한 마디 |
  | POST | `/api/v1/auth/oauth/confirm/{token}` | `confirm/` 아래 한 마디 |
  | POST | `/api/v1/auth/oauth/register` | 정확히 이 경로 |

  - 디코드한 경로가 위 모양과 정확히 같을 때만 연다. `{token}` 자리는 영문·숫자·`-`·`_` 1~128자 한 마디다. 다른 메서드, 덧붙은 마디, 끝 슬래시, 확장자가 붙은 경로는 토큰이 없으면 401이다. 점 조각, 겹친 빗금, 인코딩된 빗금·점·역빗금, NUL, 세미콜론, 디코드 뒤에도 남는 퍼센트가 든 경로는 그 전에 400이다(아래 "게이트웨이의 오류 응답과 로그의 주소").
  - `/api/v1/auth/oauth/` 전체를 연 것이 아니다. `/api/v1/auth/oauth/connections`는 로그인이 필요하다.
  - 이 셋에서도 밖에서 보낸 `X-User-*` 헤더는 지워진다. 유효한 토큰이 붙어 오면 다른 공개 경로처럼 토큰의 사용자로 헤더를 붙인다.
  - 테스트: `JwtAuthorizationFilterTest`(셋의 통과, 다른 메서드, 경로 변형의 401과 400, `connections`, 헤더 지우기).
- 대기 정보의 상태(`CustomOAuth2UserService`):

  | 상태 | 조건 | 할 수 있는 것 |
  |---|---|---|
  | `existing` (이미 이어진 계정 로그인) | 이 소셜 계정(provider + provider의 사용자 id)이 `auth_user_oauth`에 저장된 연동과 같다. 이메일은 보지 않는다 | confirm으로 그 통합계정에 로그인 |
  | `link` (같은 이메일 잇기, T-66b) | 이어져 있지 않은데, 소셜 계정의 이메일과 같은 이메일의 통합계정이 있고 아래 "잇는 조건"이 모두 참이다 | 확인 화면에서 "이 계정에 잇기"를 누르면 confirm이 연동을 만들고 그 통합계정에 로그인 |
  | `email_in_use` (거절) | 이어져 있지 않은데, 같은 이메일의 통합계정이 있고 잇는 조건 가운데 하나라도 아니다 | 없음. 조회·confirm·register 모두 409 `AUTH044` |
  | `new` (새 가입) | 이어져 있지 않고 같은 이메일의 통합계정도 없다(이메일이 없는 소셜 계정 포함) | register로 새 통합계정 가입 |

- 같은 이메일 잇기(T-66b, 주인 결정 2026-12-24): 같은 이메일의 다른 소셜 계정은 양쪽 다 확인된 이메일일 때만, 확인 화면을 거쳐 같은 통합계정에 잇는다. 잇는 조건(모두 참이어야 한다. `CustomOAuth2UserService.linkTarget`, `OAuthEmailLink`):
  1. 지금 로그인하는 소셜 쪽이 그 이메일을 확인했다고 알려 준다(아래 "소셜 쪽이 이메일을 확인했는지").
  2. 통합계정의 이메일이 "확인된 소셜 이메일"로 저장된 것이다: `auth_users.email_verified_yn = 'Y'`(V7). 이메일 칸이 채워져 있다는 것만으로는 확인된 것으로 치지 않는다. 그래서 아이디·비밀번호 계정은 대상이 아니고, V7 전에 만들어진 소셜 가입 계정은 처음 가입한 소셜로 다시 로그인해 표식이 `Y`로 오른 뒤에야 대상이 된다(아래 `email_verified_yn`).
  3. 그 통합계정이 쓰는 계정이다(`use_yn = 'Y'`, 탈퇴 아님). 탈퇴한 계정은 이메일이 비워져 있어 찾아지지도 않는다.
  4. 그 통합계정에 같은 provider의 다른 소셜 계정이 이어져 있지 않다(한 통합계정에 provider마다 하나).
  5. 같은 이메일로 보이는 통합계정이 하나뿐이다.
- 잇기는 사용자가 확인 화면에서 누른 뒤에만 한다. 대기 정보를 만들 때와 조회할 때는 연동을 만들지 않고, 잇기 전에는 로그인되지 않는다. 확인 화면에는 가린 이메일과 어느 소셜을 잇는지만 보인다(닉네임은 응답에 싣지 않는다). 확인 요청은 기존 `POST .../confirm/{token}`을 그대로 쓴다(새 경로 없음, gateway와 `SecurityConfig`는 그대로). 그래서 브라우저 묶음(쿠키)과 "찾고 지우기"를 그대로 탄다. confirm은 `link` 대기 정보를 받으면 그 계정 행을 잠그고(`SELECT ... FOR UPDATE`) 위 조건 1~5를 모두 다시 본 뒤 연동을 만든다(T-82b부터 조건 5도 다시 본다: 잠근 뒤 같은 이메일의 계정을 다시 찾아 그 계정 하나뿐일 때만 잇는다). 그 사이 계정이 정지됐으면 403 `AUTH013`, 조건이 깨졌으면 409 `AUTH044`, 이 소셜 계정이 다른 곳에서 먼저 이어졌으면 410 `AUTH018`(다시 소셜 로그인부터)이다.
- 거절되는 경우는 모두 409 `AUTH044`이고 문구가 같다: 지금 소셜 쪽이 이메일을 확인하지 않음, 계정 쪽 표식 없음(옛 계정, 아이디·비밀번호 계정), 정지된 계정, 같은 provider의 다른 계정이 이미 이어짐, 같은 이메일로 보이는 계정이 둘 이상. 어느 이유인지와 어떤 방법으로 가입됐는지는 알리지 않는다.
- 확인 화면(auth-ui)에서 confirm이 거절된 뒤(T-78): 409·410과 계정이 없어졌거나 쓸 수 없는 거절(404 `AUTH009`, 403 `AUTH013`)이면 로그인 화면으로 돌아가 오류 줄에 까닭을 보인다. 5xx와 네트워크 오류는 확인 화면에 남아 다시 누를 수 있다. 서버 문구는 화면이 아는 코드일 때만 보이고, 모르는 코드이거나 코드가 없으면 화면의 기본 문구다(`authFlow.js`의 `confirmFailure`, `failureMessage`). 주소의 `oauth_pending`은 화면이 열릴 때 지우므로 뒤로 가거나 새로 고쳐도 확인 화면이 다시 뜨지 않는다.
- 거절 로그(T-82b): 응답은 까닭을 가리지만 서버 로그에는 대상 계정의 내부 id와 까닭 코드를 남긴다. 이메일, 소셜 쪽 사용자 id, 토큰은 남기지 않는다.

  | 자리 | 로그 |
  |---|---|
  | 대기 정보를 만들 때 잇지 않기로 함(`email_in_use`) | `[CustomOAuth2UserService] 같은 이메일의 통합계정이 있지만 이을 조건이 아니어서 잇지 않음 - userId: <내부 계정 id>, provider: <provider>, reason: <코드>`. 같은 이메일의 계정이 여럿이면 id 자리에 `(2개)`처럼 수가 남는다 |
  | 잇기 확인(`link`의 confirm) 거절 | `[OAuthPendingService] 소셜 계정 잇기 확인 거절 - userId: <내부 계정 id>, provider: <provider>, reason: <코드>` |
  | 로그인 확인(`existing`의 confirm) 거절 | `[OAuthPendingService] 소셜 로그인 확인 거절 - userId: <내부 계정 id>, provider: <provider>, reason: <코드>` |
  | `email_in_use` 대기 정보로 온 조회·confirm·register | `[OAuthPendingService] 소셜 로그인 대기 요청 거절 - userId: -, provider: <provider>, reason: EMAIL_IN_USE`. 이 대기 정보에는 대상 계정이 없다. 어느 계정 때문인지는 대기 정보를 만들 때의 줄에 있다 |

  까닭 코드(`OAuthEmailLink.Reject`): `PROVIDER_EMAIL_UNVERIFIED`(지금 소셜 쪽이 이메일을 확인하지 않음), `EMAIL_NOT_UNIQUE`(같은 이메일의 계정이 그 계정 하나가 아님), `ACCOUNT_NOT_FOUND`, `ACCOUNT_DISABLED`(정지·탈퇴), `ACCOUNT_EMAIL_UNVERIFIED`(계정 쪽 표식 없음), `EMAIL_MISMATCH`(계정의 이메일이 달라짐), `PROVIDER_ALREADY_LINKED`(그 계정에 같은 provider가 이미 이어짐), `SOCIAL_ACCOUNT_ALREADY_LINKED`(이 소셜 계정이 먼저 다른 곳에 이어짐), `LINK_NOT_FOUND`(저장된 연동이 없거나 다른 계정의 것), `EMAIL_IN_USE`.
- 이은 뒤에는 그 소셜 계정(provider + provider의 사용자 id)으로 `existing`이 되어 로그인된다. 소셜 쪽 이메일이 나중에 바뀌어도 연동은 provider의 사용자 id로 유지된다.
- 이메일 저장과 비교(T-82b, V9): 새로 저장하는 이메일은 앞뒤 공백을 떼고 소문자(`Locale.ROOT`)로 맞춘 값이다(`OAuthEmailLink.normalize`). V9 전에 저장된 행의 값은 바꾸지 않는다. 같은 이메일의 계정 찾기와 이미 가입된 이메일 판정은 DB의 `lower(btrim(email))`가 자바가 맞춘 값과 같은지로 본다(`UserRepository.findAllByNormalizedEmail`, `markEmailVerified`). 그래서 대소문자나 앞뒤 공백이 섞여 저장된 옛 행도 찾아지고 그 행은 그대로 남는다. 구글의 점·더하기 주소 같은 변형은 다른 이메일이다.
  - V9은 `lower(btrim(email))`에 유일 인덱스 `uq_auth_users_email_lower`(`btrim(email) <> ''`인 행만)를 건다. 행의 값은 바꾸지 않는다. `uq_auth_users_email`(V3, 글자 그대로)은 그대로 있다. 그래서 앞뒤 공백·대소문자만 다른 이메일의 계정이 둘 생기지 않는다. `findAllByNormalizedEmail`의 조건은 이 인덱스와 같은 꼴(`lower(btrim(email)) = ?`와 `btrim(email) <> ''`)이라 그 인덱스를 탈 수 있다.
  - V9은 먼저 앞뒤 공백·대소문자만 다른 중복이 몇 묶음인지 세고(`lower(btrim(email))` 기준), 0이 아니면 오류로 멈춘다(오류 문구에는 수만 있고 이메일은 없다). 마이그레이션은 한 트랜잭션이라 멈추면 인덱스·CHECK도 적용되지 않고 auth가 뜨지 않는다. 운영 반영 전에 같은 수를 읽기 전용으로 먼저 센다(쿼리는 마이그레이션 파일 머리말에 있다).
  - 한계(영문·숫자가 아닌 글자가 든 이메일): 자바의 소문자 변환과 DB의 `lower()`는 일부 글자에서 결과가 다를 수 있다. 조회는 DB가 저장된 값에 `lower(btrim())`를 한 결과를 자바가 맞춘 값과 견주므로, 두 결과가 다른 이메일은 같은 이메일로 찾지 못해 잇지 않는다. 그런 이메일로 새로 가입하려다 `uq_auth_users_email`이나 `uq_auth_users_email_lower`에 걸리면 409 `AUTH044`다. 어느 쪽이든 잇지 않는 쪽으로 간다. 또 자바의 `trim()`은 탭·줄바꿈도 떼지만 `btrim()`은 빈칸만 뗀다. 앞뒤에 탭이나 줄바꿈이 든 채 저장된 옛 행은 찾지 못하고, 마찬가지로 잇지 않는다.
  - 되돌리기는 마이그레이션 파일 머리말에 있다(인덱스와 CHECK 삭제). V9은 행의 값을 바꾸지 않으므로 데이터는 되돌릴 것이 없다.
- 긴 이메일(T-82b): 소셜 쪽이 준 이메일이 맞춘 뒤에도 `auth_users.email` 칸(100자)보다 길면 이메일이 없는 소셜 계정으로 다룬다(`CustomOAuth2UserService`). 대기 상태는 `new`이고 가입하면 이메일을 저장하지 않으며 표식은 `N`이다. 같은 이메일의 계정을 찾지도 않는다(그 길이의 이메일은 저장된 적이 없다). `[CustomOAuth2UserService] 이메일이 길어 저장하지 않음 - provider: <provider>` 한 줄을 남기고 이메일 원문은 남기지 않는다. 전에는 가입에서 500이었다.
- `email_verified_yn`(V7): `Y`로 쓰는 곳은 둘이다. (가) 소셜 가입(register)이 확인된 이메일을 저장할 때. (나) 이미 이어진 소셜 계정으로 로그인(`existing`의 confirm)할 때, 소셜 쪽이 이메일을 확인했다고 알려 주고 그 이메일이 계정에 저장된 이메일과(앞뒤 공백을 떼고 소문자로 맞춘 값으로) 같을 때(`OAuthPendingService.markEmailVerifiedIfConfirmed`, `UserRepository.markEmailVerified`). 기본값은 `N`이고 V7 전에 있던 행은 모두 `N`으로 남으므로, 그 전에 소셜로 가입한 계정은 (나)로 `Y`가 된다. (나)는 소셜 쪽이 확인됨을 주지 않거나 이메일이 다르면 `N` 그대로 두고, `Y`를 `N`으로 내리지 않고, 저장된 이메일이 없는 계정에 이메일을 채우지 않고, 저장된 이메일을 바꾸지 않는다. 아이디·비밀번호 계정(`auth_provider = 'LOCAL'`)과 정지·탈퇴 계정은 올리지 않는다. 올릴 때 `[OAuthPendingService] 소셜 쪽이 확인한 이메일이 저장된 이메일과 같아 확인 표식을 올림 - userId: <내부 계정 id>, provider: <provider>` 한 줄을 남긴다. 이 칸은 `Y`와 `N`만 받는다(V9의 CHECK `ck_auth_users_email_verified_yn`. 다른 Y/N 칸에는 CHECK가 없다). 탈퇴는 이메일을 비우면서 `N`으로 되돌린다. 지금 auth에는 계정의 이메일을 바꾸는 기능이 없다. 만들 때는 이 값을 함께 `N`으로 되돌려야 한다. 한계: 이 표식은 가입 때나 이어진 소셜 계정으로 로그인한 때에 소셜 쪽이 그 이메일을 확인했다는 뜻이고, 그 뒤에도 그 이메일을 쓰고 있는지는 다시 확인하지 않는다(소셜 쪽 이메일이 나중에 달라져도 `Y`는 그대로다). 되돌리기는 마이그레이션 파일 머리말에 있다(칸 삭제, 이전 버전 auth는 이 칸을 읽지 않는다).
- 감사 로그: 연동을 만들면 `[OAuthPendingService] 감사: 소셜 계정 연동 - userId: <내부 계정 id>, provider: <provider>, at: <시각>` 한 줄을 남긴다. 이메일과 소셜 쪽 사용자 id는 남기지 않는다.
- 이미 이어진 계정의 confirm은 연동을 새로 만들지 않고, 저장된 연동이 그 계정의 것인지 한 번 더 본 뒤에만 로그인시킨다. 거절 때 화면은 서버가 준 문구 "이미 가입된 이메일이에요. 처음 가입한 방법으로 로그인해 주세요."를 로그인 화면에 보인다. 어떤 방법으로 가입됐는지는 알리지 않는다.
- 소셜 쪽이 준 글자 값의 검사(T-89, `CustomOAuth2UserService`): 제어 문자(NUL 포함)가 든 값은 DB까지 가지 않는다. 이메일이면 견줄 수 없는 이메일로 보아 `email_in_use`가 되고(잇지도 가입하지도 않는다), 닉네임이면 그 글자를 빼고 쓰며 남는 것이 없으면 닉네임이 없을 때와 같다. 소셜 사용자 id면 id가 없을 때와 같은 로그인 실패(`oauth_failed`)다. 앞뒤 공백을 떼기 전의 값으로 본다.
- 소셜 쪽이 이메일을 확인했는지: 구글은 `email_verified`, 카카오는 `kakao_account.is_email_valid`와 `is_email_verified`가 모두 참일 때 확인된 것으로 본다. 대기 정보(`PendingEntry.emailVerified`)에 들고 있다. 가입(register)은 확인된 이메일만 `auth_users.email`과 `auth_user_oauth.email`에 저장하고, 확인되지 않은 이메일은 저장하지 않는다(가입은 받는다). 확인된 이메일을 저장한 계정에는 `auth_users.email_verified_yn = 'Y'`를 함께 남긴다(T-66b, V7). 이유: `auth_users.email`은 NULL을 허용하고 `uq_auth_users_email`은 NULL끼리 부딪히지 않아 마이그레이션 없이 되고, 카카오는 이메일이 없거나 확인되지 않은 계정이 흔해 가입을 거절하면 쓸 수 없는 사용자가 생긴다. 그래서 T-66a 배포 뒤에 소셜 가입으로 저장된 이메일은 "소셜 쪽이 확인한 이메일"이다. 그 전에 저장된 행은 확인 여부를 알 수 없어 V7이 모두 `N`으로 둔다.
- 대기 정보는 소셜 로그인을 한 브라우저에 묶인다. 콜백이 추측할 수 없는 값(256비트 난수)을 쿠키 `oauthPending`으로 내리고(`HttpOnly; Secure; Path=/api/v1/auth/oauth; Max-Age=600; SameSite=Strict`, Domain 없음) 같은 값을 대기 정보와 함께 둔다. 조회·confirm·register는 주소의 토큰과 이 쿠키가 함께 맞을 때만 된다. 쿠키가 없거나 틀리면 없는 토큰·만료된 토큰과 같은 410 `AUTH018`이다. confirm·register가 성공하면 쿠키를 지운다.
- `SameSite=Strict`인 이유: 이 쿠키를 싣는 요청은 auth-ui(`auth.zemnnni.com`)가 gateway(`api.zemnnni.com`)로 보내는 fetch뿐이고 둘은 같은 사이트다. 쿠키는 소셜 사이트에서 돌아오는 콜백 응답이 내리는데, 최상위 이동의 응답이라 Strict여도 저장된다. 확인(2026-12-24, Chromium 153, 로컬 흉내 서버 셋: 다른 사이트 역할 `127.0.0.1`, 콜백·API 역할 `localhost`의 한 포트, 화면 역할 `localhost`의 다른 포트): 다른 사이트에서 302로 돌아올 때와 그 사이트의 문서가 이동시킬 때 모두, 화면의 `credentials: 'include'` GET·POST에 쿠키가 실렸다. 경로 밖(`/api/v1/auth/silent`) 요청, `credentials` 없는 요청, 다른 사이트 문서가 보낸 요청에는 실리지 않았다. Lax도 같은 결과여서 더 좁은 Strict를 골랐다. Firefox·Safari와 운영 도메인(https)에서는 확인하지 않았다.
- 같은 토큰은 한 번만 쓰인다. confirm·register는 대기 정보를 "찾고 지우기"를 한 번에 하고(`OAuthPendingStore.consume`), 동시에 온 요청 가운데 하나만 지나간다. 나머지는 410 `AUTH018`이다. 조회는 지우지 않는다.
- 저장소(`OAuthPendingStore`)는 auth 프로세스의 메모리다. 수명 10분, 만료는 읽을 때 검사하고 1분마다 청소한다(Spring 공유 스케줄러. 토큰마다 스레드를 만들지 않는다). 상한은 10,000건이고, 차면 만료된 것을 치운 뒤 가장 오래된 것부터 지운다. 운영 auth는 `replicas: 1`(`k8s/04-auth-backend.yaml`)이라 맞는다. 인스턴스를 둘 이상으로 늘리려면 저장소를 먼저 Redis 같은 공유 저장소로 옮겨야 한다(콜백을 받은 인스턴스와 조회를 받은 인스턴스가 다르면 410이 된다). auth를 다시 띄우면 진행 중이던 소셜 로그인은 처음부터 다시 해야 한다.
- 요청 수 제한은 gateway가 한다(아래 "공개 인증 경로의 요청 수 제한").
- 로그: 소셜 로그인 흐름이 스스로 남기는 로그에는 내부 사용자 ID, provider, 상태만 있다. 쿠키 값, 이메일, 소셜 쪽 사용자 id는 남기지 않는다. 거절된 요청(410, 409 등)을 남기는 공통 오류 로그(`GlobalExceptionHandler`, `myworld-common`)는 주소를 가려서 적는다(T-69): 쿼리 문자열과 `;` 뒤 경로 매개변수는 남기지 않고, 영문·숫자·`-`·`_`가 20자 이상 이어진 값이 든 경로 조각은 `{redacted}`로 바꾼다. 그래서 대기 토큰은 이 로그에 `/api/v1/auth/oauth/pending/{redacted}`처럼 남는다. gateway가 남기는 로그의 주소도 같은 규칙으로 가린다(아래 "게이트웨이의 오류 응답과 로그의 주소"). 짧은 id와 보통 낱말 경로는 그대로 남고, 20자를 넘는 id(ULID 등)도 함께 가려진다. 응답 본문의 `instance`는 요청한 쪽이 이미 아는 값이라 그대로다. Go 서비스의 공통 오류 로그(`go-common/response`의 `Fail`)는 주소 대신 메서드와 라우트 꼴을 `route`에 적는다(T-141, 예: `GET /api/v1/invest/stocks/{code}`). 하위 라우터에 닿기 전(멤버십 확인 등)이라 꼴을 모르면 서비스 이름까지만 적는다. `/api/v1/<이름>`(이름은 영문 소문자와 `-`로만 된 20자 미만)은 그대로 적고 뒤에 더 있으면 `/*`를 붙인다(`GET /api/v1/invest/*`). `/health`는 그대로 적고, 그 밖의 주소는 `/*`만 적는다. 규칙은 `go-common/redact`의 `Route`에 있고, 그 바탕인 `Path`·`RequestPath`는 Java 테스트와 같은 입력 표로 결과가 같음을 본다(T-85). 화면에 보이는 이메일은 가린 값이다(`h***@example.com`. @ 앞이 한 글자이거나 @가 없으면 `***`만).
- 같은 확인된 이메일의 가입이 동시에 오면 `auth_users.email`의 unique 제약(`uq_auth_users_email`)에서 하나만 들어간다. 대소문자나 앞뒤 공백만 다른 이메일도 같은 값으로 맞춰 저장하므로 같은 제약에 걸리고, 옛 행과 앞뒤 공백·대소문자만 달라 `lower(btrim(email))` 인덱스(`uq_auth_users_email_lower`, V9)에 걸린 경우도 같게 처리한다(T-82b). 나머지는 register가 제약 위반을 잡아 409 `AUTH044`(이미 가입된 이메일일 때와 같은 코드와 문구)로 답하고 계정을 만들지 않는다. 제약 위반 때 Hibernate가 따로 남기는 줄에는 넣으려던 이메일이 들어가므로, auth는 그 로거(`org.hibernate.engine.jdbc.spi.SqlExceptionHelper`)를 `application.yml`에서 껐다. 다른 SQL 오류도 이 줄은 남지 않고, 처리되지 않은 예외는 지금처럼 공통 오류 로그에 남는다.
- 같은 소셜 계정(provider + provider의 사용자 id)의 가입·연동이 동시에 오면 `auth_user_oauth`의 unique 제약(`uq_user_oauth_provider_uid`)에서 하나만 들어간다(T-66b). 나머지는 register·confirm이 제약 위반을 잡아 409로 답하는데, 코드는 두 경우로 나뉜다. 소셜 쪽이 확인한 이메일이 있는 같은 소셜 계정의 동시 가입에서는 진 쪽이 계정을 넣을 때 이메일 제약(`uq_auth_users_email`)에 먼저 걸려 409 `AUTH044`다. 이메일이 없거나 확인되지 않아 저장하지 않는 경우는 `uq_user_oauth_provider_uid`에 걸려 409 `AUTH045`("이미 가입된 소셜 계정이에요. 다시 로그인해 주세요.")다. 어느 쪽이든 진 쪽의 트랜잭션이 되돌려져 계정은 하나, 연결 줄도 하나만 남는다. 전에는 500이었다. 제약 위반 문구(`Key (provider, provider_uid)=(...)`)에는 소셜 쪽 사용자 id가 들어 있어 auth는 그 예외를 로그에 남기지 않고, Hibernate의 줄은 위 로거 설정으로 남지 않는다.
- 동시 가입에서 진 쪽의 대기 토큰은 쓰인 것으로 처리된다(제약 위반 전에 "찾고 지우기"가 끝났다). 그 뒤에는 쿠키가 있어도 410 `AUTH018`이고, 소셜 로그인부터 다시 해야 한다. 이메일 동시 가입(`AUTH044`)에서 진 쪽도 같다.
- 콜백 성공 처리(`OAuth2AuthenticationSuccessHandler`)는 T-66a 전에는 대기 토큰을 읽는 줄에서 `ClassCastException`이 났다(`String.valueOf(principal.getAttribute(..))`가 `valueOf(char[])`로 컴파일됨). 그래서 소셜 로그인은 콜백에서 멈췄다. T-66a에서 함께 고쳤다.
- 테스트: `OAuthPendingStoreTest`(브라우저 묶기, 동시 사용, 만료·상한, 스레드 수, 이메일 가리기), `CustomOAuth2UserServiceTest`(상태 판정, 잇는 조건, 이메일 비교, 이메일 확인 여부), `OAuthPendingServiceTest`(쿠키 없이는 안 됨, 조건이 아니면 잇지 않음, 눌러야 이어짐과 다시 보기, 감사 로그, 확인된 이메일만 저장과 표식, 동시 confirm·register, 같은 이메일·같은 소셜 계정의 동시 가입, 대소문자만 다른 이메일의 동시 가입, 긴 이메일, 잠근 뒤 조건 5 다시 보기, 거절 로그), `UserEmailMigrationTest`(V9의 순서와 내용, V9이 행의 값을 바꾸지 않음, CHECK가 Y/N이 아닌 값을 거절, 대소문자·공백이 섞인 기존 행도 찾고 그 행이 그대로 남음. 메모리 DB라 중복 세기와 `lower(btrim(email))` 인덱스는 실제 PostgreSQL에서 따로 본다), `SqlErrorLogSettingTest`(SQL 오류 로거가 꺼져 있음), auth-ui의 `oauthLink.test.js`(잇기 화면, 눌렀을 때만 요청), `OAuthPendingControllerTest`(쿠키 전달·삭제, 콜백 쿠키 속성, 로그에 토큰 없음).

## 켜진 소셜 로그인과 꺼진 제공자 (T-84a)

- 소셜 제공자는 환경 변수로 켠다(`OAuth2Config`). `GOOGLE_CLIENT_ID`와 `GOOGLE_CLIENT_SECRET`가 둘 다 있으면 `google`, `KAKAO_CLIENT_ID`와 `KAKAO_CLIENT_SECRET`가 둘 다 있으면 `kakao`가 켜진다. 하나만 있거나 비어 있으면 꺼진 것이다. 켜진 제공자는 `OAuthProviderRegistry`가 들고 있고, 하나도 없으면 비어 있다.
- `GET /oauth2/providers`(공개)는 켜진 제공자의 이름만 돌려준다: `{"success":true,"data":["google","kakao"]}`. 순서는 `google`, `kakao`이고 없으면 `"data":[]`다. client id 같은 설정값은 싣지 않는다. 경로를 `/oauth2/` 아래에 둔 까닭: gateway가 `/oauth2/**`를 이미 공개 경로로 두고 auth로 보내고 있어 gateway를 고치지 않아도 로그인 전 화면이 부를 수 있다. `/api/v1/auth/oauth/**`는 gateway 공개 목록에 없다.
- `GET /oauth2/authorization/{provider}`에 꺼졌거나 모르는 제공자가 오면 `DisabledOAuthProviderFilter`가 로그인 화면(`oauth2.auth-ui-url`)으로 302를 보내며 `?error=oauth_provider_unavailable`을 싣는다("지금은 이 방법으로 로그인할 수 없어요"). 전에는 Spring Security가 500을 보내 브라우저에 Spring Boot의 기본 오류 화면(Whitelabel)이 떴다. 제공자 이름은 대소문자를 가린다(`KAKAO`는 모르는 제공자다). 요청에 든 제공자 이름은 돌아가는 주소와 로그에 옮기지 않는다. 돌려보내는 것은 GET뿐이다. 그 밖의 메서드로 오면 405(`Allow: GET`)다(T-82b).
- 소셜 로그인 실패(T-82b): `OAuth2AuthenticationFailureHandler`도 로그인 화면(`oauth2.auth-ui-url`)으로 302를 보내며 `error` 쿼리에 정해진 코드만 싣는다. 사용자가 소셜 쪽에서 취소하면(OAuth2 오류 코드 `access_denied`) `oauth_cancelled`, 그 밖의 실패는 모두 `oauth_failed`다. 콜백 주소(`/login/oauth2/code/{provider}`)를 값 없이 열거나 지어낸 값으로 열어도 `oauth_failed`다. 예외 문구와 요청에서 온 값(`error`, `error_description`)은 주소에 옮기지 않는다. 서버 로그에는 `[OAuth2AuthenticationFailureHandler] OAuth2 로그인 실패 - type: <예외 종류>, errorCode: <OAuth2 오류 코드>, cause: <원인 예외 종류>, result: <안내 코드>`만 남긴다. 예외 문구에는 소셜 쪽 응답이 섞일 수 있어 남기지 않고, 오류 코드는 영문·숫자·`_`·`.`·`-` 밖의 글자를 `?`로 바꿔 64자까지만 적는다. 전에는 다른 사이트(`oauth2.failure-redirect-url`, 기본값 portfolio의 `/login`)로 보내며 `error`에 예외 문구를 실었다. 그 설정은 더 읽지 않고 `application.yml`에서 지웠고, `k8s/04-auth-backend.yaml`의 `OAUTH2_FAILURE_REDIRECT_URL`도 지웠다.
- 안내 코드는 `oauth_provider_unavailable`, `oauth_cancelled`, `oauth_failed` 셋이다. 로컬 스택은 `OAUTH2_AUTH_UI_URL`을 주지 않아 기본값(운영 주소)으로 돌아간다.
- 화면(T-84b, `apps/myworld-auth-ui-web/src/social.js`): auth-ui는 열릴 때 `GET /oauth2/providers`를 한 번 읽어(세션 확인과 함께, 쿠키 없이, 5초 제한) 켜진 제공자의 버튼만 그린다. 버튼이 있는 이름은 `google`, `kakao`뿐이고 이 순서로 그린다. 응답에 든 모르는 이름은 버린다. 켜진 것이 없으면 "또는" 구분선도 그리지 않는다. 읽기에 실패하면(연결 실패, 시간 초과, 오류 응답, JSON이 아닌 본문) 없는 것과 같이 버튼을 보이지 않는다. 아이디·비밀번호 로그인은 목록과 상관없이 된다. 목록이 오기 전에 로그인 화면이 먼저 뜨면 구분선과 버튼 두 개만큼의 자리를 보이지 않게(`visibility: hidden`, 누를 수 없음) 잡아 둔다. 그래서 둘 다 켜져 있으면 화면이 밀리지 않고, 하나만 켜졌거나 없으면 그만큼 줄어든다. 가입 화면에는 전부터 소셜 버튼이 없다.
- 로그인 화면은 주소의 `error` 쿼리에서 코드 셋만 읽어 오류 줄에 보인다: `oauth_provider_unavailable`("지금은 이 방법으로 로그인할 수 없어요."), `oauth_cancelled`("로그인을 취소했어요."), `oauth_failed`("소셜 로그인에 실패했어요. 다시 시도해 주세요."). 소셜 버튼이 하나도 없으면 취소를 뺀 둘은 "지금은 소셜 로그인을 쓸 수 없어요."로 보인다(T-78). 모르는 값은 무시하고, 주소로 받은 값을 화면에 그대로 넣지 않는다. 읽은 뒤에는 아는 값이든 아니든 주소에서 `error`만 지운다(`redirect_uri`는 남는다). 셋 다 auth가 보내는 코드다(위의 꺼진 제공자 안내와 소셜 로그인 실패).
- 오류 화면(`ErrorPageConfig`): auth에서 컨트롤러 밖(필터, 서블릿 컨테이너)에서 난 오류는 `/error`로 넘어간다. `Accept`가 HTML인 요청에는 짧은 안내("요청을 처리할 수 없어요")와 로그인 화면 링크만 있는 화면을, 그 밖의 요청에는 JSON(`timestamp`, `status`, `error`, `path`)을 낸다. 상태 코드는 그대로이고, 요청에서 온 값과 오류 내용은 안내 화면에 싣지 않는다. 컨트롤러 안의 오류(없는 경로의 404 포함)는 전부터 `GlobalExceptionHandler`의 JSON이다. T-82b에서 더한 것:
  - 이 오류 응답(안내 화면과 JSON)에 `Cache-Control: no-store`와 `X-Content-Type-Options: nosniff`를 싣는다. Spring Security의 방화벽이 요청을 필터에 들이기 전에 거절하면(주소에 `;`가 든 요청의 400 등) 보안 머리를 쓰는 필터를 거치지 않아 두 머리가 빠져 있었다.
  - `/error`를 직접 열면 404다(브라우저에는 안내 화면, 그 밖에는 JSON). 전에는 500이었다. Spring Boot의 기본 오류 화면은 `application.yml`의 `server.error.whitelabel.enabled: false`로 껐다.
  - Tomcat이 서블릿에 넘기기 전에 스스로 거절하는 요청(인코딩된 빗금 `%2F`가 든 주소의 400 등)은 `/error`를 거치지 않고 Tomcat의 오류 밸브가 답한다. 그 밸브를 바꿔(`ErrorPageConfig.GuideErrorReportValve`) Tomcat 기본 화면("HTTP Status 400 – Bad Request") 대신 같은 안내 화면(브라우저)이나 짧은 JSON(`timestamp`, `status`, `error`)을 내고 같은 두 머리를 싣는다. 응답에 서버 종류·버전은 없다(`Server` 머리도 보내지 않는다).
  - gateway(`api.zemnnni.com`)가 auth로 보내지 않는 경로의 오류는 gateway가 답한다. gateway의 라우트에는 `/error`가 없어 그 주소는 auth에 닿지 않는다. gateway가 내는 화면은 아래 "게이트웨이의 오류 응답과 로그의 주소"에 있다(T-66).
- 테스트: `OAuthProviderAvailabilityTest`(제공자 0개·1개·2개에서 목록과 시작 요청의 응답, GET이 아닌 시작 요청의 405, 콜백 직접 열기와 값 없는 콜백, 취소와 실패의 안내 코드, 기본 오류 화면 대신 안내, 오류 응답의 두 머리, `/error` 직접 열기, Tomcat이 거절한 400), `OAuth2AuthenticationFailureHandlerTest`(안내 코드, 로그에 예외 문구 없음). 앞의 것은 내장 서버와 실제 필터 체인으로 돈다(DB·Redis 없음).

## 포털 서비스 목록 (`portal_services`)

- 홈 화면(`apps/myworld-home-web`)은 `GET /api/v1/portal/services`(공개)로 보이는 줄(`visible_yn` 'Y')을 `sort_order`, `name` 순서로 받아 카드로 그린다. 고정 카드는 없다. 목록에 있는 줄만 보인다.
- 목록을 읽는 경로는 둘이다(T-70). 게이트웨이의 공개 경로는 `/api/v1/portal/services`와 정확히 같은 GET뿐이라, 그 아래 경로는 모두 토큰이 있어야 지나간다.

  | 경로 | 권한 | 주는 것 |
  |---|---|---|
  | `GET /api/v1/portal/services` | 공개(로그인 없음) | 보이는 줄(`visible_yn` 'Y')만. `all` 같은 쿼리는 무시한다. `?all=true`를 붙여도 400이 아니라 보이는 목록이다 |
  | `GET /api/v1/portal/services/all` | 관리자만 | 숨긴 줄까지 전체. 토큰이 없으면 401, 관리자가 아니면 403 `AUTH007`(ADMIN_REQUIRED). 관리자 화면의 서비스 탭(`adminApi.listServices`)이 이 경로로 읽는다(T-70b) |

- 등록·수정·삭제(`POST`, `PUT /{id}`, `DELETE /{id}`)는 전과 같이 관리자만 한다.
- 줄은 auth 마이그레이션 시드로 들어가 로컬과 운영이 같다. V2가 invest, portfolio, auth, admin 넷을, V6이 plan, blog, notify 셋을 넣는다(T-57p). yuunnmy는 두 사람만 쓰는 서비스라 넣지 않는다(주인 결정).
- 시드는 `ON CONFLICT (service_key) DO NOTHING`이다. 이미 있는 줄은 고치지 않는다. 그래서 이름·설명·순서 같은 글은 관리자 화면(`apps/myworld-admin-ui-web`)의 서비스 탭에서 고치고, 그렇게 고친 값은 뒤의 마이그레이션이 덮어쓰지 않는다. 새 서비스를 목록에 더할 때는 새 마이그레이션 파일로 넣는다. 이미 적용된 파일은 고치지 않는다.
- 일정(plan)의 소개는 V10이 "함께 쓰는 달력과 사진"으로 바꿨다(T-77c). V6이 넣은 옛 문구 그대로일 때만 바꾸므로, 관리자 화면에서 고친 값은 그대로 남는다.
- 홈 화면은 줄을 `category`로 묶어 보인다. 묶음 순서는 정하는 코드가 따로 없고, 목록에서 그 값이 처음 나온 순서다. 시드 그대로면 금융 · 투자(Invest) / 커리어(Portfolio, Blog) / 시스템(ID, Admin, 알림) / 생활(Plan)이고, 묶음 안은 `sort_order` 순서다.
- 묶음 이름표는 화면의 `CATEGORY_LABEL`에 있다(`finance`, `career`, `dev`, `system`, `life`). 여기 없는 `category` 값은 그 글자 그대로 묶음 제목이 된다. 새 값을 쓰려면 이름표를 먼저(또는 함께) 내보낸다. `PortalServiceSeedMigrationTest`가 시드의 `category`가 이 목록 안에 있는지 본다.

## gateway의 CPU 상한 (`k8s/03-gateway.yaml`, T-130)

운영 gateway의 `limits.cpu`는 `1500m`이다(`requests.cpu` 100m, 메모리 256Mi/512Mi). `300m`에서는 뜰 때와 첫 요청이 상한에 걸려, 배포 직후 처음 지나는 토큰 실은 요청이 느렸다.

아래는 새 파드가 준비되고 1분 뒤에 보낸, 토큰을 실은 첫 GET 요청에서 서버를 기다린 시간이다. auth는 이미 데워진 상태였고 상한마다 세 번 쟀다.

| CPU 상한 | 첫 요청(세 번) | 가운데 값 | 1분 뒤 같은 요청 | 만들어져 준비되기까지 |
|---|---|---|---|---|
| 300m | 2221, 2494, 2996ms | 2494ms | 23~72ms | 40~41초 |
| 1500m | 498, 528, 581ms | 528ms | 23~26ms | 20~30초 |

- 준비될 때까지 상한에 걸린 구간은 300m에서 거의 전부(354/373), 1500m에서 절반쯤(59~60/98~127)이었다.
- 뜬 뒤 10분의 메모리는 상한(512Mi)의 절반 아래로 그대로였다.
- 다시 띄우는 동안 끊긴 요청은 없었다.

## 라우트 (`myworld-gateway/src/main/resources/application.yml`)

| 경로 | 서비스(기본 주소) | 환경변수 | 인증 |
|---|---|---|---|
| `/api/v1/auth/**`, `/api/v1/users/**`, `/api/v1/portal/**`, `/oauth2/**`, `/login/oauth2/**` | auth (`localhost:8081`) | `AUTH_SERVICE_URL` | 로그인·가입 등 일부 공개 |
| `/api/v1/portfolios/**`, `/api/v1/portfolio/**`, `/api/v1/membership/**`, `/api/v1/tech-stacks/**`, `/api/v1/codes/**` | portfolio (`localhost:8082`) | `PORTFOLIO_SERVICE_URL` | tech-stacks·codes 조회만 공개 |
| `/api/v1/invest/**` | invest (`localhost:8083`) | `INVEST_SERVICE_URL` | JWT + invest 주인 검사 |
| `/api/v1/plan/**` | plan (`localhost:8084`) | `PLAN_SERVICE_URL` | JWT |
| `/api/v1/blog/**` | blog (`localhost:8085`) | `BLOG_SERVICE_URL` | 공개(토큰이 있으면 헤더를 붙인다) |
| `/api/v1/yuunnmy/**` | yuunnmy (`localhost:8086`) | `YUUNNMY_SERVICE_URL` | JWT (+ yuunnmy 허용 사용자 검사, 목록 밖은 404. 운영은 켬·로컬은 끔). 정회원 검사는 yuunnmy가 한다 |
| `/api/v1/notify/**` | notify (`localhost:8087`) | `NOTIFY_SERVICE_URL` | JWT. 로그인한 사용자 누구나(허용 목록 없음). 토큰은 `Authorization` 헤더로만 받는다. `POST /api/v1/notify/send`는 개인 API 키로도 된다 |
| `/<서비스>/health` | 각 서비스의 `/health`로 RewritePath | 위와 같음 | 공개 |

블로그 API(`/api/v1/blog`)와 `/blog/health`에는 gateway 앞의 Traefik이 주소마다 동시 요청 한도를 둔다(`k8s/37-blog-api-limit.yaml`). 넘으면 429다.

## 게이트웨이가 서비스에 넘기는 헤더

인증된 요청(서명·만료·로그아웃 검사를 지난 토큰)에 `JwtAuthorizationFilter`가 넷을 붙인다. 서비스는 JWT를 보지 않고 이 헤더만 믿는다.

| 헤더 | 값 | 이름을 둔 곳 |
|---|---|---|
| `X-User-Id` | 토큰의 `sub`(사용자 ULID) | `AuthConstants.HEADER_USER_ID` |
| `X-User-Role` | 토큰의 `role` | `AuthConstants.HEADER_USER_ROLE` |
| `X-User-Token-Iat` | 토큰 발급 시각 `iat`. 초 단위 유닉스 시각, 숫자만 | `JwtAuthorizationFilter.HEADER_USER_TOKEN_IAT` |
| `X-User-Token-Exp` | 토큰 만료 시각 `exp`. 초 단위 유닉스 시각, 숫자만 | `JwtAuthorizationFilter.HEADER_USER_TOKEN_EXP` |

개인 API 키로 온 요청(아래 "gateway가 개인 API 키를 받는 법")에는 셋만 붙인다. `X-User-Role`과 토큰 시각 헤더는 없다.

| 헤더 | 값 | 이름을 둔 곳 |
|---|---|---|
| `X-User-Id` | 키 주인(사용자 ULID) | `AuthConstants.HEADER_USER_ID` |
| `X-Auth-Method` | `api-key`. 토큰으로 온 요청에는 이 헤더가 없다 | `JwtAuthorizationFilter.HEADER_AUTH_METHOD` |
| `X-Api-Key-Id` | 키 id | `JwtAuthorizationFilter.HEADER_API_KEY_ID` |

- 밖에서 이 이름으로 보낸 헤더는 `HeaderSanitizerFilter`가 맨 앞에서 모두 지운다. 토큰이 없거나 틀린 요청, 공개 경로도 같다. 이름의 대소문자가 다르거나 같은 이름이 여러 번 와도 지워진다(`HttpHeaders`는 이름의 대소문자를 가리지 않고 `remove`는 그 이름의 값을 전부 지운다). 인증된 요청에서는 `JwtAuthorizationFilter`가 값을 하나로 덮어쓰고, 토큰에 `iat`나 `exp`가 없으면 그 헤더를 지운다. 그래서 서비스에는 헤더마다 값이 하나이거나 없다. `Connection`에는 연결 관리용 이름(`close`, `keep-alive`, `upgrade`)만 남긴다(T-159i).
- 발급·만료 시각은 오래 열려 있는 연결(SSE)을 받는 서비스가 쓴다. 게이트웨이는 연결을 열 때 한 번만 토큰을 검사하므로, 서비스가 만료 시각에 맞춰 연결을 끊고 발급 시각을 로그아웃 시각과 비교해야 만료되거나 로그아웃된 토큰으로 연 연결이 남지 않는다(T-57n). 단위에 주의한다: 헤더는 초, Redis의 로그아웃 시각(`auth:logout:{userId}`)은 밀리초다. JJWT가 `iat`를 초로 적어서 게이트웨이의 비교(`iat` 밀리초 값 <= 로그아웃 시각)는 초 아래를 버린 값으로 한다. 서비스도 `헤더 값 * 1000 <= 로그아웃 시각`이면 끊는다.
- Go 서비스는 `go-common/authheader`의 `TokenIssuedAt(r)`, `TokenExpiresAt(r)`로 읽는다. 둘 다 `(time.Time, bool)`을 돌려주고, 헤더가 없거나 여러 번 왔거나 숫자만으로 된 양수가 아니면 `false`("모름")다. 오류를 내지 않는다. 모를 때 어떻게 할지(예: 연결을 받지 않거나 짧게만 연다)는 읽는 서비스가 정한다. 게이트웨이를 거친 로그인 요청이면 늘 값이 있다.
- 값은 비밀이 아니지만 로그에 남기지 않는다.
- 테스트: `JwtAuthorizationFilterTest`(토큰의 값과 같은지, 위조 값이 바뀌는지, 공개 경로에서 지워지는지), `NotifyRouteTest`(게이트웨이를 실제로 띄우고 소켓에 헤더 줄을 그대로 써서 대소문자·중복 변형이 notify에 닿지 않는지).

## notify 라우트와 오래 열린 연결(SSE)

- notify는 게이트웨이가 넣는 `X-User-Id`를 그대로 믿는다. 그래서 `/api/v1/notify/**`를 `JwtAuthorizationFilter`의 공개 경로에 넣지 않는다. 로그인 없이 여는 것은 `/notify/health` 하나다. `NotifyRouteTest`가 게이트웨이를 실제로 띄워 토큰 없는 요청 401, 밖에서 보낸 `X-User-Id`·`X-User-Role`이 토큰의 값으로 바뀌는 것, `;x=1`·`%2F`·퍼센트 인코딩·`//`·`..` 변형으로 토큰 없이 notify에 닿지 못하는 것을 본다.
- 토큰은 `Authorization` 헤더로만 받는다(T-58b). `JwtAuthorizationFilter`는 주소의 `?access_token=` 쿼리를 읽지 않는다. 주소는 접근 로그, 브라우저 기록, Referer에 남기 때문이다. notify만이 아니라 invest, yuunnmy, plan을 포함한 모든 경로가 같다(전에는 notify만 예외로 쿼리 토큰을 받지 않았다).
  - 헤더 없이 쿼리 토큰만 온 요청은 보호 경로에서 401이고, 공개 경로에서는 토큰 없는 요청으로 지나간다(`X-User-*` 헤더가 붙지 않는다). 헤더와 쿼리가 함께 오면 헤더의 토큰만 본다. 쿼리 값은 게이트웨이 로그에 남지 않는다(로그의 `path`는 쿼리를 뺀 경로다).
  - 그래서 실시간 연결(SSE)은 브라우저 `EventSource`(헤더를 못 붙인다)가 아니라 `fetch`로 스트림을 읽는다. invest 대시보드 스트림은 T-58a에서 바꿨다.
  - 이 배포 전에 열어 둔 옛 invest 화면 탭(`EventSource`에 쿼리 토큰을 쓰던 화면)은 실시간 갱신이 401로 멈춘다. 자료는 보통 요청(헤더 토큰)으로 계속 보이고, 새로 고침하면 새 화면이 된다.
  - 테스트: `JwtAuthorizationFilterTest`(쿼리 토큰만으로는 invest·yuunnmy·notify·plan·portfolio 어디도 401, 공개 경로는 사용자 헤더 없이 통과, 헤더가 있으면 헤더로 판단), `NotifyRouteTest`(게이트웨이를 띄워 경로 변형까지).
- 응답 시간 제한: `spring.cloud.gateway.server.webflux.httpclient.response-timeout`과 라우트별 `response-timeout` 메타데이터를 두지 않았다. 값이 없으면 Spring Cloud Gateway는 응답 시간 제한을 걸지 않아, 이벤트가 없는 조용한 연결도 게이트웨이가 끊지 않는다. `NotifyRouteConfigurationTest`가 이 값이 없는지 본다. 이 값을 전체에 넣으면 SSE가 그 시간마다 끊긴다. 넣어야 하면 notify 라우트는 메타데이터 `response-timeout: -1`로 뺀다.
- 응답 흘려 보내기: `text/event-stream` 응답은 게이트웨이가 모으지 않고 조각마다 바로 보낸다. `NotifyRouteTest`가 2초 간격의 이벤트 둘 중 첫 이벤트가 둘째를 보내기 전에 도착하는지 본다. notify 라우트에는 응답을 읽거나 바꾸는 필터(`ModifyResponseBody` 등)를 붙이지 않는다.
- 끊긴 요청 취소(T-80b): 클라이언트가 요청을 끊으면 게이트웨이가 뒤 서비스로 가는 연결도 닫는다. Spring Cloud Gateway는 뒤 서비스의 응답 헤더를 받은 뒤에야 연결을 exchange에 적고, 취소 때 그 값을 닫는다. 취소가 이 정리 단계를 지난 뒤 다른 스레드에서 응답 헤더가 도착하면, 정리 단계는 아직 적히지 않은 연결을 못 닫고 HTTP 클라이언트는 이미 응답을 넘긴 뒤라 닫지 않아 뒤 서비스의 스트림이 남았다. `UpstreamCancelFilter`가 요청마다 `UpstreamRequestHandle`을 두고 뒤 서비스로 요청을 보내기 직전에 연결을 맡겨, 요청이 취소되거나 오류로 끝나면 순서와 상관없이 닫는다. 정상으로 끝난 요청의 연결과 이미 다른 요청이 쓰는 연결은 닫지 않는다. "아직 이 요청의 연결인지" 검사와 닫기는 그 채널의 이벤트 루프에서 한 작업으로 한다(연결을 풀에 돌려주고 다른 요청에 묶는 일이 같은 이벤트 루프에서 일어나 그 사이에 주인이 바뀌지 않는다). 모든 라우트에 적용된다. 테스트: `StreamCancelPropagationTest`(게이트웨이를 띄우고 가짜 스트림 서버에 대고 스트림을 읽던 중, 응답 헤더 전, 끊김과 응답 헤더 도착이 겹칠 때 뒤 스트림이 5초 안에 닫히는지), `UpstreamRequestHandleTest`.
- 끊긴 요청의 연결 정리(T-88): reactor-netty는 루트의 Spring Boot(3.5.16)가 정한 버전(1.2.18)을 쓴다. netty는 루트 `build.gradle`이 최신 4.1(4.1.142)로 올려 쓴다(아래 "Spring Boot가 정한 것보다 높은 라이브러리"). `UpstreamCancelFilter`는 요청의 취소를 뒤 서비스 연결의 이벤트 루프에서 안쪽으로 전한다. `UpstreamConnectionGuardFilter`는 `NettyWriteResponseFilter`가 정리하는 연결에도 위와 같은 "아직 이 요청의 연결인지" 검사를 거치게 하고, 응답을 `UnsentBodyReleasingResponse`로 감싸 보내지 못한 스트림 조각의 버퍼를 놓아 준다. 이 필터는 `NettyWriteResponseFilter` 바로 바깥에 있어야 하고, 둘 사이에 exchange를 바꾸는 필터를 두지 않는다. Spring Cloud Gateway나 reactor-netty를 올릴 때는 이 필터들과 `UpstreamRequestHandle`의 테스트를 다시 돌린다. 테스트: `UpstreamConnectionGuardFilterTest`, `UpstreamRequestHandleTest`, `UnsentBodyReleasingResponseTest`, `UpstreamConnectionIsolationTest`(게이트웨이를 띄우고, 끊긴 요청이 있어도 다른 사용자의 요청이 모두 자기 응답을 받는지).
- 게이트웨이 밖은 확인하지 않았다. 운영 Traefik ingress(`k8s/10-ingress-prod.yaml`)에는 https 리다이렉트 미들웨어뿐이고 Buffering 미들웨어가 없다. Traefik의 올리기 시간 제한은 `k8s/12-traefik-config.yaml`에서 plan에 맞췄다. Traefik 자체의 기본 시간 제한과 중간 프록시가 조용한 연결을 끊는지는 SSE를 배포할 때 운영에서 본다. 서버가 주기적으로 주석 줄(`: ping`)을 보내면 안전하다.
- 운영 값(T-57i): `NOTIFY_SERVICE_URL`은 `http://myworld-notify-service:8087`이고 ConfigMap `myworld-gateway-config`에서 읽는다(`k8s/03-gateway.yaml`). ConfigMap을 먼저 apply하고 gateway를 내보낸다. 키가 없으면 새 gateway 파드가 뜨지 못하고, 값이 비면 notify 라우트가 `localhost:8087`로 가서 500이다(다른 라우트는 영향이 없고 토큰 없는 요청은 그대로 401). notify 서비스 8087은 ClusterIP뿐이고 ingress에 없다. CORS 기본 Origin 목록에 `https://notify.zemnnni.com`이 있다. 운영에 올리는 순서와 확인은 [notify.md](notify.md) "운영 배포"에 있다.
- 조용한 SSE 연결이 운영 Traefik에서 끊기는지는 재지 않았다(Traefik에 Buffering 미들웨어가 없고, 시간 제한은 올리기에만 정했다. 로컬에서는 3초 간격 이벤트가 하나씩 흘러가는 것만 봤다). 실시간 연결을 운영에 내보낸 뒤 잰다.

## invest 주인 검사와 yuunnmy 허용 사용자 검사

둘 다 `JwtAuthorizationFilter`가 JWT 검증과 로그아웃 확인 뒤에 한다. 모양이 같다.

- 대상 경로: 디코드한 경로(`getURI().getPath()`)와 라우트 술어가 맞추는 경로(`;` 매개변수를 떼고 조각마다 디코드한 값) 중 하나라도 `/api/v1/invest`(또는 `/api/v1/yuunnmy`) 자신이거나 그 아래면 검사한다(fail-closed). 퍼센트 인코딩된 글자, 끝 슬래시로 우회되지 않는다. `%2F`, `//`, `;`가 든 경로는 그 전에 400이다(아래 "게이트웨이의 오류 응답과 로그의 주소"). 대소문자가 다른 경로(`/API/...`)는 라우트에 맞지 않아 서비스로 가지 않는다.
- 막을 때: invest는 403 `COMMON403`, yuunnmy는 서비스가 있는지도 드러나지 않게 404 `COMMON404` ProblemDetail이다(2026-12-19 주인 요청). 이것은 yuunnmy API 응답 기준이다. 공개 경로 `/yuunnmy/health`와 CORS Origin 목록의 `https://yuunnmy.zemnnni.com`은 그대로 있고, 라우트가 없는 경로의 404도 API 요청에는 같은 `COMMON404` ProblemDetail이다(아래 "게이트웨이의 오류 응답과 로그의 주소"). 로그는 `[JwtAuthorizationFilter] ... 차단 userId={} path={}`(사용자 ID와 경로만 남긴다). 토큰이 없으면 둘 다 지금처럼 401이다. `sub`가 없는 토큰도 같은 코드(invest 403, yuunnmy 404)다.
- ADMIN 역할도 예외가 아니다. 공개 경로(`/<서비스>/health`, invest의 카카오 콜백)와 CORS preflight는 검사하지 않는다.
- 로컬 프로필(`application-local.yml`)은 e2e가 실행마다 새 사용자를 만들므로 두 검사를 모두 끈다. 켜서 확인하려면 아래 환경변수로 gateway를 띄운다.

| 환경변수 | 기본값(운영) | 로컬 프로필 | 뜻 |
|---|---|---|---|
| `INVEST_OWNER_CHECK_ENABLED` | `true` | `false` | invest 주인 검사 |
| `INVEST_OWNER_USER_ID` | 비어 있음(모두 403) | | invest 주인 한 명의 ULID |
| `YUUNNMY_SERVICE_URL` | `http://localhost:8086` | | yuunnmy 서비스 주소 |
| `YUUNNMY_ALLOWED_CHECK_ENABLED` | `true` (운영 ConfigMap도 `true`) | `false` | yuunnmy 허용 사용자 검사 |
| `YUUNNMY_ALLOWED_USER_IDS` | 비어 있음(모두 404, 시작할 때 경고 로그) | | 쉼표로 구분한 ULID 목록. 앞뒤 공백과 빈 칸은 버린다. yuunnmy 관리자 API를 쓰려면 주인 ID도 넣는다 |

- 시작할 때 검사가 꺼져 있거나 목록이 비면 경고 로그를 남기고, 켜져 있으면 허용 사용자 수만 남긴다(ID는 남기지 않는다).
- yuunnmy 접근은 사용 신청과 관리자 승인으로 정회원을 막는다(T-40j, [yuunnmy.md](yuunnmy.md) "사용 신청과 승인"). 운영은 그 앞에서 이 허용 검사도 켠다(`YUUNNMY_ALLOWED_CHECK_ENABLED=true`, `k8s/02-configmaps.yaml`, 2026-12-19부터). 목록 밖 사용자는 ADMIN이라도 404 `COMMON404`를 받아 서비스가 있는지도 드러나지 않는다. 토큰이 없으면 지금처럼 401이다. 사용 신청과 관리자 승인은 목록 안 사람의 정회원 관리로만 쓴다. 허용 목록 secret `YUUNNMY_ALLOWED_USER_IDS`에 쓸 계정의 user ID를 넣는다(주인 ID 포함, 값은 서버에만). secretKeyRef는 optional 그대로다. 기본값(`application.yml`의 `true`)도 그대로다.
- 배포 순서: 허용 목록 secret `myworld-yuunnmy-allowed-secret`에 값을 먼저 넣고, 그 뒤 ConfigMap `myworld-gateway-config`를 apply하고 gateway를 다시 띄운다. 검사가 켜진 채 secret이 비면 주인도 yuunnmy API에서 404로 막힌다. gateway는 시작할 때 목록을 읽으므로 secret을 바꾼 뒤에도 gateway를 다시 띄운다.
- 사진 업로드(요청 하나에 여러 장, 장당 20MB)는 게이트웨이가 본문을 모으지 않고 흘려 보낸다. yuunnmy 라우트에는 본문을 읽는 필터(`ModifyRequestBody`, `CacheRequestBody` 등)를 붙이지 않는다. `YuunnmyUploadStreamingTest`가 25MB 한 장과 20MB 세 장이 지나가는지 본다. 운영 Traefik ingress(`k8s/10-ingress-prod.yaml`)에는 본문 크기를 제한하는 미들웨어(Buffering)가 없어 따로 한도가 없다. 화면은 사진을 한 장씩(요청 하나에 20MB 이하) 올린다.

## 게이트웨이의 오류 응답과 로그의 주소 (T-66)

- 게이트웨이 자신이 내는 오류(라우트가 없는 경로의 404, 서비스에 닿지 못한 5xx 등)는 `GatewayErrorHandler`가 쓴다. Spring Boot 기본 오류 처리기보다 먼저 돌아 기본 오류 화면(Whitelabel)은 나가지 않는다. `application.yml`은 바꾸지 않았다.
  - `Accept`에 `text/html`이 `q=0`이 아닌 값으로 있는 요청(브라우저가 주소를 직접 연 경우)에는 짧은 안내 화면("요청을 처리할 수 없어요")을 준다. `text/*`, `*/*` 같은 묶음 값만 있거나 `text/html;q=0`이면 아래 JSON이다. 요청에서 온 값과 오류 내용은 화면에 싣지 않는다.
  - 그 밖의 요청에는 필터 거절과 같은 ProblemDetail JSON(`application/problem+json`, `code`·`traceId`)을 준다. 상태 코드는 그대로다. 상태별 공통 코드가 없는 상태(502·504 등)는 `COMMON500`의 문구를 쓰고 `status`는 그 상태다.
- 받지 않는 경로 모양: `JwtAuthorizationFilter`는 라우트에 맞은 요청의 경로를 공개 여부 판정 전에 먼저 본다(`GatewayRequestPaths`). 점 조각(`.`, `..`), 겹친 빗금(`//`), 인코딩된 빗금·점·역빗금(`%2f`, `%2e`, `%5c`. 대소문자 모두), 역빗금, NUL(`%00`), 세미콜론(`;`, `%3b`), 디코드한 뒤에도 남는 퍼센트(`%25`)가 든 경로는 토큰이 있든 없든 400 `COMMON400` ProblemDetail로 거절한다. 공개 여부는 이 검사를 지난 경로를 디코드한 값으로만 판정한다. 그래서 글자를 인코딩한 경로(`%70ending` 등)는 원래 경로와 같게 본다. 그 밖의 퍼센트 인코딩(한글, 공백 등)은 받는다. 모든 라우트가 같으므로, 경로 조각에 `;`나 `%`가 들어가는 값(등급 코드, 글 주소 등)은 만들지 않는다. 쿼리의 값은 상관없다. 라우트에 맞지 않는 경로는 필터에 오지 않고 404다.
- 게이트웨이가 직접 쓰는 오류 응답(필터의 400·401·403·404 거절과 위 오류)에는 `Cache-Control: no-store`와 `X-Content-Type-Options: nosniff`가 실린다(`GatewayProblemWriter`). 서비스가 준 응답은 건드리지 않는다. 게이트웨이가 쓰는 ProblemDetail에는 `instance`가 없다(T-159b). 받은 주소를 되돌려 주지 않는다.
- 게이트웨이가 직접 쓰는 로그에 남는 주소에서 일회용 값을 가린다(`GatewayLogPaths`). `JwtAuthorizationFilter`의 거절·차단·검증 실패 줄과 `GatewayErrorHandler`의 줄이 이 함수를 거친다. 규칙은 공통 오류 로그(`GlobalExceptionHandler.redactPath`, T-69)와 같다: 쿼리 문자열과 `;` 뒤 경로 매개변수는 남기지 않고, 영문·숫자·`-`·`_`가 20자 이상 이어진 값이 든 경로 조각은 `{redacted}`로 바꾼다. gateway는 WebFlux라 서블릿용 공통 핸들러를 쓰지 않으므로 같은 규칙의 함수를 gateway 안에 두었다. 규칙을 바꾸면 두 곳을 함께 바꾼다(`GatewayLogPathsTest`가 공통 쪽과 같은 입력 표를 쓴다).
- 프레임워크 로거(Spring `HttpWebHandlerAdapter`, reactor-netty `HttpServerOperations`, Spring의 자원 처리 로거 `ResourceHandlerUtils`와 `PathResourceResolver`)가 WARN·ERROR로 남기는 줄도 가린다(`FrameworkLogRedactor`, logback TurboFilter. `GatewayFilterConfig`가 기동 때 붙인다). 줄을 없애지 않고 같은 로거에 같은 수준으로 바꿔 남긴다.
  - 응답이 시작된 뒤의 오류(`HttpWebHandlerAdapter`): 메서드, `GatewayLogPaths`로 가린 경로, 이미 보낸 상태 코드, 예외 종류만 남긴다. 같은 오류에 `HttpServerOperations`의 `Error finishing response` ERROR 줄이 하나 더 남는다(전부터 두 줄이다).
  - 해석하지 못한 요청의 경고(`Decoding failed`)와 그 밖의 `HttpServerOperations` 줄: 연결 번호와 정해진 글, 예외 종류만 남기고 요청 원문은 남기지 않는다.
  - 자원 처리 로그(T-145): `GatewayLogPaths`로 가린 경로와 까닭만 남긴다. auth의 같은 로거(서블릿 쪽)는 `myworld-common`의 `ResourceLogRedactor`가 공통 오류 로그의 규칙(`GlobalExceptionHandler.redactPath`)으로 가린다. `ExceptionHandlingAutoConfiguration`이 기동 때 붙이고, 서블릿이 아닌 gateway에는 붙지 않는다. 테스트: `ResourceLogRedactorTest`(common), `ResourceLogTest`(auth).
  - 예외 객체는 로거에 넘기지 않고 `GatewayErrorHandler`와 같은 방식으로 종류와 스택 프레임만 적는다.
  - 로거 이름과 문구 모양에 기댄다. 모양을 모르는 Spring 줄은 내용을 적지 않는다. Spring이나 reactor-netty를 올리면 `FrameworkLogTest`와 `ResourceLogTest`를 다시 본다. DEBUG 이하는 다루지 않으므로 운영에서 이 로거들을 DEBUG로 낮추지 않는다.
- `GatewayErrorHandler`는 예외 객체를 로거에 넘기지 않는다. `ResponseStatusException`이면 예외 종류만 남기고, 그 밖의 5xx는 예외와 원인들의 종류, 스택 프레임만 남긴다(예외 문구와 덧붙은 정보는 남기지 않는다. 원인 5개, 프레임 30줄까지).
- 사용자가 본문을 올리다 끊은 요청(T-119)은 `GatewayErrorHandler`가 ERROR 대신 INFO 한 줄(`사용자가 끊은 요청 path=… reason=…`)로 남긴다. 사용자 연결과 뒤 서비스 연결은 끊길 때 같은 종류의 예외를 낼 수 있어 종류로 가르지 않는다. `ClientDisconnectFilter`가 사용자의 요청 본문을 읽다 난 연결 예외 객체를 exchange에 적어 두고, 처리기는 받은 예외나 그 원인이 바로 그 객체일 때만 INFO로 낮춘다. 끊긴 요청이 오류가 아니라 취소로 끝나면 `ClientDisconnectFilter`가 같은 줄을 남기며, 한 요청에 한 줄만 남는다(T-120). 뒤 서비스가 끊었거나 가를 수 없으면 ERROR다. 응답과 상태 코드는 같다. reactor-netty가 스스로 남기는 WARN(`HttpClientConnect`의 `The connection observed an error`)은 그대로 남는다.
- 테스트: `GatewayErrorHandlerTest`(안내 화면, JSON, `Accept` 판정, 헤더, 로그의 주소와 5xx 로그의 내용, 끊긴 요청의 로그 수준), `ClientDisconnectLogTest`(게이트웨이를 띄워 사용자가 끊은 업로드는 ERROR가 없고 뒤 서비스가 끊은 요청은 ERROR가 남는지), `GatewayErrorPageTest`(게이트웨이를 띄워 라우트 없는 경로의 404를 브라우저·API 요청으로 확인하고, 서비스에 닿지 못한 5xx의 로그 출력에 가린 주소만 있는지 확인), `ClientDisconnectFilterTest`(보낼 본문이 있던 요청만 남기는지, `UpstreamCancelFilter`보다 바깥인지), `FrameworkLogTest`(게이트웨이를 띄워 프레임워크 로거의 줄에서 쿼리·헤더 값과 경로를 가리는지), `GatewayLogPathsTest`, `GatewayRequestPathsTest`, `JwtAuthorizationFilterTest`(받지 않는 경로 모양의 400, 차단·검증 실패 로그에 값이 없는지).

## 공개 인증 경로의 요청 수 제한 (T-86)

`PublicAuthRateLimitFilter`가 로그인 없이 부를 수 있는 auth 경로의 요청 수를 클라이언트 주소와 묶음마다 제한한다. `JwtAuthorizationFilter` 바로 뒤에 돈다.

| 묶음 | 경로 | 분당 한도(기본) | 설정(`myworld.gateway.auth-rate-limit.*`) |
|---|---|---|---|
| `LOGIN` | `POST /api/v1/auth/login`, `POST /api/v1/users`(가입) | 10 | `login-per-minute` |
| `REFRESH` | `POST /api/v1/auth/silent` | 120 | `refresh-per-minute` |
| `LOOKUP` | `oauth/pending/{token}`, `oauth/confirm/{token}`, `oauth/register`, `GET /api/v1/users/check-exists` | 30 | `lookup-per-minute` |
| `OTHER` | 그 밖에 토큰 없이 auth로 가는 요청(로그아웃, 포털 목록, `/oauth2/**`, `/login/oauth2/**`, 아이콘 등) | 120 | `other-per-minute` |

- 토큰 버킷이다. 한도만큼 한꺼번에 쓸 수 있고 1분에 걸쳐 고르게 다시 찬다. 넘으면 429 ProblemDetail(`code`는 `GATEWAY429`)과 `Retry-After`(초)다. 문구는 gateway의 `gateway-messages.properties`에 있다.
- 세지 않는 것: 로그인한 요청(토큰을 확인해 `X-User-Id`를 붙인 요청), 다른 서비스의 API, health. 다만 `LOGIN`, `REFRESH`, `LOOKUP`은 토큰이 실려 있어도 센다. 이 경로들은 토큰을 쓰지 않으므로 빼 주면 아무 계정의 토큰 하나로 제한을 벗어난다.
- 새 공개 auth 경로는 이름을 적지 않으면 `OTHER`로 세진다. 비밀번호 찾기 같은 경로를 만들면 `PublicAuthPathGroup`의 `LOGIN`에 넣는다.
- 클라이언트 주소(`ClientAddress`): Traefik이 요청마다 덮어쓰는 `X-Real-Ip` 하나만 믿는다(`k8s/12-traefik-config.yaml`의 `externalTrafficPolicy: Local`로 방문자의 실제 주소가 들어간다. blog의 댓글 제한도 같은 머리를 쓴다). `X-Forwarded-For`와 `Forwarded`는 읽지 않는다. `X-Real-Ip`가 없거나 주소 하나가 아니면 연결한 상대의 주소로 센다. `ServerHttpRequest.getRemoteAddress()`는 쓰지 않는다: 쿠버네티스에서는 Spring Boot가 전달 머리 처리를 스스로 켜서 그 값이 `X-Forwarded-For`에서 올 수 있다. IPv6는 앞 64비트로 센다.
- 뒤 서비스로 보내는 전달 머리(T-120): `X-Forwarded-*`는 앞단이 적은 값에 이어 적어 보낸다. Spring Cloud Gateway 4.3은 `spring.cloud.gateway.server.webflux.trusted-proxies`가 없으면 이 머리를 지우므로 `'.*'`로 둔다. 이 값은 전달 머리를 뒤로 넘길지만 정하고, 사용자 주소는 여기서 정하지 않는다(위 `ClientAddress`). 그러므로 뒤 서비스는 `X-Forwarded-For`의 앞쪽 값을 사용자 주소로 믿지 않는다. `Forwarded`는 읽는 서비스가 없어 게이트웨이가 만들지 않는다(`forwarded.enabled: false`). 테스트: `ForwardedHeadersTest`.
- 비밀번호 저장(T-120): `LongPasswordEncoder`가 UTF-8로 72바이트를 넘는 비밀번호도 지금까지와 같은 방식(bcrypt, 앞 72바이트)으로 저장한다. Spring Security 6.5의 bcrypt는 72바이트를 넘는 값의 저장을 거절하는데, 가입은 200자까지 받기 때문이다. 이미 저장된 비밀번호는 그대로 쓴다. 테스트: `LongPasswordEncoderTest`.
- 이 판단은 밖에서 gateway로 오는 길이 Traefik뿐이고(운영 Service는 ClusterIP) Traefik이 바깥에서 온 전달 머리를 믿지 않는다는 데 기댄다. Traefik에 `forwardedHeaders.trustedIPs`·`insecure`를 켜거나 앞에 다른 프록시(CDN 등)를 두거나 gateway를 직접 열면 `ClientAddress`를 함께 고친다.
- 같은 공유기나 통신사 주소를 쓰는 사람들은 한 클라이언트로 세진다.
- 버킷은 gateway 프로세스의 메모리에 있다(최대 20,000개, `max-entries`. 다시 가득 찬 것은 치우고, 상한을 넘으면 가장 오래 쓰지 않은 것부터 지운다). 다시 띄우면 처음부터 센다. 지금은 `replicas: 1`이라 맞고, 여러 개로 늘리면 한도가 그 수만큼 늘어나므로 그때 Redis 같은 공유 저장소로 옮긴다.
- 로그: 넘은 요청은 `요청 수 제한 client=192.0.2.* group=LOGIN`처럼 가린 주소와 묶음만, 같은 짝에 분당 한 줄이다. 경로는 적지 않는다.
- 운영 한도는 코드의 기본값이다(`AuthRateLimitProperties`). 1보다 작은 값이면 기동하지 않는다. 로컬 프로필(`application-local.yml`, CI의 e2e도 이것을 쓴다)만 한도를 올린다. e2e가 한 주소에서 가입·로그인·silent를 몰아 부르기 때문이다. 로컬에서 운영 한도로 보려면 `AUTH_RATE_LIMIT_LOGIN_PER_MINUTE=10`(`REFRESH`, `LOOKUP`, `OTHER`도 같은 꼴)으로 gateway를 띄운다.
- 테스트: `PublicAuthRateLimitFilterTest`(묶음별 한도, 주소별로 따로 세기, 세지 않는 요청, 429의 모양과 로그), `PublicAuthRateLimitTest`(게이트웨이를 쿠버네티스 조건으로 띄워 전달 머리를 바꿔도 같은 클라이언트로 세는지, 운영 기본값), `AuthRateLimitLocalProfileTest`(local에서만 올라가는지), `TokenBucketsTest`, `ClientAddressTest`.

## 로그인을 잇달아 틀리면 잠시 받지 않음 (T-113)

`LoginAttemptLimiter`(auth)가 한 아이디로 비밀번호를 틀린 횟수를 센다. 주소마다 요청 수를 세는 gateway의 제한(위 T-86)과 따로 돈다.

- 15분 안에 20번 틀리면 가장 오래된 실패가 15분을 지날 때까지 그 아이디의 로그인을 429 `AUTH050`과 `Retry-After`(초)로 거절한다. 그동안은 비밀번호가 맞아도 거절하고 견주지 않는다. 계정 상태는 바꾸지 않고 영구 잠금도 없다. 맞게 로그인하면 0으로 돌아간다(비밀번호가 맞은 401 `AUTH002`도 같다).
- 견주기 전에 자리를 먼저 잡고 맞으면 돌려준다. 같은 순간에 몰려도 20번을 넘겨 견주지 않는다. 견주는 중인 요청이 자리를 다 쓰고 있어 거절할 때의 `Retry-After`는 1초다.
- 세는 열쇠는 받은 아이디의 앞뒤 공백을 떼고 소문자로 맞춘 값이다. 계정을 찾기 전에 판단하므로 있는 아이디와 없는 아이디의 상태, 본문, 걸리는 시간이 같다. 실패마다 그때 찾은 계정을 함께 적어, 대소문자만 다른 옛 계정이 둘 있으면 수는 함께 세지만 한쪽의 로그인이 다른 쪽의 실패를 지우지 않는다.
- 본인 탈퇴의 비밀번호 확인도 같은 수로 세고 같은 429로 거절한다. 그래서 로그인을 받지 않는 동안에는 비밀번호가 있는 계정의 본인 탈퇴도 되지 않는다. 빈 비밀번호는 견줄 것이 없어 세지 않는다.
- 세지 않는 것: 토큰 갱신, 소셜 로그인, 로그아웃, 견주기 전에 거절하는 요청(빈 값, 길이·제어 문자). 이미 로그인한 세션은 그대로다.
- 저장은 auth의 메모리다. auth를 다시 켜면 0부터 세고, `replicas: 1`일 때만 맞다. 여러 개로 늘리면 공유 저장소로 옮긴다.
- 항목 수에 상한이 있고, 세던 아이디는 밀어내지 않는다.
- 로그: 제한에 걸린 것은 아이디마다 15분에 한 줄이고, 찾은 계정이 있으면 `userId`를, 없으면 `없음`을 적는다. 넣은 아이디와 비밀번호는 적지 않는다. 공통 핸들러의 `요청 거절 code=AUTH050` 줄은 다른 4xx처럼 요청마다 남고 아이디는 들어 있지 않다.
- 테스트: `LoginAttemptLimiterTest`(창, 초기화, 자리 잡기, 항목 상한, 로그), `LoginAttemptLimitTest`(로그인 응답, 없는 아이디, 동시 100번, 세션 갱신), `UserWithdrawalServiceTest`(탈퇴 확인).

## 개인 API 키 (T-159a)

계정마다 만드는 API 키다. 밖(사용자의 스크립트 등)에서 그 사용자로 API를 부르는 데 쓴다. 쓰는 쪽의 안내(헤더, scope, 오류)는 [open-api.md](../open-api.md)에 있다. auth는 키를 만들고 끊고 Redis에 두는 것까지만 한다. 키로 온 요청을 사용자로 바꾸는 것은 gateway의 일이다(아래 "gateway가 개인 API 키를 받는 법").

| API (로그인 필요, 늘 자기 것만) | 답 |
|---|---|
| `GET /api/v1/users/me/api-keys` | `[{id, name, keyPrefix, scopes, createDt, lastUsedDt}]`. 끊은 키는 빼고 새것부터 |
| `POST /api/v1/users/me/api-keys` `{name, scopes, password}` | 201 `{id, name, keyPrefix, scopes, key}`. `key`(원문)는 이 답에만 있다 |
| `DELETE /api/v1/users/me/api-keys/{id}` | 200. 남의 키, 없는 키, 이미 끊은 키, 키 id 꼴이 아닌 값은 똑같이 404 `AUTH054` |
| `GET /api/v1/users/me/api-keys/scopes` | `[{scope, description}]` |

- 거절: 살아 있는 키가 10개면 409 `AUTH053`, 모르는 scope 400 `AUTH055`, 이름이나 scope가 비면 400 `AUTH020`, 이름은 40자까지(400 `AUTH046`)이고 화면에 보이는 값의 문자 검사(400 `AUTH047`)를 거친다. 정지된 계정은 만들 수 없다(403 `AUTH013`).
- 만들 때는 지금 비밀번호(`password`, 필수)를 다시 확인한다(T-159g). 로그인된 화면을 남이 잠깐 쓰더라도 키를 만들 수 없게 하는 것이다. 목록과 끊기는 묻지 않는다. 끊기는 막는 쪽 동작이라 쉽게 둔다.
  - 틀리거나 비었거나 없으면 400 `AUTH058`이고 아무것도 만들지 않는다. 견주기는 `PasswordMatcher`를 쓰고, 견주는 동안에는 사용자 행을 잠그지 않는다. 잠근 뒤 저장된 비밀번호가 견준 것과 다르면 만들지 않는다.
  - 비밀번호가 없는 계정(소셜 로그인으로만 가입)은 만들 수 없다(403 `AUTH059`). 탈퇴처럼 확인 문구로 대신하지 않는다. 문구는 화면을 쥔 사람이 누구나 넣을 수 있다. 지금은 소셜 로그인이 꺼져 있어 해당하는 계정이 없다. 소셜 로그인을 켜는 날 다시 정한다.
  - 사용자마다 15분에 5번까지 틀릴 수 있다(`ApiKeyPasswordLimiter`). 넘으면 맞는 비밀번호도 견주지 않고 429 `AUTH060`과 `Retry-After`(초)로 거절한다. 맞히면 0으로 돌아간다. 빈 값은 세지 않는다. 견주기 전에 세므로 한꺼번에 보내도 5번까지만 견준다. 로그인 실패 횟수(`LoginAttemptLimiter`)와 따로 세어, 여기서 틀려도 로그인은 막히지 않는다. 세는 곳은 Redis이고, 쓰지 못하면 503 `AUTH057`이다.
  - 비밀번호는 로그, 오류 답, 감사 칸, 알림에 남기지 않는다.
- 만들기는 사용자마다 1시간에 10번까지다(T-159e, `ApiKeyCreateLimiter`). 넘으면 429 `AUTH056`과 `Retry-After`(초, 가장 오래된 만들기가 1시간을 지날 때까지)다. 끊어도 횟수는 돌아오지 않는다. 위의 거절에 걸린 요청은 세지 않고, 센 뒤에 실패한 만들기는 센 채로 둔다. 살아 있는 키가 10개이면 429가 아니라 409다. 세는 곳은 Redis라 auth가 여럿이어도 맞다. 만들다가 Redis를 쓰지 못하면 503 `AUTH057`이고 아무것도 만들지 않는다.
- 오류 답은 받은 값을 되돌려 주지 않는다(T-159e). 이 API의 오류 답은 `instance`가 늘 `/api/v1/users/me/api-keys`이고(`ApiKeyProblemAdvice`), 그 아래의 없는 주소와 메서드도 404 `AUTH054`다. 공통 핸들러의 로그는 주소에서 20자 이상 이어진 값을 가린다.
- 키로 인증한 요청이 이 API에 닿지 못하게 막는 것은 gateway다(403). auth는 `X-User-Id`만 보므로 둘을 가리지 못한다.
- 키는 `mwk_` 뒤에 난수 32바이트를 base62로 적은 43자다. 표 `auth_api_key`(V12)에는 원문의 SHA-256 hex(`key_hash`)와 앞 8자(`key_prefix`)만 둔다. 끊은 키의 행은 `revoked_dt`를 적고 30일 동안 남긴다. `ApiKeyCleanupScheduler`가 매일 04:40(KST)에 끊은 지 30일이 지난 행을 1,000개씩, 하루에 100묶음까지 지운다. 남은 것은 다음 날 지운다. 다른 트랜잭션이 잠근 행은 건너뛰므로(`FOR UPDATE SKIP LOCKED`) auth가 둘이어도 괜찮다.
- scope의 아는 값은 `ApiKeyScope` 한 곳에 있다. 지금은 `notify:send` 하나다.

### 만들어지면 알림 (T-159g)

- 키가 만들어지면 계정 주인에게 알림 하나를 보낸다(`ApiKeyCreatedNotifier`). 끊을 때는 보내지 않는다. 계약은 [notification-events.md](../notification-events.md), 값은 `service=system`, `type=apikey.created`, `level=important`, `dedupeKey=apikey.created:{키 id}`, 빈 `path`다. 본문에는 키 이름만 있고 원문, 앞 8자, 해시는 없다. 이름 검사가 계약이 막는 문자를 이미 거절하므로 이름을 그대로 넣는다.
- 보낸 시각을 `auth_api_key.notified_dt`(V13)에 적는다. 비어 있는 키가 보낼 목록이다. 만든 트랜잭션이 커밋된 뒤 바로 한 번 보내고(2초까지 기다린다), 보내지 못했으면 `ApiKeySyncScheduler`의 5분 주기가 오래된 것부터 100개씩 다시 보낸다. 하나라도 실패하면 그 회차를 끝낸다. 그 사이에 끊은 키의 알림도 보낸다.
- 알림을 보내지 못해도 만들기는 201이다. 두 번 가도 `dedupeKey`가 같아 하나만 남는다.
- V13 전에 만든 키는 알린 것으로 친다.

### Redis에 두는 값

| 키 (`AuthConstants`) | 값 | TTL | 쓰는 쪽 → 읽는 쪽 |
|---|---|---|---|
| `auth:apikey:{key_hash}` | `{"userId","keyId","scopes":[...]}` | 15분 | auth → gateway |
| `auth:apikey:used:{keyId}` | 마지막으로 쓴 시각, epoch 밀리초의 글자 | 1일(gateway가 정한다. auth의 주기 5분보다 길어야 한다) | gateway → auth |
| `auth:apikey:removed:{userId}` | 그 사용자의 키를 마지막으로 지운 표시. 지울 때마다 다른 값 | 1시간 | auth만(`ApiKeyRedisStore`) |
| `auth:apikey:creates:{userId}` | 지난 1시간에 만든 시각들(sorted set) | 1시간 | auth만(`ApiKeyCreateLimiter`) |
| `auth:apikey:password-failures:{userId}` | 지난 15분에 비밀번호를 틀린 시각들(sorted set) | 15분 | auth만(`ApiKeyPasswordLimiter`) |

- 만들 때 쓰고, 끊을 때·탈퇴·정지 때 바로 지운다. `ApiKeySyncScheduler`가 auth가 뜰 때와 그 뒤 5분마다 살아 있는 키 전부를 다시 쓴다. Redis가 비워져도 5분 안에 돌아오고, auth가 15분 넘게 멈추면 키는 통하지 않는다.
- 정지된 계정의 키는 다시 쓰지 않는다. 다시 살리면 다음 주기에 돌아온다. 로그아웃과 역할 바꾸기는 키를 끊지 않는다.
- 키를 바꾸는 일과 다시 쓰는 일은 모두 사용자 행을 먼저 잠근다(`UserRowLock`). 이 순서가 없으면 다시 쓰는 일이 방금 끊은 키를 Redis에 되살릴 수 있다. 키를 다루는 코드를 더할 때도 지킨다.
- Redis에 쓰는 순서는 쓰기표가 지킨다(T-159e). 쓰는 쪽은 사용자 행을 잠근 뒤, DB를 읽거나 DB에 넣기 전에 쓰기표(Redis의 시각과 지금의 `removed` 표시)를 받는다. 쓰는 스크립트는 표시가 쓰기표와 같고 쓰기표를 받은 지 30초를 넘지 않았을 때만 쓴다. 지우는 스크립트는 지울 때마다 표시를 새 값으로 바꾸고, 표시는 1시간 남는다. 다시 살린 계정은 다음 주기가 새 쓰기표를 받아 돌아온다. `auth:apikey:{해시}`를 쓰는 코드는 모두 `ApiKeyRedisStore`를 거친다.
- Redis는 DB에 보낸 뒤 커밋 전에 고치고 2초까지만 기다린다. 고치지 못하면 만들기(503 `AUTH057`)와 끊기, 정지(500 `COMMON500`)는 되돌려진다(정지는 로그아웃 시각과 같은 규칙). 탈퇴만 경고 로그를 남기고 끝까지 하며, Redis에 남은 값은 길어야 15분 뒤 사라진다.
- 다시 쓰는 일은 사용자마다 트랜잭션을 나눈다. 한 사용자가 실패해도 나머지는 계속하고, 연달아 5번 실패하면 그 회차를 끝낸다.
- `last_used_dt`는 5분 주기에 옮긴 값이라 실제보다 늦을 수 있다. DB의 값보다 이른 시각과 숫자가 아닌 값은 옮기지 않고, auth의 지금보다 뒤의 시각은 지금으로 적는다.
- 로그에는 키 id와 결과만 남긴다. 원문도 해시도 남기지 않는다. 해시는 Redis의 키 이름에 들어 있으므로 Redis 키 이름도 로그에 적지 않는다.
- 테스트: `ApiKeyScenarios`(메모리 DB는 `ApiKeyServiceTest`, 실제 PostgreSQL과 V12·V13은 `ApiKeyPostgresTest`. 둘 다 Redis는 흉내다), `ApiKeyRedisPostgresTest`(실제 Redis와 PostgreSQL: 횟수 제한, 쓰기표, 비밀번호 확인, 알림. Redis는 `127.0.0.1:${MYWORLD_REDIS_PORT:-56379}`의 12번 DB), `ApiKeyControllerTest`, `ApiKeyGeneratorTest`, `NotificationEventTest`(알림 계약의 칸 검사), 스모크의 "개인 API 키" 단계.

### gateway가 개인 API 키를 받는 법 (T-159b)

`X-Api-Key`가 실린 요청은 `JwtAuthorizationFilter`가 경로 모양 검사(400) 바로 뒤에 `ApiKeyAuthenticator`에 맡긴다. 공개 경로도 같다. 차례는 이렇다.

1. 헤더가 여러 번 왔거나 `Authorization`과 함께 왔으면 400 `COMMON400`. 쿼리의 키는 읽지 않는다.
2. 모양이 틀린 키, 모르는 키, 끊긴 키, 빈 값은 모두 같은 401 `COMMON401`. 모양이 틀리면 Redis를 보지 않는다.
3. 원문의 SHA-256으로 `auth:apikey:{해시}`를 읽는다. 읽지 못하거나 값이 이상하면 503 `COMMON503`과 `Retry-After: 2`. 로그아웃 시각과 같은 조회(`RedisValueLookup`)를 써서 2초까지만 기다린다.
4. 키의 한도를 넘었으면 429 `GATEWAY429`.
5. `ApiKeyPermission`의 표에 방식과 경로가 정확히 있고 키에 그 scope가 있어야 지나간다. 아니면 403 `COMMON403`.
6. 지나간 요청은 토큰으로 온 요청과 같은 길(`passAsUser`)에서 invest 주인 검사와 yuunnmy 허용 사용자 검사를 받는다. `X-Api-Key`는 여기서 지운다.

| scope | 부를 수 있는 것 |
|---|---|
| `notify:send` | `POST /api/v1/notify/send` |

- 표는 `ApiKeyPermission` 한 곳이다. 경로를 더할 때 그 서비스가 `X-User-Role`을 보는지 먼저 확인한다. 키로 온 요청에는 역할이 없다. scope를 더하면 auth의 `ApiKeyScope`에도 더한다.
- 한도(`ApiKeyRateLimitProperties`, `myworld.gateway.api-key-rate-limit.*`): 키마다 분당 60번(`per-key-per-minute`, 403으로 끝난 요청도 센다), 틀린 키는 클라이언트 주소마다 분당 20번(`rejected-per-minute`). 토큰 버킷, 메모리, `ClientAddress`는 위 "공개 인증 경로의 요청 수 제한"과 같고, 버킷은 따로라 서로 줄지 않는다. 틀린 키의 한도를 넘긴 주소에서도 맞는 키는 통한다. 기본값이 운영 값이고 `application*.yml`에는 적지 않았다.
- 키가 통하면 `auth:apikey:used:{keyId}`에 지금 시각을 적는다. 키마다 1분에 한 번이고, 요청은 이 쓰기를 기다리지 않는다. 실패하면 경고 로그만 남는다.
- 키를 로그에 남기지 않는다. 남기는 것은 키 id, 가린 경로, 결과다. `ApiKeyLogMask`(logback TurboFilter)가 로거와 수준을 가리지 않고 `mwk_`로 시작하는 값의 앞 8자 뒤를 `{redacted}`로 바꾼다. Redis의 키 이름에는 해시가 들어 있으므로 그것도 적지 않는다.
- CORS 설정은 바꾸지 않았다. 브라우저에서 부르는 길이 아니다.
- 테스트: `ApiKeyRouteTest`(게이트웨이와 실제 Redis 클라이언트, 가짜 Redis: 경로, 헤더, 401·403·503, 한도, 로그, `instance`), `ApiKeyAuthenticatorTest`(멈춘 시계로 61번째와 21번째), `ApiKeyLogMaskTest`, 스모크의 "notify: 나에게 알림 보내기" 단계(키로 201, 키 관리 API 403, 끊은 키 401).

## Redis (`k8s/23-redis.yaml`)

auth와 gateway가 로그아웃 시각(`auth:logout:{userId}`, TTL은 토큰 최대 수명)을 두는 Redis다. 서비스 간 이벤트 스트림(`myworld:events:user-withdrawn`, `myworld:events:notification`)과 소비자 그룹도 같은 Redis에 있다.

- 운영은 AOF(`--appendonly yes`, `--appendfsync everysec`)와 PVC `myworld-redis-data`(`local-path`, 1Gi)를 쓴다. 파드가 새로 떠도 스트림, 소비자 그룹, 로그아웃 기록이 남는다. 노드가 갑자기 꺼지면 마지막 1초 안의 쓰기는 잃을 수 있다.
- 그래도 알림 스트림은 `MAXLEN ~ 10000`으로 잘린다. 받는 쪽이 10000건 넘게 밀리면 오래된 알림부터 사라진다. 재시작과는 상관없는 상한이다.
- `MAXLEN` 상한은 알림 스트림(`myworld:events:notification`)에만 있다. 탈퇴 스트림(`myworld:events:user-withdrawn`)에는 상한이 없다. 탈퇴 이벤트는 잘리면 안 되고, 받는 서비스가 지우지 않아 탈퇴 건수만큼 계속 남는다.
- AOF 파일에는 Redis에 쓴 값이 암호화 없이 노드 디스크에 남는다: 사용자 ID와 로그아웃 시각, 개인 API 키의 해시와 그 주인·권한, 탈퇴 스트림의 `userId`, 알림 제목과 내용. 지운 메시지나 TTL이 지난 키도 AOF를 다시 쓸 때(파일이 커지면 Redis가 스스로 다시 쓴다)까지는 파일에 남는다. 보호 수준은 DB와 같다. 따로 암호화하지 않고 노드 접근 권한으로 지킨다. 그래서 알림에 넣어도 되는 내용을 계약([`../notification-events.md`](../notification-events.md) "넣어도 되는 내용")이 정한다.
- 영속 볼륨을 처음 적용할 때는 새 PVC가 비어 있어서 Redis가 한 번 비워진다(스트림, 소비자 그룹, 로그아웃 기록). 적용 직전에 스트림마다 `XINFO GROUPS <스트림>`으로 그룹의 `pending`과 `lag`이 0인지 본다. 적용 전 1시간 안에 로그아웃한 사용자의 옛 토큰은 만료(최대 1시간)까지 다시 통한다. 소비자 그룹은 받는 서비스가 `NOGROUP`을 보고 다시 만든다. 이것은 Go 쪽(go-common `withdrawal`, notify의 알림 소비자) 이야기다. Java `UserWithdrawalConsumer`(`myworld-common`)는 처음 한 번만 그룹을 만들고(`groupReady`) `NOGROUP`을 봐도 다시 만들지 않아, 서비스를 다시 띄워야 한다. 지금은 이 클래스를 쓰는 서비스가 없다.
- 되돌릴 때는 옛 매니페스트를 apply한다. Redis가 다시 한 번 비워지고, PVC와 그 안의 AOF는 남아서 새 매니페스트를 다시 apply하면 되돌리기 직전 상태에서 이어진다.

  ```bash
  git show 92fe79d2^:k8s/23-redis.yaml | ssh myworld-srv 'sudo k3s kubectl apply -f -'
  ```
- 볼륨이 ReadWriteOnce라 Deployment 전략은 `Recreate`다. 파드를 바꾸는 동안 수 초~수십 초 Redis가 없다.
- `local-path`의 회수 정책은 `Delete`다. PVC를 지우면 데이터도 사라진다. 매니페스트를 되돌릴 때도 PVC는 지우지 않는다. PVC는 서버 디스크에 있으므로 그 자체로 백업은 아니다.
- 메모리 한도는 192Mi다. `maxmemory`는 두지 않았고, 스트림 크기는 보내는 쪽의 `MAXLEN`이 막는다.
- 로컬 스택(`scripts/dev-stack.sh`)과 e2e의 Redis는 운영과 다르게 휘발성(`--appendonly no`, 볼륨 없음)이다. 재시작 뒤 스트림이 남는지는 로컬에서 확인할 수 없다.

### Redis가 답하지 않을 때의 gateway (T-111)

- gateway는 토큰이 실린 요청마다 로그아웃 시각을 Redis에서 읽는다(`RedisValueLookup`). 2초까지만 기다리고, 넘기거나 읽지 못하면 503 `COMMON503` ProblemDetail과 `Retry-After: 2`로 답한다. 로그아웃됐는지 모르는 토큰은 통과시키지 않는다. 공개 경로(blog 읽기, 로그아웃 등)도 토큰이 실려 있으면 같다. 사용자 헤더 없이 넘기지 않는다. 401로 답하지 않는 까닭은 화면이 로그인이 끝난 줄 알기 때문이다. 토큰이 없는 요청은 Redis를 보지 않는다.
- 제한은 이 조회에만 건다. 뒤에 이어지는 `chain.filter`까지 감싸면 SSE와 큰 업로드가 끊기고 뒤 서비스의 오류가 503으로 바뀐다. 이미 열린 SSE와 업로드는 Redis가 꺼져도 이어진다. 저장된 값이 숫자가 아니면 전처럼 500이다.
- 조회가 한 번 실패하면 Redis가 다시 답할 때까지 확인하는 조회를 한 번에 하나만 보내고, 나머지 요청은 그 결과를 함께 기다린다. 멈춘 Redis에 요청마다 명령이 쌓이지 않는다. 기다리던 요청이 끝나도 확인은 취소하지 않는다. 취소하면 맺던 연결이 버려지고 요청마다 스택이 로그에 남는다.
- Redis 클라이언트 설정(`GatewayRedisConfig`): 연결 2초, 명령과 연결 뒤 첫 응답 2초, 끊긴 동안의 명령은 모으지 않고 바로 거절, 다시 잇는 간격 0.5초. Lettuce의 기본값은 끊긴 동안 명령을 한없이 모으고 다시 잇는 간격이 30초까지 늘어난다. 이 설정이 `ClientOptions`를 통째로 바꾸므로 `spring.data.redis.timeout`, `connect-timeout`, `ssl.bundle`을 `application.yml`에 적어도 듣지 않는다. 이 클래스에서 고친다.
- Redis 연결이 끊긴 것을 더 빨리 알아챈다(T-132, `GatewayRedisConfig`): `tcpUserTimeout` 5초, `keepAlive`(idle 5초, interval 2초, count 3). `tcpUserTimeout`은 Netty의 epoll이 떠야 듣는다. epoll이 없는 환경(Windows, arm64)에서는 이것만 건너뛰고 그대로 뜬다. 뜰 때 `[GatewayRedisConfig] Redis 소켓 설정` 줄에 적용했는지 남는다. Redis의 이름은 Netty DNS로 찾고 찾은 주소를 기억하지 않는다(JVM의 `networkaddress.cache.ttl`과는 상관없다).
- 로그는 요청마다 경고 한 줄(`로그아웃 시각을 확인하지 못해 503으로 거절 path=… reason=…`)이고 스택, 토큰, 쿼리는 남기지 않는다.
- CORS가 `Retry-After`를 내보인다(`exposedHeaders`). gateway의 429와 503, 뒤 서비스의 503에서 화면이 읽을 수 있다.
- 테스트: `RedisOutageTest`(실제 클라이언트와 가짜 Redis로 멈춤·꺼짐·느림, 200개 동시 요청, 회복, SSE와 업로드), `RedisDownAtStartupTest`(뜰 때부터 답하지 않는 Redis), `GatewayRedisConfigTest`(소켓 설정과 DNS 설정), `JwtAuthorizationFilterTest`, `CorsConfigurationTest`.

## 앱 아이콘 정리 배치 (`UserAppIconCleanupScheduler`)

사용자가 올린 앱 아이콘(`auth_user_app_icons`)은 새로 올리거나, 직접 지우거나, 탈퇴하면 바로 지워지지 않고 `ORPHANED`가 된다(`orphaned_dt`에 그 시각). 파일과 줄은 이 배치가 지운다. 탈퇴한 사용자의 아이콘 파일이 저장소에 남지 않게 하는 유일한 길이다.

- 도는 시각: 매일 한국 시각 03:30(`cron = "0 30 3 * * *"`, `zone = "Asia/Seoul"`). 운영 컨테이너 시간대는 UTC지만 cron 시간대를 고정해 한국 새벽에 돈다.
- 유예 기간: `ORPHANED`가 된 지 3일. `orphaned_dt`가 없는 `ORPHANED` 줄은 `modify_dt`, 그것도 없으면 `create_dt`로 잰다. 날짜가 하나도 없으면 바로 지운다(`ORPHANED`는 `ACTIVE`로 돌아가지 않고 어디에도 내려 주지 않는다).
- 지우는 것: 아이콘마다 파일 세 개(`icon-192.png`, `icon-512.png`, `icon-180.png`)와 줄. `ACTIVE` 아이콘과 관리자가 올린 기본 아이콘(`auth_app_default_icons`)은 건드리지 않는다.
- 파일이 이미 없으면 줄만 지운다. 저장소에 닿지 못하거나 저장소가 거절하면 그 아이콘의 줄을 남기고 다음 날 다시 한다. 아이콘 하나가 실패해도 나머지는 계속한다.
- 한 회차의 상한: 최대 500건(`MAX_ICONS_PER_RUN`). 유예를 재는 시각이 오래된 것부터 지우고, 날짜가 하나도 없는 줄은 맨 뒤, 같으면 id 순이다. 나머지는 다음 날 이어서 지운다. auth의 예약 작업은 스레드 하나를 나눠 쓰므로, 많이 쌓였을 때 탈퇴 이벤트 발행 같은 다른 작업이 오래 밀리지 않게 하려는 것이다.
- 파일 삭제가 연달아 5건(`MAX_CONSECUTIVE_FILE_FAILURES`) 실패하면 저장소가 멈춘 것으로 보고 그 회차를 끝낸다. 중간에 파일 삭제가 성공하면 다시 센다. 다음 회차도 오래된 것부터라, 가장 오래된 5건이 날마다 실패하면 뒤의 아이콘도 지워지지 않는다. 끝 로그의 `연달아 실패해 멈춤: 예`가 여러 날 이어지면 그 앞의 ERROR 줄에서 원인을 본다.
- 등록: 배치 빈은 `IconConfig`가 늘 등록하고, 저장소(`StorageClient`)가 있는지는 돌 때 본다. `IconConfig`에 `@ConditionalOnBean(StorageClient.class)`를 걸지 않는다. `StorageClient`는 common의 자동 설정이 만들고 자동 설정은 서비스 설정보다 뒤에 처리되어, 조건을 볼 때 빈이 없어 배치가 조용히 빠진다(T-64 이전에 운영에서 한 번도 돌지 않은 원인). `IconConfigRegistrationTest`가 이 순서 그대로 띄워 잡는다.
- 확인하는 로그(사용자 ID와 객체 이름은 남기지 않고 아이콘 id만 남긴다):

  | 때 | 줄 |
  |---|---|
  | auth가 뜰 때 한 번 | `[IconConfig] 아이콘 정리 배치 등록 - cron: 0 30 3 * * *, 시간대: Asia/Seoul, 유예: 3일, 저장소: 있음` |
  | 배치가 돌 때마다 한 번 | `[UserAppIconCleanupScheduler] 아이콘 정리 배치 끝 - 대상: N건, 지움: N건, 실패: N건, 상한에 걸려 남음: 예\|아니오, 연달아 실패해 멈춤: 예\|아니오` (대상은 이번 회차에 고른 수로 최대 500. 멈춘 회차는 지움과 실패의 합이 대상보다 작을 수 있다) |
  | 지운 아이콘마다 | `[UserAppIconCleanupScheduler] 아이콘 정리 완료 - Id: <아이콘 id>` |
  | 실패한 아이콘마다(ERROR, 한 줄) | `[UserAppIconCleanupScheduler] 아이콘 파일 삭제 실패, 줄을 남기고 다음 배치에서 다시 함 - Id: <아이콘 id>, 원인: <예외 종류>` |
  | 저장소 설정이 없을 때 | `[UserAppIconCleanupScheduler] 아이콘 정리 배치 건너뜀 - 저장소 설정 없음` |

  ```bash
  kubectl logs deploy/myworld-auth --since=24h | grep -E '\[IconConfig\]|아이콘 정리 배치'
  ```
- 알아 둘 것: 로컬 디스크 저장소(`LocalDiskStorageClient`, `STORAGE_ENDPOINT`가 비었을 때)는 파일 삭제가 입출력 오류로 실패해도 예외를 던지지 않고 예외 종류만 적은 경고 로그(`[LocalDiskStorageClient] 파일 삭제 실패 - 원인: <예외 종류>`)를 남긴다. 그때는 배치가 줄을 지우므로 파일이 남을 수 있고, 연달아 실패한 것으로 세지도 않는다. S3 호환 저장소(`S3StorageClient`)는 닿지 못하면 예외를 던져 줄이 남는다.

## 리프레시 토큰 정리 배치 (`RefreshTokenCleanupScheduler`, T-135)

매일 `auth_refresh_token`에서 더는 쓰이지 않는 행을 지운다.

- 도는 시각: 매일 한국 시각 04:20(`cron = "0 20 4 * * *"`, `zone = "Asia/Seoul"`).
- 지우는 것
  - 만료(`expires_dt`)된 지 7일이 넘은 행. 절대 만료(`absolute_expires_dt`)는 보지 않는다. 만료된 토큰은 어떤 상태든 먼저 만료로 거절되어 이어 가기와 버린 토큰의 판정에 쓰이지 않는다. 7일은 서버의 시계 차이와 문제를 되짚어 볼 때를 위한 여유이고, 전체 끊기가 건너뛰는 기준(하루)보다 길어야 한다.
  - 탈퇴가 끝난 사용자의 행. 만료와 상관없이 지운다. 탈퇴는 `auth_users.status = 'DELETED'`로 안다. 탈퇴 트랜잭션(`UserWithdrawalService.withdraw`)이 토큰을 지우고 이 값을 함께 커밋하므로, 진행 중인 탈퇴는 배치에 보이지 않는다. 정지된 사용자의 행은 지우지 않는다.
- 만료 전의 행은 끊겼거나(`revoked_yn`) 버린 것(`discarded_dt`)이라도 남긴다. 버린 토큰이 다시 들어온 것을 알아보는 데 필요하다.
- 지워진 토큰이 다시 들어오면 없는 토큰과 같은 401 `AUTH003`이다(지워지기 전에는 만료로 401 `AUTH005`).
- `parent_id`와 `replaced_by_id`에는 외래 키가 없다. 부모 행이 먼저 지워져도 남은 토큰의 갱신, 이어 가기, 로그아웃은 그대로다.
- 한 번에 1,000행씩 묶음마다 트랜잭션을 나눠 지우고, 한 회차에 10만 행까지 지운다. 나머지는 다음 날 지운다.
- 탈퇴한 사용자의 행은 갱신·전체 끊기·탈퇴와 같이 그 사용자 행을 잠근 뒤 지운다. 만료된 행을 지울 때는 토큰 행만 잠근다. 다른 트랜잭션이 잠근 행은 건너뛰고(`FOR UPDATE SKIP LOCKED`) 다음 회차에 지우므로, 두 서버가 함께 돌아도 서로 기다리지 않는다.
- 하루에 한 번이라 `expires_dt` 인덱스는 두지 않는다.
- 실패하면 그 회차를 끝내고 다음 날 다시 한다. 앞서 지운 묶음은 지워진 채로 남는다.
- 로그(돌 때마다 한 줄, 0건이어도 남긴다):

  | 때 | 줄 |
  |---|---|
  | 끝났을 때 | `[RefreshTokenCleanupScheduler] 리프레시 토큰 정리 끝 - 지움: N건, 걸린 시간: Nms` |
  | 실패했을 때(ERROR) | `[RefreshTokenCleanupScheduler] 리프레시 토큰 정리 실패, 다음 날 다시 함 - 지움: N건, 걸린 시간: Nms, 원인: <예외 종류>` |

- 테스트: `RefreshTokenCleanupSchedulerTest`, 실제 PostgreSQL은 `RefreshTokenCleanupPostgresTest`(두 서버, 행 100만 개). 전체 끊기·갱신·탈퇴와 겹치는 시험과 셋이 서로 겹치는 시험(`RefreshTokenCleanupOverlapTest`)은 두 곳에서 모두 돈다.

## Spring Boot가 정한 것보다 높은 라이브러리 (T-145)

- auth와 gateway는 jackson, tomcat, PostgreSQL 드라이버, netty를 Spring Boot(3.5.16)가 정한 버전보다 높은 같은 계열의 최신 고침 버전으로 쓴다. 값은 루트 `build.gradle`의 `ext` 한곳에만 둔다(`jackson-bom.version`, `tomcat.version`, `netty.version`, `postgresqlVersion`). 모듈의 `build.gradle`에 따로 적지 않는다.
- Spring Boot를 올려 그쪽이 정한 버전이 이 값 이상이 되면 그 줄을 지운다(`postgresqlVersion`은 auth가 직접 쓰므로 지우지 말고 맞춘다). 남겨 두면 오히려 낮은 버전에 묶인다.
- 버전을 바꾸면 `bootJar`를 풀어 `BOOT-INF/lib`에 같은 라이브러리의 두 버전이 없는지 본다.

## 이력

- 2026-12-31 T-159b: gateway가 개인 API 키(`X-Api-Key`)를 받아 `POST /api/v1/notify/send`에만 키 주인으로 넘김. `X-Auth-Method`와 `X-Api-Key-Id`를 더함. 키마다 분당 60번, 틀린 키는 주소마다 분당 20번. 게이트웨이가 쓰는 오류 답에서 `instance`를 뺌. auth, notify, `application*.yml`, k8s는 그대로.
- 2026-12-31 T-159g: 개인 API 키를 만들 때 비밀번호를 다시 확인함(400 `AUTH058`, 비밀번호가 없는 계정 403 `AUTH059`, 15분에 5번 틀리면 429 `AUTH060`). 만들어지면 계정 주인에게 알림을 보냄(V13 `auth_api_key.notified_dt`, 못 보낸 것은 5분 주기가 다시 보냄). gateway, notify, `application*.yml`, k8s는 그대로.
- 2026-12-30 T-159e: 개인 API 키 만들기를 사용자마다 1시간에 10번으로 제한(429 `AUTH056`, Redis를 못 쓰면 503 `AUTH057`), 끊은 지 30일이 지난 행을 매일 04:40에 지움(`ApiKeyCleanupScheduler`), 늦게 닿는 쓰기가 지운 키를 다시 놓지 못하게 함, 오류 답이 받은 값을 되돌려 주지 않음. gateway가 읽는 값, 마이그레이션, `application*.yml`, k8s는 그대로.
- 2026-12-30 T-159a: 계정의 개인 API 키를 더함(`/api/v1/users/me/api-keys`, V12 `auth_api_key`, 에러 코드 `AUTH053`~`AUTH055`). 살아 있는 키는 Redis `auth:apikey:{해시}`에 두고 5분마다 다시 씀. `AuthConstants`에 Redis 키와 헤더 `X-Api-Key`의 이름. gateway, `application*.yml`, k8s는 그대로.
- 2026-12-30 T-145: jackson(2.21.10), tomcat(10.1.63), PostgreSQL 드라이버(42.7.15), netty(4.1.142)를 루트에서 올려 auth와 gateway가 같은 버전을 씀. 자원 처리 로그도 같은 규칙으로 가림(`FrameworkLogRedactor`, `ResourceLogRedactor`). gateway `application.yml`은 주석만 고침. API, 마이그레이션, k8s는 그대로.
- 2026-12-29 T-120: Spring Boot를 공개된 마지막 3.5(3.5.16)로 올림(3.2.5 → 3.5.16, Spring Cloud 2023.0.1 → 2025.0.3). gateway 설정 이름이 `spring.cloud.gateway.server.webflux` 아래로 옮겨 감. Flyway의 PostgreSQL 지원이 따로 나뉘어 auth에 `flyway-database-postgresql`을 더함. API와 마이그레이션은 그대로. 테스트: `ForwardedHeadersTest`, `LongPasswordEncoderTest`.
- 2026-12-28 T-130: gateway의 CPU 상한을 300m에서 1500m으로 올림(`k8s/03-gateway.yaml`). 배포 직후 첫 요청이 느린 것을 줄임. `requests`, 메모리, 코드는 그대로.
- 2026-12-28 T-142: 관리자 API로 자기 계정은 바꿀 수 없고(409 `AUTH051`), 마지막 관리자는 바꿀 수 없음(409 `AUTH052`, 본인 탈퇴 포함). 역할과 사용 여부를 바꾸면 바로 적용됨. 잠금 대기 제한은 기다린 시간의 합으로 잼. 마이그레이션, gateway, `application*.yml`, 화면은 그대로. 테스트: `AdminChangePostgresTest`, `UserServiceAdminChangeTest`.
- 2026-12-27 T-137: 이미 가진 역할로 바꿔도 200으로 답함. 개인 설정 수정과 빈 강조색 채우기도 사용자 행을 먼저 잠가 차례로 처리하고, 탈퇴한 사용자는 404 `AUTH009`. 마이그레이션과 API 모양은 그대로. 테스트: `UserChangeOverlapPostgresTest`, `UserPreferenceServiceTest`.
- 2026-12-27 T-136: 사용자 정보를 바꾸는 일과 사용자에 딸린 행을 넣는 일을 사용자 행을 먼저 잠가 차례로 처리함(`UserRowLock.lockActiveUser`). 잠금 대기 제한과 오류(503 `AUTH048`), 마이그레이션, API, gateway는 그대로. 테스트: `UserChangeOverlapPostgresTest`.
- 2026-12-27 T-135: 만료된 지 7일이 넘은 refresh 토큰과 탈퇴한 사용자의 refresh 토큰을 매일 04:20에 지움(`RefreshTokenCleanupScheduler`). 전체 끊기는 만료된 지 하루가 넘은 토큰만 건너뜀. 탈퇴도 사용자 행을 먼저 잠그고, 5초 안에 잠그지 못하면 503 `AUTH048`. 마이그레이션, gateway, `application*.yml`, k8s는 그대로.
- 2026-12-27 T-134: 답을 받지 못한 갱신을 이어 감(`RefreshTokenService`). V11(`auth_refresh_token`의 `parent_id`, `resumed_dt`, `discarded_dt`). 로그인 아이디 인덱스를 더함(V11, `idx_auth_users_login_id_lower`). gateway, `application*.yml`, k8s는 그대로.
- 2026-12-27 T-113: 한 아이디로 로그인을 15분 안에 20번 틀리면 잠시 받지 않음(`LoginAttemptLimiter`, 429 `AUTH050`, `Retry-After`). 본인 탈퇴의 비밀번호 확인도 함께 센다. auth의 `application.yml`에서 SQL 로그를 기본으로 끔(`AUTH_SQL_LOG=true`로 켠다). 마이그레이션, gateway, k8s는 그대로.
- 2026-12-27 T-132: gateway가 Redis 연결이 끊긴 것을 더 빨리 알아챔(`GatewayRedisConfig`). 응답, 기다리는 시간, `application*.yml`, k8s는 그대로.
- 2026-12-27 T-111: gateway가 로그아웃 시각을 2초까지만 기다리고, 확인하지 못하면 503 `COMMON503`과 `Retry-After`로 답함. Redis 클라이언트의 제한 시간과 다시 잇는 간격을 정함(`GatewayRedisConfig`). `application.yml`의 CORS가 `Retry-After`를 내보임. auth, k8s는 그대로.
- 2026-12-26 T-86: gateway의 공개 인증 경로에 요청 수 제한을 둠(`PublicAuthRateLimitFilter`, 429 `GATEWAY429`). 세미콜론과 디코드 뒤에도 남는 퍼센트가 든 경로를 400으로 거절. 프레임워크 로거의 줄에서 쿼리와 요청 원문을 가림(`FrameworkLogRedactor`). `application-local.yml`에 로컬·CI용 한도. `application.yml`, k8s는 그대로.
- 2026-12-26 T-119: gateway의 netty를 최신 4.1(4.1.142)로 올림. 사용자가 올리다 끊은 요청의 로그를 ERROR에서 INFO 한 줄로 낮춤(`ClientDisconnectFilter`, `GatewayErrorHandler`). 응답, `application*.yml`, k8s는 그대로.
- 2026-12-26 T-95a: 새 아이디는 영문 소문자, 숫자, `_` `.` `-`로 4~30자만 받는다(대문자는 소문자로 바꿔 저장, 짧으면 400 `AUTH049`). 대소문자만 다른 아이디는 겹친 것으로 본다. 기존 아이디와 그 로그인은 그대로. 마이그레이션, gateway, `application*.yml`, k8s는 그대로.
- 2026-12-26 T-101: 아이콘 정리 배치가 한 회차에 오래된 것부터 최대 500건만 지우고, 파일 삭제가 연달아 5건 실패하면 그 회차를 끝낸다. 끝 로그에 상한에 걸려 남은 것이 있는지와 멈췄는지를 적는다. 로컬 디스크 저장소의 삭제 실패 로그를 간단히 함. 대상과 유예 3일은 그대로고 마이그레이션은 없다.
- 2026-12-26 T-88: 끊긴 요청의 연결 정리를 고침(gateway의 reactor-netty 1.1.31, netty 4.1.122, `UpstreamCancelFilter`, `UpstreamConnectionGuardFilter`, `UnsentBodyReleasingResponse`). 본인 확인 경로(`/api/v1/auth/toss/**`)를 gateway의 공개 경로에서 뺌. `application*.yml`, k8s는 그대로.
- 2026-12-26 T-89: 쓰지 않는 본인 확인 경로를 기본으로 닫음(`auth.identity-verification.enabled`). 탈퇴의 로그아웃 시각 쓰기에도 2초 제한(`LogoutTimeRecorder`). 닉네임은 보이는 글자가 없으면 빈 값으로 보고, 채움·서식 문자를 받지 않고, NFC로 맞춰 저장. 소셜 로그인 구간 밖에서는 서버 세션(`JSESSIONID`)을 만들지 않음. 소셜이 준 값의 글자를 검사함. 로그인·가입 화면에 보이는 서버 문구를 "~어요/~주세요"로 맞추고 내부 경로·이름을 뺌(auth-ui의 만료 안내도 같은 글). 마이그레이션, gateway, `application*.yml`, k8s는 그대로.
- 2026-12-26 T-103: 소셜 계정을 이을 때 이메일을 견주는 규칙을 엄격하게 했다. 견줄 수 없는 이메일이면 잇지 않고 `email_in_use`로 보내며 새 가입도 하지 않는다(까닭 코드 `EMAIL_NOT_COMPARABLE`). 이미 이어진 소셜 계정의 로그인은 그대로다.
- 2026-12-25 T-82b: 새 이메일은 앞뒤 공백을 떼고 소문자로 맞춘 값으로 저장하고, 조회는 `lower(btrim(email))`를 그 값과 견준다(기존 행은 바꾸지 않는다). V9(`lower(btrim(email))` 유일 인덱스, `email_verified_yn` CHECK, 중복이 있으면 멈춤). 이메일 칸보다 긴 이메일은 이메일 없는 가입으로 받는다(500 아님). 잇기 확인이 계정 행을 잠근 뒤 조건 5도 다시 본다. 잇기·로그인 확인의 거절 로그(내부 계정 id와 까닭 코드). 소셜 로그인 실패는 로그인 화면으로 코드만 실어 보낸다(`oauth_cancelled`, `oauth_failed`), `oauth2.failure-redirect-url`은 더 쓰지 않는다. 꺼진 제공자의 302는 GET에만, 그 밖은 405. 오류 응답에 `Cache-Control: no-store`와 `X-Content-Type-Options: nosniff`, `/error` 직접 열기는 404, Tomcat이 스스로 내는 오류 화면도 안내로 바꿈. gateway와 k8s는 그대로.
- 2026-12-25 T-82a: 로그인은 비밀번호가 맞은 뒤에만 계정 상태를 알려 준다. 본인 확인은 인증 행의 사용자가 요청한 사용자와 같을 때만 처리한다. 요청 글자 값의 길이·제어 문자 검사(400 `AUTH046`, `AUTH047`, 로그인은 401 `AUTH001`)와 화면에 보이는 값의 보이지 않는 문자 거절(U+200C와 U+200D는 아이디 성격의 값에서만 거절). 로그인의 비밀번호는 문자를 가리지 않고 1,024자 상한만 둔다. 사용자 행 잠금 대기 5초 제한(503 `AUTH048`, `Retry-After`, 소셜 계정 잇기 확인 포함). 로그아웃은 잠금을 얻지 못하면 다시 시도하고, 로그아웃 시각은 refresh 토큰을 끊은 트랜잭션 안에서 적고 그 쓰기는 2초 제한을 둔다. 마이그레이션, gateway, `application*.yml`, k8s는 그대로.
- 2026-12-25 T-84b: auth-ui가 켜진 소셜 로그인 버튼만 그린다(`GET /oauth2/providers`). 없거나 읽지 못하면 버튼과 "또는" 구분선이 없다. 로그인 화면이 `error` 쿼리의 코드 셋(`oauth_provider_unavailable`, `oauth_cancelled`, `oauth_failed`)을 안내로 보이고 주소에서 지운다. 화면만 고쳤다.
- 2026-12-25 T-66b: 같은 이메일의 다른 소셜 계정을, 양쪽 다 확인된 이메일일 때만 확인 화면을 거쳐 같은 통합계정에 잇는다(대기 상태 `link`, 경로는 기존 confirm). `auth_users.email_verified_yn`(V7, 기존 행은 모두 `N`). 이어진 소셜 계정으로 로그인할 때 소셜 쪽이 확인한 이메일이 저장된 이메일과 같으면 `Y`로 올린다. 이메일 비교는 앞뒤 공백을 떼고 소문자로. 같은 소셜 계정의 동시 가입은 500 대신 409 `AUTH045`(이메일을 저장하지 않는 경우). 연동 감사 로그. 로그인 확인 화면의 "연결된 계정"에 닉네임을 함께 보인다. gateway, `application*.yml`, k8s는 그대로.
- 2026-12-24 T-66a: 소셜 로그인 확인 단계를 고쳤다(auth와 auth-ui만, gateway는 그대로). 같은 이메일의 기존 계정에 자동으로 잇지 않는다. 대기 정보를 로그인한 브라우저의 쿠키에 묶었다. 같은 토큰은 한 번만 쓰인다. 저장소가 토큰마다 스레드를 만들지 않는다. 소셜 로그인 흐름이 스스로 남기는 로그에 토큰·이메일을 남기지 않는다(거절된 요청의 주소는 T-69). 새 에러 코드 `AUTH044`.
- 2026-12-23 T-58c: auth-ui가 로그인 뒤 주소에 access token을 붙이지 않는다. 소셜 로그인 확인·가입 요청에 `credentials: 'include'`를 넣어 refresh 쿠키가 저장된다. 서버와 gateway는 고치지 않았다.
- 2026-12-14 모바일 앱 `apps/myworld-auth-ui-mobile`은 PR #62로 지웠다. 나중에 다시 설계한다.
