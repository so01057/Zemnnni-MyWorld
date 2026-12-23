# 개발 블로그 서비스 설계서 (myworld-blog)

> [!NOTE]
> 작업하며 쓴 기술과 해결 방식을 글로 남기는 기술 블로그다. 글은 에이전트(Claude)가 쓰고, 누구나 로그인 없이 읽고 댓글을 단다. myworld의 첫 Go 서비스로, Go 공통 모듈과 Go 서비스 규칙을 여기서 처음 만든다.
> 상태: 설계 2판 (2026-12-08). 결정이 필요한 항목은 [10장](#10-결정할-것)에 모았다.
> 2026-12-14 바뀜: 글 원본이 파일(`blog/posts`)에서 DB(`bl_post`)로 옮겨 갔다(PR #65). 글은 관리 화면 `/manage`와 관리자 API로 쓴다.
> 2026-12-15 바뀜: 파일 원본과 파일 이미지 제공을 걷어냄(T-7b). `blog/posts`, `cmd/postsql`, lint `blog-post-frontmatter`, `/api/v1/blog/assets`가 없어졌다.
> 2026-12-16 바뀜: 에이전트 글은 PR 코멘트 초안으로 남기고 주인 세션이 등록한다(#137, #158).
> 2026-12-23 바뀜: PR이 머지되면 blog 서비스가 그 초안을 `/manage`에 초안(DRAFT)으로 저절로 저장한다(T-56, `internal/draftimport`). 주인 세션 등록(`blog-draft.mjs --prod`)은 자동 저장이 안 됐을 때의 대체 수단이다.

---

## 1. 목표와 범위

**하는 것**

- 글을 기술 블로그답게 보여준다. 여백과 타이포그래피, 콜아웃, 탭, 비교 카드, 배지, 표, 이미지와 캡션, Mermaid 흐름도, 목차.
- 같은 글을 LLM이 읽기 좋은 순수 마크다운으로도 내려준다([4장](#4-글-원본과-두-가지-출력)).
- 카테고리, 태그, 시리즈로 글을 묶는다. 시리즈는 "Go 입문"처럼 순서대로 읽는 공부용 묶음이다.
- 댓글과 대댓글(한 단계). **로그인 없이** 쓸 수 있다.
- 에이전트가 작업을 마치거나 PR을 올릴 때 배운 점을 글로 남긴다([8장](#8-에이전트-글쓰기-흐름)).

**하지 않는 것 (v1)**

- 좋아요, 조회수 통계, 전문 검색, 알림, 웹 이미지 업로드(본문 이미지는 https 절대 주소로 건다).
- 회원가입 유도. 로그인 버튼은 있지만 어떤 기능도 로그인을 요구하지 않는다.

---

## 2. 접근성 원칙: 공개가 기본, 로그인은 개인화만

기존 서비스(invest, plan 등)가 로그인을 필수로 둔 이유는 증권사 키 같은 개인 토큰과 인증 정보를 다루기 때문이다. 블로그는 다루는 개인 정보가 없는 공개 정보 공유 서비스라서 반대로 간다. 앞으로 개인 정보를 다루지 않는 서비스는 이 원칙을 따른다.

| 기능 | 비로그인 | 로그인하면 |
|---|---|---|
| 글 목록, 글 읽기, 원문 보기 | 됨 | 같음 |
| 댓글 쓰기 | 닉네임 + 비밀번호로 됨 | 닉네임 자동 입력, 비밀번호 없이 수정·삭제 |
| 내 댓글 수정·삭제 | 작성 때 넣은 비밀번호로 | 내 계정 댓글은 바로 |
| 시리즈 읽은 글 표시 | 이 브라우저에만 기억 | 기기 간 동기화 (v2) |
| 관리자 기능 | 없음 | 관리자 역할만 |

인증 흐름은 기존 그대로다. 게이트웨이는 블로그 경로를 **공개 경로**로 두되, 요청에 유효한 JWT가 있으면 지금처럼 `X-User-Id`, `X-User-Role`을 붙인다(현재 `JwtAuthorizationFilter`가 공개 경로에서도 이렇게 동작한다). 블로그 서비스는 헤더가 있으면 로그인 사용자, 없으면 비회원으로 처리한다.

```mermaid
flowchart LR
    req[브라우저 요청] --> gw{게이트웨이}
    gw -- "JWT 없음" --> anon["헤더 없이 전달<br/>→ 비회원"]
    gw -- "JWT 유효" --> user["X-User-Id 붙여 전달<br/>→ 로그인 사용자"]
    gw -- "JWT 무효(만료 등)" --> anon
    anon --> blog[myworld-blog]
    user --> blog
```

### 2.1 비회원 댓글을 열면서 막아야 할 것

| 위험 | 대응 |
|---|---|
| 도배, 스팸 봇 | IP 기준 속도 제한(기본 1분 3개, 하루 30개), 숨은 입력칸(honeypot), 본문 길이 제한, 링크 3개 초과 시 보류. 숫자와 댓글 받기 여부는 운영 관리 화면(`/manage`)에서 바꾼다([설정 규격](../reference/service-settings.md)) |
| 남의 댓글 사칭 수정·삭제 | 비회원 댓글은 비밀번호(bcrypt 저장)로만 수정·삭제. 로그인 사용자 댓글에는 배지를 달아 비회원과 구분 |
| XSS | 댓글은 마크다운을 쓰지 않고 일반 텍스트 + 자동 링크만. 출력 시 이스케이프 |
| 개인정보 | IP는 원문을 저장하지 않고 일 단위 솔트를 섞은 해시만 저장, 30일 뒤 지움 |
| 운영 | 관리자는 어떤 댓글이든 숨기거나 지운다. 신고 버튼은 v2 |

봇이 문제가 되면 그때 Cloudflare Turnstile 같은 보이지 않는 검사를 붙인다(v2).

---

## 3. 전체 구조

```mermaid
flowchart LR
    subgraph cluster[k3s myworld]
        ui["myworld-blog-ui-web<br/>React 블로그 화면"]
        gw["myworld-gateway<br/>Spring Cloud Gateway"]
        blog["myworld-blog<br/>Go 서비스 :8085"]
        redis[(Redis<br/>탈퇴 Stream)]
    end
    db[(PostgreSQL<br/>bl_* 테이블)]

    blog -- "글 저장 때 순수 md 생성, 읽기" --> db
    ui -- "읽기·댓글·관리 (JWT는 있으면)" --> gw
    gw -- "공개 경로, 헤더는 있으면" --> blog
    redis -- "user-withdrawn" --> blog
```

| 구성 | 역할 |
|---|---|
| `bl_post`, `bl_category`, `bl_series` | 글·카테고리·시리즈 원본. 관리 화면 `/manage`와 관리자 API `/api/v1/blog/admin/*`로 쓴다 |
| `bl_draft_import` | 머지된 PR 초안을 가져온 기록. PR 하나에 한 줄, 다시 쓰지 않게 막는다 |
| `myworld-blog` (Go) | 글 저장 때 순수 md 생성, 글·묶음·댓글·관리자 API |
| `apps/myworld-blog-ui-web` | 블로그 화면. 도메인 `blog.zemnnni.com` |
| `myworld-gateway` | 기존 그대로. 블로그 경로를 공개 경로에 추가 |

---

## 4. 글 원본과 두 가지 출력

글은 에이전트가 쓰고, 사람용 화면과 LLM용 원문 둘 다 필요하다. 두 파일을 따로 손으로 관리하면 내용이 어긋나므로, **원본은 하나만 쓰고 두 출력은 만들어 낸다.**

```mermaid
flowchart LR
    src["index.md (원본)<br/>GFM + 지시문 블록<br/>:::callout, ::::tabs, :::compare ..."]
    src --> view["뷰어용<br/>지시문을 React 컴포넌트로 렌더링"]
    src --> plain["학습용 순수 md<br/>지시문을 일반 마크다운으로 변환<br/>(/posts/slug.md, llms.txt)"]
```

| 출력 | 누가 보나 | 어떻게 만드나 |
|---|---|---|
| 뷰어용 | 사람 | 화면에서 원본을 파싱해 지시문 블록을 컴포넌트로 바꾼다 |
| 학습용 순수 md | LLM, 개발자, 백업 | 글을 저장할 때 Go가 지시문을 일반 마크다운으로 풀어 DB에 저장한다. 콜아웃은 `> **참고**` 인용구, 탭은 소제목 여러 개, 비교 카드는 표로 바뀐다 |

지시문 문법은 `remark-directive` 표준(`:::이름{속성}`)을 쓴다. 지원하지 않는 뷰어에서도 글자가 그대로 읽힌다.

### 4.1 글 필드

처음에는 `blog/posts/<YYYY>/<MM>/<slug>/index.md` 파일과 frontmatter였다. 지금은 같은 필드를 관리 화면과 관리자 API가 받아 `bl_post`에 저장한다. 아래는 그때의 frontmatter 모양이다.

```markdown
---
title: "Go로 첫 HTTP 서버 만들기: net/http와 chi"
slug: go-first-http-server
date: 2026-12-10
category: go-study
tags: [go, http, chi]
series: go-intro
seriesOrder: 2
summary: "Spring의 @RestController에 익숙한 사람이 Go 라우터를 처음 만질 때 알아야 할 것"
pr: 31
---
```

| 필드 | 필수 | 설명 |
|---|---|---|
| `title`, `slug`, `date`, `category` | 예 | `slug`는 전체에서 유일하다 |
| `tags` | 아니오 | 소문자 케밥 표기 |
| `series`, `seriesOrder` | 아니오 | 시리즈 글의 순서 |
| `summary` | 아니오 | 목록 카드, 글 상단 요약 박스, 검색 미리보기 |
| `pr` | 아니오 | 관련 PR 번호. 글 하단에 배지 링크로 붙는다 |

### 4.2 컴포넌트 (핵심만)

남발하면 유지보수가 어려우므로 아래 7개로 시작한다. 새 컴포넌트는 순수 md 변환 규칙과 함께만 추가한다.

| 지시문 | 화면 | 순수 md 변환 |
|---|---|---|
| `:::callout{type=note\|tip\|warn\|danger}` | 왼쪽 강조색 띠 + 옅은 배경 + 아이콘 | `> **참고:** ...` |
| `:::callout{type=java-vs-go}` | Java와 Go 비교용 강조 박스 | `> **Java와 비교:** ...` |
| `::::tabs` + `:::tab{label="Java"}` | 탭 전환 (코드 비교에 주로) | `#### Java` 소제목을 차례로 |
| `:::compare` (표 하나를 감쌈) | 항목별 비교 카드 | 표 그대로 |
| `:badge[Go 1.25]{tone=info}` | 작은 상태 배지 | `**Go 1.25**` |
| `:::steps` (번호 목록을 감쌈) | 세로 단계 표시 | 번호 목록 그대로 |
| `![캡션](https://…/a.png)` (일반 이미지, https 절대 주소) | 캡션 + 클릭 확대 | 그대로 |

```` ```mermaid ```` 블록은 흐름도로 그리고, 순수 md에는 코드 블록 그대로 둔다(LLM이 읽기에 이미 좋다).

서버(`postadmin` 필드 검사)가 필수 필드, `slug` 중복, 등록되지 않은 카테고리를 막는다. 400 응답 `errors`에 칸별 이유가 온다.

### 4.3 저장과 게시

```mermaid
sequenceDiagram
    autonumber
    participant UI as 관리 화면 /manage
    participant Svc as myworld-blog (postadmin)
    participant DB as PostgreSQL
    UI->>Svc: 글 저장 (관리자 API)
    Svc->>Svc: 필드 검사, 본문 sha256
    Svc->>Svc: 지시문 → 순수 md 변환
    Svc->>DB: bl_post에 저장 (초안 또는 발행)
```

글 추가·수정·발행은 재배포 없이 관리 화면에서 한다. blog 이미지는 서비스 코드나 마이그레이션이 바뀔 때만 다시 배포한다. 옛 파일 글은 goose 데이터 마이그레이션 00005·00006으로 DB에 들어왔다. 글 이미지 업로드는 없고, 본문 이미지는 https 절대 주소로 건다.

---

## 5. 화면 디자인

차분한 기술 블로그를 목표로 한다. 장식보다 여백과 글자. 강조색은 하나(myworld 공통 `--color-primary`)와 상태색만 쓴다.

**타이포그래피와 레이아웃**

| 항목 | 값 |
|---|---|
| 본문 최대 폭 | 760px. 넓은 화면에서는 오른쪽에 목차 |
| 줄간격 | 본문 1.75, 코드 1.6 |
| 문단 | 문단 사이 1.2em, 한 문단은 짧게 |
| 제목 | H2 위 2.5em 여백과 옅은 구분선, H3 위 1.8em. 제목마다 앵커 |
| 인용구 | 왼쪽 강조색 3px 띠 + 옅은 배경 (회색 선만 두지 않는다) |
| 코드 블록 | 헤더에 언어 이름과 복사 버튼, 고정폭 글꼴, 긴 줄은 가로 스크롤 |
| 표 | 줄무늬, 머리 고정, 좁은 화면에서는 가로 스크롤 |
| 이미지 | 둥근 모서리, 아래 캡션, 클릭하면 확대(Lightbox) |
| 다크 모드 | 공통 테마 연동, Mermaid 테마도 함께 전환 |
| 움직임 | 목차 강조 정도만. 반짝임과 과한 애니메이션은 쓰지 않는다 |

**화면 구성**

| 화면 | 내용 |
|---|---|
| 목록 | 카드형 목록(제목, 요약, 카테고리 배지, 태그, 날짜, 읽는 시간, 댓글 수). 위쪽에 카테고리 탭, 옆에 태그와 시리즈 |
| 글 | 상단 요약 박스와 메타 정보, 본문, 오른쪽 목차(스크롤 따라 강조), 시리즈 이전·다음 카드, 같은 태그 글, 관련 PR 배지, 댓글 |
| 원문 | 글 상단 "Markdown으로 보기 / 내려받기" 버튼 → 학습용 순수 md |
| 시리즈 | 순서가 있는 목차와 진행률. 읽은 글 표시 |
| 관리 | 관리자만. 댓글 숨김·삭제, 보류된 댓글 확인 |

**렌더링 구성**: `react-markdown` + `remark-gfm`(표, 체크리스트) + `remark-directive`(지시문) + `rehype-highlight`(코드) + `mermaid`(흐름도) + 자체 컴포넌트 7개. 공통 헤더(`AppHeader`), 다크 모드, 강조 색은 `@myworld/ui-common`에서 가져오고, 로그인 세션은 있으면 쓰는 방식으로 붙인다.

---

## 6. 데이터 모델

테이블 접두사는 `bl_`이다. `CLAUDE.md` 접두사 표에 먼저 추가한다. 키는 ULID, 참거짓은 `CHAR(1)` Y/N, 감사 컬럼은 다른 서비스와 같다(zstack **principle-data-identity**).

```mermaid
erDiagram
    bl_category ||--o{ bl_post : "분류"
    bl_series   ||--o{ bl_post : "묶음"
    bl_post     ||--o{ bl_post_tag : ""
    bl_tag      ||--o{ bl_post_tag : ""
    bl_post     ||--o{ bl_comment : "댓글"
    bl_comment  ||--o{ bl_comment : "대댓글 (parent_id)"

    bl_category {
        varchar category_code PK
        varchar name
        int sort_order
    }
    bl_series {
        varchar series_code PK
        varchar title
        text description
    }
    bl_post {
        char post_id PK
        varchar slug UK
        varchar title
        text summary
        text body_source "지시문 포함 원본"
        text body_plain "학습용 순수 md"
        char body_hash
        varchar category_code FK
        varchar series_code FK
        int series_order
        int pr_number
        int reading_minutes
        date publish_date
        char use_yn
    }
    bl_tag {
        char tag_id PK
        varchar name UK
    }
    bl_post_tag {
        char post_id PK
        char tag_id PK
    }
    bl_comment {
        char comment_id PK
        char post_id FK
        char parent_id FK
        char author_user_id "로그인 사용자만, 비회원은 NULL"
        varchar author_name
        varchar password_hash "비회원만"
        char ip_hash "일 단위 솔트, 30일 보관"
        text body
        varchar status_code "SHOWN, HELD, HIDDEN"
        char deleted_yn
    }
```

- 카테고리와 시리즈, 댓글 상태는 코드 테이블이다(zstack **principle-codes-in-tables**). 처음 카테고리: `go-study`(Go 공부), `work-log`(작업 기록), `troubleshooting`(문제 해결), `architecture`(구조와 설계).
- 대댓글은 한 단계만 둔다. 대댓글에 답하면 같은 부모 아래에 붙고 본문 앞에 `@닉네임`을 넣는다.
- 답글이 달린 댓글을 지우면 행은 남기고 `deleted_yn = 'Y'`로 바꿔 "삭제된 댓글입니다"로 보여준다. 답글이 없으면 행을 지운다.
- 회원이 탈퇴하면 Redis Stream `myworld:events:user-withdrawn`을 받아 그 사람의 로그인 댓글을 같은 규칙으로 지운다.

---

## 7. API

모든 경로는 게이트웨이를 거치고 전부 공개 경로다. 응답은 기존 형식을 따른다. 성공은 `{ "success": true, "data": ... }`, 실패는 ProblemDetail(`code`, `traceId`)이다.

| 메서드 | 경로 | 누가 | 설명 |
|---|---|---|---|
| GET | `/api/v1/blog/posts?category=&tag=&series=&page=` | 누구나 | 목록 |
| GET | `/api/v1/blog/posts/{slug}` | 누구나 | 원본 본문, 목차, 이전·다음 글, 같은 태그 글 |
| GET | `/api/v1/blog/posts/{slug}.md` | 누구나 | 학습용 순수 md (`text/markdown`) |
| GET | `/api/v1/blog/categories`, `/tags`, `/series` | 누구나 | 묶음 목록과 글 수 |
| GET | `/api/v1/blog/llms.txt` | 누구나 | 전체 글 목록과 순수 md 링크 |
| GET | `/api/v1/blog/posts/{slug}/comments` | 누구나 | 댓글 트리 (`SHOWN`만, 관리자는 전부) |
| POST | `/api/v1/blog/posts/{slug}/comments` | 누구나 | 댓글·대댓글. 비회원은 `authorName`, `password` 필수 |
| PUT, DELETE | `/api/v1/blog/comments/{id}` | 작성자 | 로그인 댓글은 본인, 비회원 댓글은 `password` 확인 |
| PATCH | `/api/v1/blog/admin/comments/{id}` | 관리자 | 숨김, 보류 해제, 삭제 |

게이트웨이 변경: 라우트 `/api/v1/blog/**` 추가, `JwtAuthorizationFilter` 공개 경로에 `/api/v1/blog/**`(모든 메서드) 추가. 관리 경로 `/admin/**`는 블로그 서비스가 `X-User-Role`로 막는다. 둘 다 CODEOWNERS 경로라 owner가 머지한다.

---

## 8. 에이전트 글쓰기 흐름

글은 owner가 아니라 에이전트가 쓴다. Go가 처음인 owner가 조사 내용과 대화에서 설명한 내용을 공부 자료로 다시 볼 수 있게 남긴다.

```mermaid
flowchart TD
    a[작업 중 조사, 사용자에게 설명] --> b{작업 마무리 또는 PR?}
    b -- 아니오 --> a
    b -- 예 --> f{배운 게 있나?}
    f -- 아니오 --> x[쓰지 않음]
    f -- 예 --> c[배운 점과 결정을 추린다]
    c --> d["글 본문<br/>(콜아웃, 탭, 흐름도 포함)"]
    d --> e["초안을 PR 코멘트로 남김<br/>(myworld-blog-draft 표시)"]
    e --> m{PR 머지?}
    m -- 예 --> g["blog 서비스가 /manage에 초안으로 저장<br/>(1시간마다 GitHub 공개 API)"]
    g --> p["주인이 /manage에서 발행"]
```

- **언제**: PR을 열 때, 또는 긴 작업을 마칠 때. 배운 게 없으면 쓰지 않는다. 짧은 수정, 이름 바꾸기, 의존성 올리기에는 쓰지 않는다.
- **어디에**: 글 파일을 저장소에 커밋하지 않는다. 일을 한 워커가 글(frontmatter + 본문)을 PR 코멘트로 남긴다. 첫 줄은 `<!-- myworld-blog-draft -->`, 그 아래 `markdown` 코드 블록 하나다. 이 코멘트가 늘 남는 초안이다.
- **등록**: PR이 머지되면 blog 서비스가 공개 GitHub API를 1시간마다 읽어, 저장소 주인이 단 초안 코멘트를 `/manage`에 초안(DRAFT)으로 저장한다. 저절로 발행하지 않는다. 발행은 주인이 `/manage`에서 한다. 동작과 기록 규칙은 [blog 서비스 참고](../reference/services/blog.md#머지되면-자동-저장-internaldraftimport)에 있다. 자동 저장이 안 됐을 때만 주인이 자기 세션에서 `node e2e/blog-draft.mjs --prod --pr <번호>`로 올린다. 워커와 verifier는 `--prod`를 쓰지 않는다. 글을 시험할 때는 `--local`(로컬 스택)만 쓴다.
- **무엇을**: 무엇을 왜 했는지, 막힌 곳과 푼 방법, 처음 쓴 Go 문법과 Java와의 차이(`java-vs-go` 콜아웃, Java/Go 탭), 흐름도 하나 이상.
- **읽기 좋게**: 한 글에 한 주제, 문단은 짧게, 소제목·표·콜아웃을 섞는다. 긴 줄글로 채우지 않는다.
- **규칙 위치**: 프로젝트 스킬 `myworld-blog-post`(템플릿, 컴포넌트 사용법, 체크리스트), 자동 저장 `myworld-blog/internal/draftimport`, 대체 등록 스크립트 `e2e/blog-draft.mjs`(허용 목록과 운영 예외는 `e2e/README.md`), `CLAUDE.md` 규칙 표 한 줄.
- **첫 글 후보** (이미 대화에서 정리한 내용):
  1. 게이트웨이는 Spring, 서비스는 Go: 헤더 기반 인증 흐름
  2. JWT 보안 점검: 브라우저 토큰, refresh 회전, 남은 위험
  3. 백엔드 Go 전환 검토: 무엇을 얻고 무엇을 잃나
  4. 운영 서버 이전: WSL k3s에서 우분투 서버로

---

## 9. Go 서비스 구성

블로그가 myworld의 첫 Go 서비스라서 여기서 만든 것을 이후 portfolio 등 전환에 그대로 쓴다.

```text
go.work
go-common/                  공통 모듈 (모든 Go 서비스)
  authheader/               X-User-Id, X-User-Role → context. 필수/선택 로그인 미들웨어
  response/                 ApiResponse, ProblemDetail, 에러 코드
  trace/                    X-Trace-Id, slog 핸들러
  health/                   /health
  withdrawal/               Redis Stream consumer group
  ratelimit/                IP 해시 기준 속도 제한
  ids/                      ULID, Y/N
myworld-blog/
  cmd/server/main.go
  internal/post/            handler.go, service.go, repository.go
  internal/comment/
  internal/catalog/         카테고리, 태그, 시리즈
  internal/content/         지시문 → 순수 md 변환
  migrations/
  Dockerfile
apps/myworld-blog-ui-web/
```

| 항목 | 선택 | Spring에서 대응하는 것 |
|---|---|---|
| 라우터 | `go-chi/chi/v5` | `@RestController`, `@RequestMapping` |
| DB | `jackc/pgx/v5` + SQL 직접 작성 | JPA Repository |
| 마이그레이션 | 결정 필요 ([10장](#10-결정할-것)) | Flyway |
| Redis | `redis/go-redis/v9` | `StringRedisTemplate` |
| 마크다운 | `yuin/goldmark` (지시문 확장은 직접) | - |
| 비밀번호 해시 | `golang.org/x/crypto/bcrypt` | `PasswordEncoder` |
| 로그 | 표준 `log/slog` (JSON) | Slf4j |
| 테스트 | 표준 `testing` + 표 기반 테스트 | JUnit |

계층은 기존 원칙(zstack **principle-three-layer-flow**)을 그대로 따른다. handler는 요청 파싱과 응답만, service는 규칙, repository는 SQL만 맡는다. 포트는 8085, UI 개발 서버는 5177이다.

---

## 10. 결정할 것

1판 이후 결정된 것: 댓글은 비회원도 쓴다, 글 읽기는 전체 공개다, 원본 하나에서 뷰어용과 학습용 두 출력을 만든다.

| # | 항목 | 추천 | 다른 선택 |
|---|---|---|---|
| 1 | 마이그레이션 도구 | `pressly/goose`를 바이너리에 내장해 기동 시 실행 | Flyway 공식 이미지를 init 컨테이너로 |
| 2 | 비회원 댓글 즉시 공개 | 즉시 공개, 링크가 많거나 속도 제한에 걸리면 보류 | 모두 관리자 승인 후 공개 |
| 3 | 도메인 | `blog.zemnnni.com` | `zemnnni.com/blog` |
| 4 | 새 의존성 | Go: chi, pgx, go-redis, ulid, goose, goldmark, x/crypto. 웹: react-markdown, remark-gfm, remark-directive, rehype-highlight, mermaid | - |
| 5 | 이 PC에 Go 설치 | `winget install GoLang.Go` | - |

---

## 11. 진행 순서

아래 표는 처음 계획한 순서 그대로 둔 기록이다. 1·2단계의 `blog/posts` 파일 원본·동기화는 뒤에 걷어냈다(맨 위 바뀜 메모 참고).

| 단계 | 내용 | PR |
|---|---|---|
| 0 | 이 설계서 | 자동 머지 |
| 1 | `blog/posts/` 형식, lint 규칙, `myworld-blog-post` 스킬, 첫 글 4편 | 자동 머지 |
| 2 | Go 툴체인, `go-common`, `myworld-blog` 읽기 API·동기화·순수 md 변환, `verify.sh`에 `go vet`·`go test`·`gofmt` | 마이그레이션 SQL(`**/*.sql`)이 있어 owner 머지. SQL만 따로 떼면 나머지는 자동 머지 |
| 3 | `myworld-blog-ui-web` 목록·뷰어·컴포넌트 7개·목차·Mermaid | 자동 머지 |
| 4 | 댓글·대댓글(비회원 포함), 속도 제한, 탈퇴 처리, e2e 스모크 단계 | 새 SQL이 있으면 owner 머지 |
| 5 | 게이트웨이 라우트·공개 경로, k8s, DNS, 배포 | owner 머지, 배포는 사용자 확인 |

단계마다 배운 점이 있으면 8장 흐름대로 PR 코멘트 초안으로 남긴다.
