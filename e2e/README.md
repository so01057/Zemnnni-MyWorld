# e2e

운영 도메인(`*.zemnnni.com`)을 대상으로 하는 Playwright 스펙이다. 배포 후 운영 화면을 확인할 때 쓴다.
변경을 검증할 때는 이것 대신 로컬 스택을 쓰는 `npm run verify:e2e`(`verify-myworld` 스킬)를 쓴다. 이 스펙들은 CI와 무인 실행에서 돌지 않는다.

```bash
cd e2e
npm ci
npm test
```

| 스펙 | 대상 | 필요한 값 |
|---|---|---|
| `auth-login.spec.js` | 로그인 화면 | 로그인 성공 테스트는 `E2E_LOGIN_ID`, `E2E_LOGIN_PASSWORD`가 있을 때만 돈다. 없으면 그 테스트만 건너뛴다 |
| `auth-oauth-flow.spec.js` | OAuth 대기 토큰 흐름 | 없음 (API 응답을 가로채서 확인) |
| `invest-detail.spec.js` | invest 상세 화면 | 없음 |

계정 정보는 코드나 커밋에 두지 않는다. 셸에서 넘긴다.

```bash
E2E_LOGIN_ID=... E2E_LOGIN_PASSWORD=... npx playwright test auth-login.spec.js
```
