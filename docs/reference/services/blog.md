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

## 열린 과제

- 글 이미지 업로드(미정). 글이 바뀔 때마다 다시 배포해야 하던 구조는 #65(DB 원본)로 해결돼 열린 과제에서 뺐다.
