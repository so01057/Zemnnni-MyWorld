# 개발 블로그 서비스 설계서 (myworld-blog)

> [!NOTE]
> 작업하며 쓴 기술과 해결 방식을 글로 남기는 블로그다. myworld의 첫 Go 서비스로, Go 공통 모듈과 Go 서비스 규칙을 여기서 처음 만든다.
> 상태: 설계 (2026-12-08). 구현 전. 결정이 필요한 항목은 [9장](#9-결정할-것)에 모았다.

---

## 1. 목표와 범위

**하는 것**

- 마크다운 글을 읽기 좋게 보여준다. 표, 코드 하이라이트, Mermaid 흐름도, 목차를 지원한다.
- 카테고리, 태그, 시리즈로 글을 묶는다. 시리즈는 "Go 입문"처럼 순서대로 읽는 공부용 묶음이다.
- 댓글과 대댓글(한 단계)을 단다. 읽기는 누구나, 쓰기는 로그인한 사용자만 할 수 있다.
- 에이전트(Claude)가 작업을 마치거나 PR을 올릴 때 배운 점을 글로 남긴다([7장](#7-에이전트-글쓰기-흐름)).
- 원문 마크다운을 그대로 내려준다. 사람도 보기 편하고 LLM이 읽기도 좋다.

**하지 않는 것 (v1)**

- 좋아요, 조회수 통계, 검색 엔진, 이미지 업로드, 알림. 필요해지면 v2에서 다룬다.
- WYSIWYG 편집기. 웹에서 쓰는 글도 마크다운 입력창과 미리보기로 쓴다.

---

## 2. 전체 구조

```mermaid
flowchart LR
    subgraph repo[Git 저장소]
        md["blog/posts/**/*.md<br/>(frontmatter + 본문)"]
    end
    subgraph cluster[k3s myworld]
        ui["myworld-blog-ui-web<br/>React + 마크다운 뷰어"]
        gw["myworld-gateway<br/>Spring Cloud Gateway"]
        blog["myworld-blog<br/>Go 서비스 :8085"]
        auth["myworld-auth<br/>닉네임 조회"]
        redis[(Redis<br/>탈퇴 Stream)]
    end
    db[(PostgreSQL<br/>bl_* 테이블)]

    md -- "이미지 빌드 때 포함" --> blog
    blog -- "기동 시 동기화(upsert)" --> db
    ui -- "Bearer JWT (쓰기만)" --> gw
    gw -- "X-User-Id / X-User-Role" --> blog
    blog -- "댓글 작성자 닉네임" --> auth
    redis -- "user-withdrawn" --> blog
```

| 구성 | 역할 |
|---|---|
| `blog/posts/` | 글 원본. PR로 리뷰받고 git 이력이 남는다 |
| `myworld-blog` (Go) | 글 동기화, 글·카테고리·태그·시리즈·댓글 API |
| `apps/myworld-blog-ui-web` | 목록, 글 뷰어, 댓글 화면. 도메인 `blog.zemnnni.com` |
| `myworld-gateway` | 기존 그대로. JWT 검증 후 헤더 전달. 읽기 API는 공개 경로로 연다 |

---

## 3. 글은 어디에 두나

글의 원본은 **저장소의 마크다운 파일**이다. DB는 화면을 빠르게 보여주기 위한 사본이다.

| 방식 | 장점 | 단점 |
|---|---|---|
| **저장소 파일 (채택)** | 에이전트가 PR에 글을 함께 넣는다. 코드와 같이 리뷰한다. 운영 DB 권한이 필요 없다. LLM이 저장소만 읽어도 학습 자료가 된다 | 글을 고치려면 PR과 배포가 필요하다 |
| DB에만 저장 | 웹에서 바로 쓰고 고친다 | 에이전트가 운영 API 토큰을 가져야 한다. 백업과 이력 관리가 따로 필요하다 |

둘을 섞는다. 저장소 글은 `source = REPO`로 읽기 전용이고, 관리자가 웹에서 쓴 글은 `source = WEB`으로 DB에만 있다. 웹 글은 "마크다운 내려받기"로 저장소에 옮길 수 있다.

### 3.1 파일 형식

경로: `blog/posts/<YYYY>/<MM>/<slug>.md`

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

본문 (GFM 마크다운, ```mermaid 코드 블록 가능)
```

| 필드 | 필수 | 설명 |
|---|---|---|
| `title`, `slug`, `date`, `category` | 예 | `slug`는 전체에서 유일하다. 파일 이름과 같게 쓴다 |
| `tags` | 아니오 | 소문자 케밥 표기 |
| `series`, `seriesOrder` | 아니오 | 시리즈 글의 순서 |
| `summary` | 아니오 | 목록 카드와 미리보기에 쓴다. 없으면 본문 앞부분을 쓴다 |
| `pr` | 아니오 | 관련 PR 번호. 글 하단에 링크로 붙는다 |

lint 규칙(`blog-post-frontmatter`)이 필수 필드, `slug` 중복, 등록되지 않은 카테고리를 막는다.

### 3.2 동기화

```mermaid
sequenceDiagram
    autonumber
    participant Img as blog 이미지 (/app/posts)
    participant Svc as myworld-blog 기동
    participant DB as PostgreSQL
    Svc->>Img: posts/**/*.md 읽기
    Svc->>Svc: frontmatter 파싱, 본문 sha256
    Svc->>DB: slug 기준 upsert (해시가 같으면 건너뜀)
    Svc->>DB: 파일에서 사라진 REPO 글은 use_yn = 'N'
    Note over Svc,DB: 여러 번 돌아도 결과가 같다 (멱등)
```

글을 배포하는 방법은 blog 이미지를 다시 빌드해 롤아웃하는 것이다. 배포 자동화(`myworld-deploy`)가 바뀐 모듈만 빌드하므로 `blog/posts/`가 바뀌면 blog 이미지만 다시 만든다.

---

## 4. 데이터 모델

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
        text body_md
        char body_hash
        varchar category_code FK
        varchar series_code FK
        int series_order
        varchar source "REPO|WEB"
        int pr_number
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
        char author_user_id
        text body
        char deleted_yn
    }
```

- 카테고리와 시리즈는 코드 테이블이다(zstack **principle-codes-in-tables**). 처음 값은 마이그레이션으로 넣는다: `go-study`(Go 공부), `work-log`(작업 기록), `troubleshooting`(문제 해결), `architecture`(구조와 설계).
- 대댓글은 한 단계만 둔다. 대댓글에 답하면 같은 부모 아래에 붙고 본문 앞에 `@닉네임`을 넣는다.
- 답글이 달린 댓글을 지우면 행은 남기고 `deleted_yn = 'Y'`로 바꿔 "삭제된 댓글입니다"로 보여준다. 답글이 없으면 행을 지운다.
- 회원이 탈퇴하면 Redis Stream `myworld:events:user-withdrawn`을 받아 그 사람의 댓글을 같은 규칙으로 지운다.

---

## 5. API

모든 경로는 게이트웨이를 거친다. 응답은 기존 형식을 따른다. 성공은 `{ "success": true, "data": ... }`, 실패는 ProblemDetail(`code`, `traceId`)이다.

| 메서드 | 경로 | 권한 | 설명 |
|---|---|---|---|
| GET | `/api/v1/blog/posts?category=&tag=&series=&page=` | 공개 | 목록 (요약, 태그, 댓글 수) |
| GET | `/api/v1/blog/posts/{slug}` | 공개 | 본문(마크다운), 목차, 이전·다음 글, 같은 태그 글 |
| GET | `/api/v1/blog/posts/{slug}/raw` | 공개 | 원문 마크다운 (`text/markdown`) |
| GET | `/api/v1/blog/categories`, `/tags`, `/series` | 공개 | 묶음 목록과 글 수 |
| GET | `/api/v1/blog/llms.txt` | 공개 | 전체 글 목록과 원문 링크. LLM용 색인 |
| GET | `/api/v1/blog/posts/{slug}/comments` | 공개 | 댓글 트리 |
| POST | `/api/v1/blog/posts/{slug}/comments` | 로그인 | 댓글·대댓글 작성 (`parentId` 선택) |
| PUT, DELETE | `/api/v1/blog/comments/{id}` | 작성자 | 수정, 삭제 |
| POST, PUT, DELETE | `/api/v1/blog/posts` | 관리자 | 웹 글(`WEB`) 쓰기. `REPO` 글은 거부 |

게이트웨이 변경: 라우트 `/api/v1/blog/**` 추가, `JwtAuthorizationFilter` 공개 경로에 `GET /api/v1/blog/**` 추가. 둘 다 CODEOWNERS 경로라 owner가 머지한다.

---

## 6. 화면

| 화면 | 내용 |
|---|---|
| 목록 | 카드형 글 목록. 왼쪽(모바일은 위)에 카테고리, 태그 구름, 시리즈 |
| 글 | 본문, 오른쪽 목차(스크롤 따라 강조), 시리즈 이전·다음, 관련 글, 원문 보기 버튼, 댓글 |
| 시리즈 | 순서가 있는 목차. 읽은 글 표시(브라우저 저장소) |
| 관리 | 관리자만. 마크다운 입력창 + 실시간 미리보기 |

마크다운 뷰어 구성:

- `react-markdown` + `remark-gfm`: 표, 체크리스트, 각주
- `rehype-highlight`: 코드 하이라이트 (Go, Java, YAML, Bash)
- `mermaid`: ```` ```mermaid ```` 블록을 흐름도로 그림. 다크 모드 테마 연동
- 제목에 앵커를 달고 목차를 만든다

공통 헤더(`AppHeader`), 다크 모드, 강조 색, 로그인 세션(`useAuthSession`)은 `@myworld/ui-common`에서 가져온다. 로그인하지 않아도 읽을 수 있어야 하므로, 로그인 확인은 댓글을 쓸 때만 한다.

---

## 7. 에이전트 글쓰기 흐름

Go가 처음이라 조사하며 배운 것과 대화에서 설명한 내용을 흩어지지 않게 남긴다.

```mermaid
flowchart TD
    a[작업 중 조사, 사용자에게 설명] --> b{작업 마무리 또는 PR?}
    b -- 아니오 --> a
    b -- 예 --> c[배운 점과 결정을 추린다]
    c --> d["blog/posts/YYYY/MM/slug.md 작성<br/>(카테고리, 태그, 시리즈, PR 번호)"]
    d --> e[같은 PR에 포함, verify가 frontmatter 검사]
    e --> f[머지 후 blog 이미지 배포 때 게시]
```

- **언제**: PR을 열 때, 또는 긴 작업을 마칠 때. 짧은 수정에는 쓰지 않는다.
- **무엇을**: 무엇을 왜 했는지, 막힌 곳과 푼 방법, 처음 쓴 Go 문법과 Java와의 차이, 흐름도 하나 이상.
- **분량**: 한 글에 한 주제. 화면 두세 장 분량.
- **규칙 위치**: 프로젝트 스킬 `myworld-blog-post`(템플릿과 체크리스트)와 `CLAUDE.md` 규칙 표 한 줄. 블로그 서비스가 생기기 전까지는 글을 `blog/posts/`에 쌓기만 한다.
- **첫 글 후보** (이미 대화에서 정리한 내용):
  1. 게이트웨이는 Spring, 서비스는 Go: 헤더 기반 인증 흐름
  2. JWT 보안 점검: 브라우저 토큰, refresh 회전, 남은 위험
  3. 백엔드 Go 전환 검토: 무엇을 얻고 무엇을 잃나
  4. 운영 서버 이전: WSL k3s에서 우분투 서버로

---

## 8. Go 서비스 구성

블로그가 myworld의 첫 Go 서비스라서 여기서 만든 것을 이후 portfolio 등 전환에 그대로 쓴다.

```text
go.work
go-common/                  공통 모듈 (모든 Go 서비스)
  authheader/               X-User-Id, X-User-Role → context, 권한 미들웨어
  response/                 ApiResponse, ProblemDetail, 에러 코드
  trace/                    X-Trace-Id, slog 핸들러
  health/                   /health
  withdrawal/               Redis Stream consumer group
  ids/                      ULID, Y/N
myworld-blog/
  cmd/server/main.go
  internal/post/            handler.go, service.go, repository.go
  internal/comment/
  internal/catalog/         카테고리, 태그, 시리즈
  internal/sync/            blog/posts → DB 동기화
  migrations/               V1__init.sql ...
  Dockerfile
blog/posts/                 글 원본
apps/myworld-blog-ui-web/
```

| 항목 | 선택 | Spring에서 대응하는 것 |
|---|---|---|
| 라우터 | `go-chi/chi/v5` | `@RestController`, `@RequestMapping` |
| DB | `jackc/pgx/v5` + SQL 직접 작성 | JPA Repository |
| 마이그레이션 | 결정 필요 ([9장](#9-결정할-것)) | Flyway |
| Redis | `redis/go-redis/v9` | `StringRedisTemplate` |
| 마크다운 frontmatter | `adrg/frontmatter` 또는 `yaml.v3` | - |
| 로그 | 표준 `log/slog` (JSON) | Slf4j |
| 테스트 | 표준 `testing` + 표 기반 테스트 | JUnit |

계층은 기존 원칙(zstack **principle-three-layer-flow**)을 그대로 따른다. handler는 요청 파싱과 응답만, service는 규칙, repository는 SQL만 맡는다.

포트는 8085, UI 개발 서버는 5177이다.

---

## 9. 결정할 것

| # | 항목 | 추천 | 다른 선택 |
|---|---|---|---|
| 1 | 마이그레이션 도구 | `pressly/goose` 를 바이너리에 내장해 기동 시 실행. init 컨테이너가 필요 없다 | Flyway 공식 이미지를 init 컨테이너로. 기존 서비스와 도구가 같다 |
| 2 | 웹 글쓰기(관리자) | v1에 넣는다. Go CRUD 연습으로 좋다 | 저장소 글만 두고 v2로 미룸 |
| 3 | 댓글 작성 권한 | myworld 로그인 사용자 누구나 | 서비스 회원(가입 절차)만 |
| 4 | 도메인 | `blog.zemnnni.com` | `zemnnni.com/blog` |
| 5 | 공개 범위 | 글 읽기 전체 공개 | 로그인 사용자만 |
| 6 | 새 의존성 | Go: chi, pgx, go-redis, ulid, goose, frontmatter. 웹: react-markdown, remark-gfm, rehype-highlight, mermaid | - |
| 7 | 이 PC에 Go 설치 | `winget install GoLang.Go` | - |

---

## 10. 진행 순서

| 단계 | 내용 | PR |
|---|---|---|
| 0 | 이 설계서 | 자동 머지 |
| 1 | `blog/posts/` 형식, lint 규칙, `myworld-blog-post` 스킬, 첫 글 4편 | `.claude/skills`, `CLAUDE.md`는 자동 머지, lint는 project-rules |
| 2 | Go 툴체인, `go-common`, `myworld-blog` 읽기 API와 동기화, `verify.sh`에 `go vet`·`go test`·`gofmt` | 마이그레이션 SQL(`**/*.sql`)이 있어 owner 머지. SQL만 따로 떼면 나머지는 자동 머지 |
| 3 | `myworld-blog-ui-web` 목록·뷰어·목차·Mermaid | 자동 머지 |
| 4 | 댓글·대댓글, 탈퇴 처리, e2e 스모크 단계 | 새 SQL이 있으면 owner 머지 |
| 5 | 게이트웨이 라우트·공개 경로, k8s, DNS, 배포 | owner 머지, 배포는 사용자 확인 |

단계마다 배운 점을 7장 흐름대로 글로 남긴다.
