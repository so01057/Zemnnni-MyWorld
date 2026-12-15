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
- 이 영역 PR은 모두 CODEOWNERS 경로라 needs-owner로 주인이 머지한다. spec에 `Sensitive: yes`.
- `myworld-common/`을 바꾸면 그 라이브러리를 쓰는 서비스 전부의 verify를 통과해야 한다.
- 보안·인증 정책 판단은 그 단계의 봇이 Needs you로 주인에게 묻는다.
- gateway의 `INVEST_OWNER_USER_ID`는 시크릿 `myworld-invest-owner-secret`에서 읽는다(optional). 없거나 비면 invest API는 모든 사용자에게 403이다. 값은 서버에만 두고 저장소에 올리지 않는다.

## 이력

- 2026-12-14 모바일 앱 `apps/myworld-auth-ui-mobile`은 PR #62로 지웠다. 나중에 다시 설계한다.
