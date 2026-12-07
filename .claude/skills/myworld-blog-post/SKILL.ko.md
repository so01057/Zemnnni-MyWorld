<!-- source: .claude/skills/myworld-blog-post/SKILL.md sha256:dced1a031963 -->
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

`blog/posts/<YYYY>/<MM>/<slug>/index.md`, 이미지는 같은 폴더(`./flow.png`). 작업과 같은 PR에 넣는다. `blog-post-frontmatter` lint가 경로, frontmatter, 지시문을 검사한다.

```markdown
---
title: "제목: 무엇을 했고 무엇을 배웠나"
slug: kebab-case-slug
date: 2026-12-08
category: go-study            # blog/blog.config.json 의 카테고리
tags: [go, http]
series: go-intro              # 선택, blog/blog.config.json 의 시리즈
seriesOrder: 1                # series가 있으면 필수
summary: "목록 카드와 상단 요약 박스에 나올 한두 문장"
pr: 31                        # 선택, 관련 PR 번호
---
```

카테고리: `go-study`(Go 문법과 도구), `work-log`(작업이 무엇을 왜 했나), `troubleshooting`(문제와 해결), `architecture`(구조와 결정). 카테고리나 시리즈가 새로 필요하면 `blog/blog.config.json`에 먼저 더한다.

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
| `![캡션](./image.png)` | 캡션과 확대가 있는 이미지 | 스크린샷, 직접 그린 그림 |

다른 지시문을 지어내지 않는다. lint가 막는다.

## 체크리스트

- [ ] 사실이 코드와 PR에 맞다. 파일 경로와 이름이 실제로 있다.
- [ ] 비밀값, 호스트 이름, IP 주소, 개인정보, 공개되지 않은 내부 URL이 없다.
- [ ] 한 주제, 휴대폰에서 읽기 좋다: 짧은 문단, 소제목, 다이어그램 하나 이상.
- [ ] `npm run verify:lint` 통과.
