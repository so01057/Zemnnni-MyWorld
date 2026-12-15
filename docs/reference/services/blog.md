# blog

어느 봇이든 blog 서비스나 글을 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 서비스: `myworld-blog/` (Go, 마이그레이션은 `myworld-blog/migrations/`)
- 글: `blog/posts/`, 설정 `blog/blog.config.json`
- 화면: `apps/myworld-blog-ui-web/`
- 테이블: `bl_`

## 지켜야 할 것

- 글 형식은 lint `blog-post-frontmatter`로 확인한다.
- 글은 이미지에 구워진다. 글이 바뀌어 머지되면 blog 이미지를 다시 배포해야 한다(verifier가 ops에게 알릴 때 "글 변경"을 적는다).

## 열린 과제

- 글이 바뀔 때마다 다시 배포해야 하는 구조를 바꾸는 개선. 2026-12-12에는 제안만 하기로 했고, 2026-12-15에 blog 쪽 과제로 넘어왔다. 방향은 주인 결정이 필요하다.
