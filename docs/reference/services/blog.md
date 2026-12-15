# blog

어느 봇이든 blog 서비스나 글을 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 서비스: `myworld-blog/` (Go, 마이그레이션은 `myworld-blog/migrations/`)
- 글·카테고리·시리즈 원본은 DB(`bl_post`, `bl_category`, `bl_series`), 관리 화면 `/manage`와 관리자 API `/api/v1/blog/admin/*`
- 화면: `apps/myworld-blog-ui-web/`
- 테이블: `bl_`

## 지켜야 할 것

- 글 형식은 서버(`postadmin` 필드 검사)가 확인한다. 400 응답 `errors`에 칸별 이유가 온다.
- PR #65(2026-12-14) 뒤로 글 추가·수정·발행은 재배포 없이 `/manage`에서 한다. blog 이미지 재배포는 서비스 코드나 마이그레이션이 바뀔 때만 한다.
- 글 이미지 업로드는 없다. 본문 이미지는 https 절대 주소만 보인다(파일 이미지 제공 `/api/v1/blog/assets`는 T-7b에서 걷어냈다). 업로드가 필요하면 새 과제로 연다.
- 옛 파일 글(`blog/posts`)은 goose 데이터 마이그레이션 00005·00006으로 옮겼고 파일은 T-7b에서 지웠다. 다음 blog 마이그레이션 번호는 00007이다.
- 편집기·관리 화면 오류 안내는 앰버(`--color-warning` ← `--mw-color-warning`)와 ! 아이콘을 쓴다. `--color-danger`는 위험 동작과 글 본문 danger 콜아웃·배지에만 쓴다.

## 에이전트 글 등록

- 글은 저장소에 커밋하지 않는다. 일을 한 워커가 글(frontmatter + 본문)을 PR 코멘트로 남긴다. 첫 줄 `<!-- myworld-blog-draft -->`, 그 아래 `markdown` 코드 블록 하나. 이 코멘트가 늘 남는 초안이다. 형식은 `myworld-blog-post` 스킬에 있다.
- 처음 돌리기 전에 체크아웃마다 한 번 `cd e2e && npm ci && npx playwright install chromium`을 한다. 스크립트가 쓰는 `@playwright/test`는 `e2e/package.json`에만 있어서 루트 `npm ci`로는 깔리지 않는다. 없으면 스크립트가 이 준비 단계를 안내하고 끝난다.
- 주인이 자기 터미널에서 `node e2e/blog-draft.mjs --prod --pr <번호>`를 돌리면 Playwright 창이 뜨고, `/manage/posts/new`가 SSO 로그인으로 보낸다. 주인이 아이디·비밀번호로 로그인하면 스크립트가 편집기 칸(`#title`, `#slug`, `#summary`, `#categoryCode`, `#seriesCode`, `#seriesOrder`, `#prNumber`, `#tags`, `#body`)을 채우고 "초안 저장"을 누른 뒤, `POST /api/v1/blog/admin/posts` 응답의 `postId`·`slug`와 편집 주소를 찍고 로그아웃한다. 발행은 주인이 `/manage`에서 한다.
- 실패(로그인 3분 초과, 칸 없음, 400 `errors`, 409 `BLOG006` slug 중복, 막은 요청)하면 아무것도 고치지 않고 멈춘다. 그때는 주인이 코멘트 내용을 `/manage/posts/new`에 붙여 넣는다.
- 운영 도메인 차단 원칙(`verify-myworld` "Production stays out")의 예외는 `e2e/blog-draft.mjs --prod` 하나다. 워커와 verifier는 `--local`(로컬 스택)과 `--self-test`만 쓴다.
- 허용 목록은 `e2e/blog-draft.mjs`의 `isAllowed`에 있고, 표와 자격 저장 금지 규칙은 [`e2e/README.md`](../../../e2e/README.md) "운영 예외"에 있다. 스크립트는 초안 만들기(POST)만 할 수 있고 수정·발행·숨김·카테고리·시리즈 만들기는 막혀 있다.

## 열린 과제

- 글 이미지 업로드(미정). 글이 바뀔 때마다 다시 배포해야 하던 구조는 #65(DB 원본)로 해결돼 열린 과제에서 뺐다.
