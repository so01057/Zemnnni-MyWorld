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
| `blog-draft.mjs` | blog `/manage` 초안 등록 (스펙이 아닌 스크립트, `npm test`가 돌리지 않는다) | 없음 — 주인이 열린 창에서 로그인. 아래 "운영 예외" |

계정 정보는 코드나 커밋에 두지 않는다. 셸에서 넘긴다.

```bash
E2E_LOGIN_ID=... E2E_LOGIN_PASSWORD=... npx playwright test auth-login.spec.js
```

## 운영 예외: `blog-draft.mjs`

운영 도메인으로 쓰기 요청을 보내는 것은 이 폴더에서도, 저장소 전체에서도 `blog-draft.mjs --prod` 하나다. 에이전트가 PR 코멘트로 남긴 학습 글을 blog `/manage` 편집기에 **초안**으로 올린다. 발행·숨김·수정은 하지 않는다.

처음 한 번, 체크아웃마다 준비한다. 스크립트가 쓰는 `@playwright/test`는 `e2e/package.json`에만 있어서 루트 `npm ci`로는 깔리지 않는다. 없으면 스크립트가 이 준비 단계를 안내하고 끝난다.

```bash
cd e2e && npm ci && npx playwright install chromium && cd ..
```

```bash
node e2e/blog-draft.mjs --prod --pr <번호>      # 주인 세션에서만. 열린 창에서 주인이 로그인한다
node e2e/blog-draft.mjs --local <post.md>       # 로컬 스택. 검증·무인 실행은 이것만 쓴다
node e2e/blog-draft.mjs --self-test             # 네트워크·브라우저 없이 변환과 허용 목록 확인
```

- **주인 세션에서만**: `--prod`는 주인이 직접 연 터미널에서 돌린다. 워커와 verifier는 `--prod`를 쓰지 않는다. 에이전트 대화로 자격이 오가지 않게 하기 위해서다.
- **허용 목록(기본 거부)**: 스크립트 안 `isAllowed(target, method, url)`에 있는 요청만 보내고, 나머지는 끊어 `막은 요청 N건`과 origin+pathname으로 보고한다. 서비스 워커는 막고 WebSocket은 모두 닫는다.

  | origin | 허용 |
  |---|---|
  | blog 웹 | GET `/manage/posts/new`, `/manage/posts/<id>`, `/assets/*`, `/manifest.json`, `/icon-*.svg`, `/index.html` |
  | auth 웹(로그인 화면) | GET `/`와 같은 정적 파일 |
  | gateway | GET `/api/v1/blog/admin/categories`, `/series`, `/post-statuses`, `/posts/<id>` · POST `/api/v1/blog/admin/posts` · POST `/api/v1/auth/login`, `/silent`, `/logout` · GET `/api/v1/users/me/preferences`(편집기가 읽는 주인 설정, GET만) · 이 경로들의 OPTIONS |

  글 수정(PUT), 상태 바꾸기(PUT `.../status`), 카테고리·시리즈 만들기·고치기, 설정 바꾸기(`/users/me/preferences`의 PUT·PATCH 등)는 허용하지 않는다. OAuth 제공자 도메인도 허용하지 않는다(관리자는 아이디·비밀번호로 로그인한다). `--local`은 같은 경로를 localhost origin으로 허용하고(Vite 개발 서버 모듈 경로 포함), `*.zemnnni.com` 요청이 1건이라도 나가려 하면 실패한다.
- **자격 저장 없음**: `chromium.launch` + `newContext({ serviceWorkers: 'block' })`만 쓴다. 영속 프로필, storageState, trace, 영상, HAR, `--prod` 스크린샷을 만들지 않고 쿠키·토큰을 읽지 않는다. 로그에는 주소의 origin+pathname과 POST 응답의 `postId`·`slug`·`status`만 찍는다. 브라우저 프로필은 전용 임시 폴더에 두고 끝에 지운다. `--self-test`가 금지된 API가 코드에 없는지 확인한다.
- **아이디·비밀번호**: `--prod`는 읽지 않는다(환경 변수가 있어도 무시하고 경고). `--local`만 검증용 로컬 계정을 `BLOG_DRAFT_LOGIN_ID`, `BLOG_DRAFT_LOGIN_PASSWORD`로 받는다.
- **실패하면 멈춘다**: 로그인 3분 초과, 칸을 못 찾음, 400 `errors`, 409 `BLOG006`(slug 중복), 막은 요청 때문에 저장 안 됨. 재시도나 수정(PUT)을 하지 않고 종료 코드 1로 끝난다. 그때는 주인이 PR 코멘트의 초안을 `/manage/posts/new`에 붙여 넣는다.
