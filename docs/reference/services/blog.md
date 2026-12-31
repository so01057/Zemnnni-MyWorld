# blog

어느 봇이든 blog 서비스나 글을 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 서비스: `myworld-blog/` (Go, 마이그레이션은 `myworld-blog/migrations/`)
- 작업 보고·릴리즈 노트를 저장할 수 있는 계정: `REPORT_USER_IDS`(쉼표로 나눈 ID 목록). 운영은 `k8s/24-blog-backend.yaml`이 시크릿 `myworld-invest-owner-secret`의 `INVEST_OWNER_USER_ID`에서 읽는다(optional, 이 시크릿은 gateway의 invest 주인 검사도 쓴다). 없거나 비면 blog는 뜨고 아무도 저장하지 못한다.
- 글·카테고리·시리즈 원본은 DB(`bl_post`, `bl_category`, `bl_series`), 관리 화면 `/manage`와 관리자 API `/api/v1/blog/admin/*`
- 화면: `apps/myworld-blog-ui-web/`
- 테이블: `bl_`

## 지켜야 할 것

- 글 형식은 서버(`postadmin` 필드 검사)가 확인한다. 400 응답 `errors`에 칸별 이유가 온다.
- PR #65(2026-12-14) 뒤로 글 추가·수정·발행은 재배포 없이 `/manage`에서 한다. blog 이미지 재배포는 서비스 코드나 마이그레이션이 바뀔 때만 한다.
- 글 이미지 업로드는 없다. 본문 이미지는 https 절대 주소만 보인다(파일 이미지 제공 `/api/v1/blog/assets`는 T-7b에서 걷어냈다). 업로드가 필요하면 새 과제로 연다.
- 옛 파일 글(`blog/posts`)은 goose 데이터 마이그레이션 00005·00006으로 옮겼고 파일은 T-7b에서 지웠다. 00007은 초안 가져오기 기록(`bl_draft_import`, `bl_draft_import_status`, `bl_draft_import_cursor`)이다. 다음 blog 마이그레이션 번호는 00008이다.
- 편집기·관리 화면 오류 안내는 앰버(`--color-warning` ← `--mw-color-warning`)와 ! 아이콘을 쓴다. `--color-danger`는 위험 동작과 글 본문 danger 콜아웃·배지에만 쓴다.

## 에이전트 글 등록

- 글은 저장소에 커밋하지 않는다. 일을 한 워커가 글(frontmatter + 본문)을 PR 코멘트로 남긴다. 첫 줄 `<!-- myworld-blog-draft -->`, 그 아래 `markdown` 코드 블록 하나. 이 코멘트가 늘 남는 초안이다. 형식은 `myworld-blog-post` 스킬에 있다.

### 머지되면 자동 저장 (`internal/draftimport`)

- PR이 머지되면 blog 서비스가 그 PR의 초안을 `bl_post`에 `DRAFT`로 저장한다. 발행은 주인이 `/manage`에서 한다. 이 패키지는 발행·수정·숨김을 부르지 않고 `postadmin.Service.CreatePost`만 부른다(만든 사람 `draft-import`). 그래서 `/manage`에서 쓴 글과 같은 검사를 거친다.
- 켜고 끄기: 환경 변수 `BLOG_DRAFT_REPO`(`owner/name`). 비어 있으면 꺼진다. 로컬 스택·CI·테스트는 비워 둔다. 운영은 `k8s/24-blog-backend.yaml`에 `so01057/Zemnnni-MyWorld`(비밀값 아님).
- 읽는 곳: 공개 REST API `https://api.github.com`만(호스트는 코드에 고정, 다음 쪽 `Link`도 같은 호스트만 따른다). 저장소가 공개라 토큰을 쓰지 않는다. 밖에서 운영 DB로 쓰는 길을 새로 만들지 않는다. 이미지(distroless static)에 CA 인증서가 들어 있다.
- 주기: 기동 뒤 한 번, 그 뒤 1시간마다. `GET /repos/{repo}/issues/comments?since=…&sort=updated&direction=asc&per_page=100`을 끝 쪽까지 읽는다. 처음 기준은 2026-12-14T00:00:00Z, 그 뒤는 마지막으로 끝까지 읽은 시각에서 하루를 뺀 때(`bl_draft_import_cursor`). 중간에 멈추면 마지막으로 읽은 코멘트의 `updated_at`부터 잇는다.
- 받는 코멘트: 첫 줄이 표시인 것 중 `author_association`이 `OWNER`인 것만. 공개 저장소라 누구나 코멘트를 달 수 있어서다. 다른 사람 것은 저장하지 않고 PR 번호만 로그에 남긴다. 한 PR에 여럿이면 마지막에 단 것(`e2e/blog-draft.mjs`와 같은 규칙).
- 머지 확인: `GET /repos/{repo}/pulls/{n}`의 `merged_at`. 머지 전이면 `WAITING`으로 두고 다음 차례에 다시 본다. 머지 없이 닫혔거나 PR이 아닌 이슈면 `CLOSED`로 두고 그만 본다.
- 기록(`bl_draft_import`, PR 하나에 한 줄): `WAITING` 머지 기다림, `SAVED` 초안 저장(`post_id`), `EXISTS` 같은 slug나 PR 번호의 글이 이미 있음, `INVALID` 검사 걸림(`reason`), `CLOSED`. `SAVED`·`EXISTS`·`CLOSED`는 끝이라 코멘트가 바뀌거나 주인이 글을 고치거나 숨겨도 다시 쓰지 않는다. `INVALID`는 코멘트가 고쳐졌을 때만 다시 해 본다. 크기 상한으로 건너뛴 코멘트도 `INVALID` 줄로 남는다(아래 "요청 한도"). 이 줄은 `comment_body`가 비어 있고, 그 PR의 초안을 읽으면 언제 단 것이든 그 초안으로 바뀐다. 초안을 읽을 때만 바뀌므로, 그 코멘트가 뒤에 초안이 아닌 글로 줄어들면 줄은 `INVALID`로 남는다(이유 문구가 "초안인지는 모른다"라 틀린 말은 아니다). 글 저장과 기록 사이에 멈추면 다음 차례가 slug·PR 번호로 그 글을 찾아 `SAVED`로 적고 새로 만들지 않는다.
- 읽기 규칙: `draft.go`의 `ExtractDraft`·`ParsePost`·`ToForm`·`Validate`는 `e2e/blog-draft.mjs`(`extractDraft`·`parsePost`·`toForm`)와 편집기 `validate`를 옮긴 것이다. 예문 `myworld-blog/internal/draftimport/testdata/drafts.json`을 Go 시험과 `node e2e/blog-draft.mjs --self-test`가 함께 돌린다. 한쪽을 고치면 다른 쪽과 예문도 고친다. frontmatter에 `pr`이 없으면 코멘트가 달린 PR 번호를 넣는다.
- 요청 한도: 토큰 없는 한도는 시간당 60회다. 한 차례에 40회까지 쓰고(코멘트 목록은 그 절반까지), 남은 것은 다음 차례로 넘긴다. 403(남은 횟수 0)·429면 `Retry-After`나 `X-RateLimit-Reset`까지 쉰다. 요청마다 15초 제한, 응답은 8MB 상한. 한 쪽이 8MB를 넘으면 `per_page`를 절반씩 줄여 마지막으로 읽은 코멘트부터 다시 읽고, 코멘트 하나가 상한을 넘으면 그 하나만 건너뛴다(누가 긴 코멘트를 많이 달아도 가져오기가 멈추지 않는다). 건너뛴 코멘트는 잘린 응답의 앞부분에서 `id`·`issue_url`·`author_association`만 읽어(추가 요청 없음, 본문은 읽지도 저장하지도 않는다) WARN 로그에 PR 번호·코멘트 id·작성자를 남긴다. 실제 GitHub 응답은 칸 순서가 `…, issue_url, id, …, created_at, updated_at, body, author_association, …`라 `body`가 `author_association`보다 앞에 온다. 그래서 상한을 넘은 코멘트는 작성자를 읽지 못해 로그에 `author=모름`이 찍히고, 누가 단 것이든 늘 "작성자가 저장소 주인인지 모른다" 줄이 된다. 남의 큰 코멘트에도 줄이 생긴다. 줄은 그 PR에 줄이 없을 때만 `INVALID`로 하나 만든다(`reason`이 "코멘트가 응답 크기 상한을 넘어…"로 시작). 줄이 이미 있으면 그대로 두므로 같은 코멘트로 줄이 늘지 않고, 이 줄은 주인의 초안을 막지 않는다(위 "기록"). 코드에는 작성자가 `OWNER`로 읽히면 "작성자: OWNER" 줄을 만들고 다른 사람 것으로 읽히면 로그만 남기는 갈래도 있지만, 작성자가 본문보다 앞에 올 때만 타므로 지금 GitHub 응답 순서로는 타지 않는다. id나 PR 번호를 못 읽었으면 줄 없이 로그에 요청 주소만 남긴다. GitHub 코멘트 하나는 65,536자까지라 한 건이 응답 크기 상한(8MB)을 넘을 수 없으므로, 운영에서는 이 길(한 건 건너뛰기와 크기 상한 줄)이 생기지 않는다. 줄인 `per_page`는 끝까지 읽으면 100으로 돌아가므로, 큰 코멘트가 최근 24시간 안에 있으면 차례마다 100부터 다시 줄인다(한 시간에 요청 몇 번 더 쓴다). 리다이렉트(3xx)는 따라가지 않고 오류로 본다. 호스트는 `api.github.com` 하나뿐이다.
- GitHub가 안 돼도 기동과 읽기 API는 영향이 없다. 실패는 `[Importer]` 로그만 남기고 다음 차례에 다시 한다.
- 확인: 운영에서 `SELECT pr_number, status_code, reason FROM bl_draft_import ORDER BY pr_number`로 각 PR이 어떻게 됐는지 본다. 크기 상한으로 저장되지 않은 것은 `WHERE reason LIKE '코멘트가 응답 크기 상한%'`로 찾는다.

### 자동 저장이 안 됐을 때

- `INVALID`면 PR 코멘트를 고치면 다음 차례에 다시 해 본다. 머지 뒤 주인이 바로 올리고 싶거나 자동 저장이 꺼져 있으면 아래 `--prod` 길을 쓴다.
- 대체 수단: 주인이 자기 터미널에서 `node e2e/blog-draft.mjs --prod --pr <번호>`를 돌리면 Playwright 창이 뜨고, `/manage/posts/new`가 SSO 로그인으로 보낸다. 주인이 아이디·비밀번호로 로그인하면 스크립트가 편집기 칸(`#title`, `#slug`, `#summary`, `#categoryCode`, `#seriesCode`, `#seriesOrder`, `#prNumber`, `#tags`, `#body`)을 채우고 "초안 저장"을 누른 뒤, `POST /api/v1/blog/admin/posts` 응답의 `postId`·`slug`와 편집 주소를 찍고 로그아웃한다. 발행은 주인이 `/manage`에서 한다.
- 처음 돌리기 전에 체크아웃마다 한 번 `cd e2e && npm ci && npx playwright install chromium`을 한다. 스크립트가 쓰는 `@playwright/test`는 `e2e/package.json`에만 있어서 루트 `npm ci`로는 깔리지 않는다. 없으면 스크립트가 이 준비 단계를 안내하고 끝난다.
- 실패(로그인 3분 초과, 칸 없음, 400 `errors`, 409 `BLOG006` slug 중복, 막은 요청)하면 아무것도 고치지 않고 멈춘다. 그때는 주인이 코멘트 내용을 `/manage/posts/new`에 붙여 넣는다.
- 운영 도메인 차단 원칙(`verify-myworld` "Production stays out")의 예외는 `e2e/blog-draft.mjs --prod` 하나다. 워커와 verifier는 `--local`(로컬 스택)과 `--self-test`만 쓴다.
- 허용 목록은 `e2e/blog-draft.mjs`의 `isAllowed`에 있고, 표와 자격 저장 금지 규칙은 [`e2e/README.md`](../../../e2e/README.md) "운영 예외"에 있다. 스크립트는 초안 만들기(POST)만 할 수 있고 수정·발행·숨김·카테고리·시리즈 만들기는 막혀 있다.

## 열린 과제

- 글 이미지 업로드(미정). 글이 바뀔 때마다 다시 배포해야 하던 구조는 #65(DB 원본)로 해결돼 열린 과제에서 뺐다.
