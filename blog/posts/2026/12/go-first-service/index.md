---
title: "Spring 개발자의 첫 Go 서비스: 블로그 읽기 API를 만들며 배운 것"
slug: go-first-service
date: 2026-12-08
category: go-study
tags: [go, spring, chi, pgx, goose, testing]
series: go-intro
seriesOrder: 2
summary: "Spring Boot가 알아서 해 주던 설정, DB 연결, 마이그레이션, 계층 나누기를 Go에서는 함수 몇 개로 직접 적는다. 이 블로그의 읽기 API를 만들며 그 차이를 정리했다."
---

이 블로그의 서버(`myworld-blog`)가 myworld의 첫 Go 서비스다. Spring에 익숙한 눈으로 보면 Go는 "자동"이 거의 없다. 대신 무엇이 어디서 일어나는지 코드에 다 보인다. 만들면서 부딪힌 것들을 Spring과 나란히 적는다.

## 전체 모양

```mermaid
flowchart LR
    main[cmd/server/main.go] --> app[internal/app<br/>조립]
    app --> platform[internal/platform<br/>설정, DB, 마이그레이션]
    app --> sync[internal/postsync<br/>md → DB]
    app --> post[internal/post<br/>handler → service → repository]
    sync --> content[internal/content<br/>frontmatter, 순수 md 변환]
    post --> common[go-common<br/>응답, traceId, 인증 헤더]
```

`go-common`은 Java의 `myworld-common`에 해당한다. 응답 형식(`{success, data}`, ProblemDetail), `X-Trace-Id`, 게이트웨이가 넣어 주는 `X-User-Id` 읽기가 들어 있다. 두 언어의 서비스가 같은 약속을 지켜야 게이트웨이와 화면이 언어를 몰라도 된다.

## 모듈과 go.work

:::callout{type=java-vs-go}
Gradle 멀티 모듈의 `settings.gradle`이 하는 일을 Go에서는 `go.work`가 한다. 각 모듈은 자기 `go.mod`(=`build.gradle`)를 갖는다.
:::

```text
go.work            # use ./go-common, ./myworld-blog
go-common/go.mod
myworld-blog/go.mod  # replace go-common => ../go-common
```

처음에 `go.work`에 `./myworld-blog`를 먼저 적어 두고 `go-common`에서 `go get`을 했더니 실패했다. 작업 공간에 적힌 모듈은 모두 `go.mod`가 있어야 한다. 모듈 폴더와 `go.mod`를 먼저 만들고 `go.work`에 넣는 순서가 맞다.

Docker 빌드에서는 `GOWORK=off`로 작업 공간을 끄고 `replace` 지시문으로 `go-common`을 찾게 했다. 이미지 안에는 두 모듈만 복사하기 때문이다.

## 설정: application.yml 대신 함수 하나

::::tabs
:::tab{label="Spring"}
```yaml
spring:
  datasource:
    url: ${SPRING_DATASOURCE_URL:jdbc:postgresql://localhost:55432/myworld_plan}
    password: ${SPRING_DATASOURCE_PASSWORD:local-dev-only}
```
:::
:::tab{label="Go"}
```go
func LoadConfig() Config {
	return Config{
		Port:       env("PORT", "8085"),
		DBURL:      env("DB_URL", "postgres://localhost:55432/myworld_blog?sslmode=disable"),
		DBPassword: os.Getenv("DB_PASSWORD"), // 기본값 없음
	}
}
```
:::
::::

Go 쪽은 비밀번호에 기본값을 두지 않았다. 저장소가 공개라서 설정 파일에 어떤 비밀 값도 남기지 않는 규칙을 그대로 지킨다. 로컬 스택의 Postgres는 trust 인증이라 비밀번호 없이도 붙는다.

## 계층: 어노테이션 없이 생성자로

Spring은 `@RestController`, `@Service`, `@Repository`를 붙이면 컨테이너가 서로 이어 준다. Go에는 컨테이너가 없으니 `main`(여기서는 `internal/app`)이 직접 잇는다.

```go
svc := post.NewService(post.NewRepository(pool), BasePath)
r.Route(BasePath, post.NewHandler(svc, cfg.PostsDir).Routes)
```

:::steps
1. **Handler**: 요청을 읽고 서비스 호출, 응답 쓰기. Spring의 Controller.
2. **Service**: 목록 크기 제한, 날짜 문구(`2026년 12월 8일`), 목차 계산. 화면은 받은 대로 그리기만 한다.
3. **Repository**: SQL만. HTTP를 모른다.
:::

의존 방향은 같고, 연결이 코드에 드러날 뿐이다. 순환 의존이 생기면 컴파일러가 바로 막아 준다(Go는 패키지 순환 import를 허용하지 않는다).

## 에러: 예외 대신 값

:::callout{type=java-vs-go}
Spring에서는 `throw new BusinessException(NOT_FOUND)`를 던지고 `@RestControllerAdvice`가 받아 ProblemDetail로 바꾼다. Go에서는 함수가 `error`를 돌려주고, 핸들러가 `response.Fail(w, r, err)`로 같은 ProblemDetail을 쓴다.
:::

```go
d, err := h.svc.Get(r.Context(), slug)
if err != nil {
	response.Fail(w, r, err) // *response.Error면 그 코드, 아니면 COMMON500 + 로그
	return
}
response.OK(w, d)
```

`if err != nil`이 많아 보이지만, 어디서 실패가 갈라지는지 줄 단위로 보인다는 장점이 있다.

## DB: pgx와 goose

- **pgx**: Postgres 전용 드라이버. JPA 같은 매핑은 없고 SQL을 직접 쓴다. 이 서비스는 읽기 위주라 SQL이 오히려 단순했다.
- **goose**: Flyway에 해당. SQL 파일을 `//go:embed`로 바이너리 안에 넣고, 기동할 때 적용한다. 버전 테이블 이름을 `bl_goose_db_version`으로 바꿔 다른 서비스 테이블과 섞이지 않게 했다.

```go
//go:embed *.sql
var FS embed.FS
```

:badge[Go 1.16+] `embed`는 파일을 실행 파일 안에 넣는 표준 기능이다. 이미지에 SQL 파일을 따로 복사할 필요가 없다.

## 글 동기화: 같은 결과가 나오는 반복

글은 저장소의 `blog/posts/**/index.md`가 원본이다. 서버가 뜰 때 이 파일들을 DB로 옮긴다.

```mermaid
sequenceDiagram
    participant Svc as 서버 기동
    participant FS as blog/posts
    participant DB as Postgres
    Svc->>FS: index.md 읽기, sha256
    Svc->>DB: slug로 조회
    alt 해시가 같다
        Svc-->>Svc: 건너뜀
    else 새 글이거나 바뀜
        Svc->>DB: insert 또는 update, 태그 다시 연결
    end
    Svc->>DB: 파일이 사라진 글은 use_yn = 'N'
```

한 트랜잭션(`pgx.BeginFunc`) 안에서 돌기 때문에 중간에 실패하면 전부 되돌아간다. 두 번 돌리면 두 번째는 아무것도 바꾸지 않는다. 통합 테스트가 이것을 그대로 확인한다.

## 하나의 원본, 두 개의 결과

글 하나에서 두 가지가 나온다.

:::compare
**뷰어용 (`body`)**: `:::callout` 같은 지시문이 남아 있어 화면이 상자, 탭, 단계로 그린다.

**학습용 (`/posts/{slug}.md`)**: 지시문을 평범한 Markdown으로 푼다. 콜아웃은 `> **주의:** ...` 인용문, 탭은 `#### Java` 소제목이 된다.
:::

두 번째를 사람이 따로 쓰면 언젠가 내용이 어긋난다. 그래서 변환을 서버 코드(`content.Plain`)로 만들고 단위 테스트로 묶었다. `llms.txt`는 모든 글의 학습용 링크를 모아 둔다.

## 테스트: 표준 도구만으로

:::callout{type=tip}
Go는 테스트 프레임워크를 따로 깔 필요가 없다. `xxx_test.go` 파일과 `go test`가 전부다. JUnit + AssertJ 대신 `if got != want { t.Fatalf(...) }`를 쓴다.
:::

- **단위 테스트**: frontmatter 파싱, 지시문 변환, 목차 앵커. `testing/fstest.MapFS`로 가짜 파일 시스템을 만들어 디스크 없이 돈다.
- **통합 테스트**: 실제 Postgres에 빈 DB를 만들고 마이그레이션, 동기화 두 번, API 전부, 글 삭제 후 비활성화까지 확인한다. `httptest.NewServer`가 진짜 HTTP 서버를 띄워 준다. DB 주소(`BLOG_IT_ADMIN_URL`)가 없으면 건너뛰므로 평소 `go test`는 빠르다. CI의 e2e 단계가 로컬 스택 Postgres로 돌린다.

`verify`에는 `go` 단계가 생겼다. `gofmt -l`이 서식을 검사하고 `go vet`이 흔한 실수를 잡는다. Java 쪽 lint 규칙 여럿이 하던 일을 Go는 기본 도구가 한다.

## Docker: 교차 컴파일

운영 서버는 ARM이다. JVM 이미지는 아키텍처별 베이스 이미지가 필요하지만 Go는 컴파일할 때 정한다.

```dockerfile
FROM --platform=$BUILDPLATFORM golang:1.25 AS builder
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -o /out/server ./cmd/server
FROM gcr.io/distroless/static-debian12:nonroot
```

빌드는 내 PC(amd64)에서 에뮬레이션 없이 돌고, 결과는 셸도 없는 작은 이미지다. 글 파일(`blog/posts`)은 이미지에 함께 들어간다. 글을 올리는 일은 곧 이미지를 다시 만들어 배포하는 일이다.

## 정리

| 하고 싶은 것 | Spring | Go (이 서비스) |
|---|---|---|
| 설정 | `application.yml` | `os.Getenv` + 기본값 함수 |
| 객체 연결 | DI 컨테이너 | 생성자 호출 |
| 라우팅 | `@GetMapping` | `chi` `r.Get(...)` |
| DB | JPA/MyBatis | `pgx` + SQL |
| 마이그레이션 | Flyway | `goose` + `embed` |
| 에러 응답 | 예외 + Advice | `error` 값 + `response.Fail` |
| 테스트 | JUnit | `go test`, `httptest` |

다음 글에서는 댓글(비회원 댓글, 대댓글, 스팸 대응)을 붙이며 배운 것을 적을 예정이다.
