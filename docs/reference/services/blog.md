# blog

어느 봇이든 blog 서비스나 글을 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 서비스: `myworld-blog/` (Go, 마이그레이션은 `myworld-blog/migrations/`)
- 글·카테고리·시리즈 원본은 DB(`bl_post`, `bl_category`, `bl_series`), 관리 화면 `/manage`와 관리자 API `/api/v1/blog/admin/*`
- 화면: `apps/myworld-blog-ui-web/`
- 테이블: `bl_`
- 본인만 보는 작업 보고와 릴리즈 노트: `bl_report`, `/api/v1/blog/reports`

## 지켜야 할 것

- 글 형식은 서버(`postadmin` 필드 검사)가 확인한다. 400 응답 `errors`에 칸별 이유가 온다.
- PR #65(2026-12-14) 뒤로 글 추가·수정·발행은 재배포 없이 `/manage`에서 한다. blog 이미지 재배포는 서비스 코드나 마이그레이션이 바뀔 때만 한다.
- 글 이미지 업로드는 없다. 본문 이미지는 https 절대 주소만 보인다(파일 이미지 제공 `/api/v1/blog/assets`는 T-7b에서 걷어냈다). 업로드가 필요하면 새 과제로 연다.
- 옛 파일 글(`blog/posts`)은 goose 데이터 마이그레이션 00005·00006으로 옮겼고 파일은 T-7b에서 지웠다. 00007은 초안 가져오기 기록(`bl_draft_import`, `bl_draft_import_status`, `bl_draft_import_cursor`)이다. 00008은 작업 보고(`bl_report`), 사용자별 저장 횟수(`bl_report_usage`), 알림 outbox(`bl_notify_outbox`)다. 다음 blog 마이그레이션 번호는 00009다.
- 편집기·관리 화면 오류 안내는 앰버(`--color-warning` ← `--mw-color-warning`)와 ! 아이콘을 쓴다. `--color-danger`는 위험 동작과 글 본문 danger 콜아웃·배지에만 쓴다.

## 작업 보고와 릴리즈 노트 (`internal/report`)

정한 계정이 하루 보고(`daily`)와 서비스별 릴리즈 노트(`release`)를 두고 본인만 읽는다(T-167a). 공개 글과 다른 테이블(`bl_report`)이라 글 목록, 찾기, 시리즈, 댓글, `llms.txt`에 섞여 나갈 길이 없다. `bl_post`와 이어 붙이지 않는다.

| API (`/api/v1/blog` 아래) | 하는 일 |
|---|---|
| `POST /reports` | 새로 만들면 201, 같은 `kind`+`key`가 있으면 내용을 바꾸고 200. 답은 `{kind, key, path}` |
| `GET /reports?kind=&service=&before=&limit=` | 새것부터(`reportDate`, 같은 날은 나중에 만든 것부터), 본문 없이. 답은 `{items, hasNext, nextBefore, services}`. 다음 쪽은 `before`에 `nextBefore`를 넣는다. `limit` 기본 30, 100을 넘으면 100, 0과 음수는 400 |
| `GET /reports/{kind}/{key}` | 하나. 본문 `body`는 markdown 원문이다 |
| `DELETE /reports/{kind}/{key}` | 하나를 지운다. 이미 보낸 알림은 남는다 |

- 사용자는 `X-User-Id`로만 안다. 없으면 401. 역할은 보지 않는다(개인 API 키 요청에는 역할 헤더가 없다). ADMIN도 남의 것은 볼 수 없고, 남의 것과 없는 것은 같은 404다. 게이트웨이는 `/api/v1/blog/**`를 로그인 없이도 통과시키므로 401은 blog가 낸다.
- 저장(`POST`)은 정한 계정만 한다. 환경 변수 `REPORT_USER_IDS`(쉼표로 나눈 사용자 ID, 앞뒤 공백과 빈 칸은 버림)를 뜰 때 읽는다. 비었거나 없으면 아무도 저장하지 못하고 경고 로그를 남긴다. 로그에는 계정 수만 남기고 ID는 남기지 않는다. 실제 ID는 저장소에 두지 않는다. 목록에 없으면 403(`COMMON403`)이다. 401과 403은 본문을 읽기 전에 답하고 연결을 닫으며, 아래의 동시 저장 수와 저장 횟수에 세지 않는다. 읽기와 지우기는 목록에 없어도 본인 것이면 된다.
- 로컬 스택은 지어낸 ID 하나만 넣는다(`scripts/dev-stack.sh`). smoke의 `blog 보고` 단계가 그 ID로 저장한다.
- `POST` 칸: `kind`, `key`, `service`, `reportDate`, `title`, `summary`, `body`, `notify`. 모르는 칸은 400이고 `errors`에 칸별 이유가 온다.
  - `key`는 `[a-z0-9-]` 1~80자. `daily`는 `reportDate`와 같아야 하고, `release`는 보내는 쪽이 정한다(`plan-20270101-0930`).
  - `service`는 `release`에만, 필수다. 목록은 코드 `report.Services` 한 곳에 있고, 화면은 목록 답의 `services`를 쓴다.
  - `reportDate`는 한국 날짜로 오늘부터 7일 전까지. `notify`가 `false`인 `release`만 1년 전까지. 고칠 때도 같은 검사를 한다.
  - `title` 1~200자, `summary` 200자까지, `body` 1바이트~64KB(UTF-8 바이트). `title`과 `summary`는 알림 계약(`notifyevent.Event.Validate`)에 직접 물어보므로 `notify`가 `false`여도 규칙이 같다.
- 사용자마다 `daily` 400개, `release` 2,000개만 남긴다. 새로 만들 때 `reportDate`가 가장 오래된 것부터 지운다. 꽉 찬 상태에서 가장 오래된 날짜로 새로 넣으면 방금 넣은 것이 지워지고, 답은 그대로 201이지만 알림은 만들지 않는다.
- `POST`는 본문 읽기에 시간 제한을 두고 동시에 받는 저장 수를 제한한다(`report/slots.go`). 본문이 제때 다 오지 않으면 408(`COMMON408`), 동시에 받는 수를 넘으면 429(`COMMON429`)와 `Retry-After`다. 한 사용자가 자기 자리를 다 써도 다른 사용자의 자리는 남는다.
- 사용자마다 저장 횟수에 한도가 있고(`report/usage.go`), 넘으면 429와 `Retry-After`다. 코드는 짧은 동안의 저장 `COMMON429`, 하루에 새로 만들기 `BLOG008`, 하루에 알림과 함께 새로 만들기 `BLOG009`. 하루는 한국 날짜다. 시각은 서버가 아니라 DB의 것을 사용자별 잠금을 얻은 뒤에 읽으므로, 서버가 여럿이어도 한도는 하나다. 거절한 보고는 저장하지 않으며, 만든 뒤 지워도 횟수는 돌아오지 않는다.
- 알림은 새로 만들 때만 같은 트랜잭션에서 `bl_notify_outbox`에 적고, `notifyevent.Relay`가 2초마다 보낸다. `service` `blog`, `type` `report.daily`·`report.release`, 제목은 `title`, 본문은 `summary`, `path` `/reports/<kind>/<key>`, `dedupeKey` `report.<kind>:<key>`. 고칠 때와 `notify`가 `false`일 때는 만들지 않는다. 보고 본문은 넣지 않는다. 지우고 같은 `key`로 다시 만들면 outbox에는 적히지만, 앞의 알림이 남아 있으면 받는 쪽이 같은 알림으로 보고 거른다.
- 모든 답에 `Cache-Control: private, no-store`. 로그에는 갈래, `key`, 본문 크기만 남긴다.
- 탈퇴 이벤트를 받으면 댓글과 함께 그 사용자의 보고, 저장 횟수, 아직 안 보낸 알림을 지운다(`app.removeUser`). 한 사람의 정리가 실패하면 로그를 남기고 ack하지 않은 채 다음 사람으로 넘어가며, 다음 주기에 다시 한다. 다음 주기에는 실패한 사람이 몇 명이든 모두 한 번씩 다시 한다.
- 보고가 없던 옛 이미지로 되돌린 동안이나 옛 서버와 섞여 도는 동안 옛 서버가 받은 탈퇴 이벤트는 댓글만 지우고 보고를 남긴다. 그 이벤트를 스트림에 다시 넣으면 지워진다(여러 번 돌아도 결과가 같다).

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
