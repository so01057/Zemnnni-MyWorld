<!-- source: .claude/skills/myworld-blog-post/SKILL.md sha256:df7bd8eb660f -->
---
name: myworld-blog-post
description: 작업에서 배운 것(Go, Spring과 Go의 차이, 결정, 문제 해결)을 myworld 개발 블로그 글로 쓴다. PR을 열거나 긴 작업을 마칠 때, 그리고 사용자가 블로그 글로 정리해 달라고 할 때 쓴다.
---

# myworld blog post

owner는 Go가 처음이고 이 글들로 공부한다. 글은 공개되고, 에이전트가 쓰며, 사람(꾸민 화면)과 LLM(서비스가 만들어 내는 순수 마크다운)이 함께 읽는다. 설계: [`docs/explanation/blog-service-design.md`](../../../docs/explanation/blog-service-design.md).

## 언제

- PR을 열 때, 또는 긴 작업을 마칠 때. 주제 하나에 글 하나. 배운 것이 없는 PR이면 쓰지 않는다.
- 사소한 수정, 이름 바꾸기, 의존성 버전 올리기는 건너뛴다.
- 다른 사람용 문서처럼 한국어로 쓴다.

## 어디에

글은 저장소에 커밋하지 않는다. 일을 한 워커가 글(frontmatter + 본문)을 자기 PR 코멘트로 남긴다: 첫 줄은 `<!-- myworld-blog-draft -->`, 그 아래 ```` ```markdown ```` 블록 하나. 본문에 코드 블록이 있으면 바깥 울타리는 백틱 네 개(```` ````markdown ````)로 쓴다. 이 코멘트가 늘 남는 초안이고, 등록이 안 될 때의 대체 수단이다.

- 운영 등록은 주인 세션에서만 한다: `node e2e/blog-draft.mjs --prod --pr <번호>`. 주인이 뜬 창에서 로그인하면 `/manage`에 초안으로 저장된다. 워커와 verifier는 `--prod`를 쓰지 않는다. 글을 시험해 보려면 로컬 스택에 `--local`로 올린다.
- 처음 돌리기 전에 체크아웃마다 한 번 준비한다: `cd e2e && npm ci && npx playwright install chromium`. 스크립트가 쓰는 `@playwright/test`는 `e2e/package.json`에만 있어서 루트 `npm ci`로는 깔리지 않는다. 없으면 스크립트가 이 준비 단계를 안내하고 끝난다.
- 등록이 실패하면 주인이 `/manage/posts/new`에 코멘트 내용을 붙여 넣는다. 발행은 주인이 `/manage`에서 한다.
- 카테고리와 시리즈는 `/manage` 편집기 목록(`GET /api/v1/blog/admin/categories`, `GET /api/v1/blog/admin/series`)에서 고른다. 새 카테고리나 시리즈가 필요하면 주인에게 묻는다. 스크립트는 만들지 않는다.

```markdown
---
title: "제목: 무엇을 했고 무엇을 배웠나"
slug: kebab-case-slug
category: go-study            # /manage 편집기 목록의 카테고리 코드
tags: [go, http]
series: go-intro              # 선택, /manage 편집기 목록의 시리즈 코드
seriesOrder: 1                # series가 있으면 필수
summary: "목록 카드와 상단 요약 박스에 나올 한두 문장"
pr: 31                        # 선택, 관련 PR 번호
---
```

`date`는 쓰지 않는다: 발행일은 주인이 발행할 때 정해진다. 지금 있는 카테고리: `go-study`(Go 문법과 도구), `work-log`(작업이 무엇을 왜 했나), `troubleshooting`(문제와 해결), `architecture`(구조와 결정).

## 구성

1. 첫머리에 이 글에서 무엇을 배우는지 쉬운 말로 요약한다.
2. 문단은 짧게(두세 문장). 몇 문단마다 소제목. 비교는 표로.
3. 흐름은 Mermaid 다이어그램(```` ```mermaid ````) 하나 이상으로 보여준다.
4. Go를 다룰 때는 옆에 Java나 Spring에서 대응하는 것을 보여준다. owner는 Spring을 잘 안다.
5. 마지막은 "정리"(세 줄 이하)와, 도움이 되면 다음에 읽을 글.

## 컴포넌트

아래만 쓴다. 각각 순수 마크다운으로 바뀌는 규칙이 있어 LLM용 사본도 읽기 좋게 남는다.

| 쓰는 법 | 화면 | 쓰임 |
|---|---|---|
| `:::callout{type=note}` … `:::` | 색 박스. 종류: `note`, `tip`, `warn`, `danger`, `java-vs-go` | 놓치면 안 되는 한 가지 |
| `::::tabs` / `:::tab{label="Java"}` … `:::` / `::::` | 탭 | 같은 코드를 Java와 Go로 |
| `:::compare` + 표 + `:::` | 비교 카드 | 선택지 나란히 보기 |
| `:badge[Go 1.25]{tone=info}` | 작은 배지 | 버전, 상태 |
| `:::steps` + 번호 목록 + `:::` | 세로 단계 | 절차 |
| `![캡션](https://…/image.png)` | 캡션과 확대가 있는 이미지 | 스크린샷, 직접 그린 그림. 업로드가 없어 https 절대 주소만 보인다 |

다른 지시문을 지어내지 않는다. 서버와 화면이 모르는 지시문은 그대로 글자로 보인다.

## 체크리스트

- [ ] 사실이 코드와 PR에 맞다. 파일 경로와 이름이 실제로 있다.
- [ ] 비밀값, 호스트 이름, IP 주소, 개인정보, 공개되지 않은 내부 URL이 없다.
- [ ] 한 주제, 휴대폰에서 읽기 좋다: 짧은 문단, 소제목, 다이어그램 하나 이상.
- [ ] `--local`로 한 번 올려 봤거나, 서버 400 `errors`를 고쳤다.
