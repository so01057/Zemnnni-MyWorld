# yuunnmy

어느 봇이든 yuunnmy 서비스를 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 이 서비스는

- 블로그 주인 한 사람을 위한 기능을 모아 두는 Go 서비스다. 기능마다 `internal/<기능>/` 아래 하위 패키지로 두고, API는 `/api/v1/yuunnmy/<기능>/...`, 테이블은 `yu_<기능>_...`로 나란히 붙인다. 공통 뼈대는 `internal/app`(라우터·의존성 조립)과 `internal/platform`(설정·DB·마이그레이션)이다.
- 서비스: `myworld-yuunnmy/` (Go, 마이그레이션은 `myworld-yuunnmy/migrations/`, embed + goose, 버전 테이블 `yu_goose_db_version`)
- 포트 `8086`, DB `myworld_yuunnmy`(사용자 `myworld_yuunnmy`). blog(8085, `myworld_blog`) 다음 빈 값이다.
- 테이블 접두: `yu_` + 기능 (`yu_review_*`)
- 화면은 아직 없다. 게이트웨이 라우트·k8s·`go.work`·`scripts/verify.sh`·`scripts/dev-stack.sh` 등록은 아직 없다(T-40b, 뒤 PR). 그래서 지금은 모듈 안에서 직접 검사한다.

```bash
cd myworld-yuunnmy
test -z "$(gofmt -l .)" && GOWORK=off go vet ./... && GOWORK=off go test ./...
YUUNNMY_IT_ADMIN_URL="postgres://postgres@127.0.0.1:55432/postgres?sslmode=disable" GOWORK=off go test -count=1 -run TestIntegration ./internal/app/
```

`go.work`에 아직 없어서 `GOWORK=off`가 필요하다. T-40b에서 등록하면 빼도 된다.

## 기능 목록

| 기능 | 패키지 | API | 테이블 |
|---|---|---|---|
| 블로그 리뷰 (T-40) | `internal/review/` | `/api/v1/yuunnmy/review/admin/*` | `yu_review_post`, `yu_review_collect_run` |

## 블로그 리뷰

협찬 음식점 리뷰 초안을 블로그 주인의 말투로 쓰기 위한 기능이다. 이번 단계(T-40a)는 기존 글 수집과 말투 수치 집계까지다.

- `internal/review/collect`: 네이버 블로그 공개 글을 브라우저 없이 HTTP로 읽는다. 목록은 `PostTitleListAsync.naver`(JSON인데 `\'` 이스케이프가 섞여 있어 `'`로 바꾼 뒤 파싱, 제목은 URL 인코딩), 본문은 `PostView.naver`를 goquery로 파싱한다. 스마트에디터 ONE은 `.se-main-container`의 자식 `.se-component`를 순서대로 블록으로 만들고, 구에디터는 `#postViewArea` 텍스트를 `legacy` 블록 하나로 만든다. 둘 다 없으면(비공개·이웃공개) 건너뛴다. 사진 파일은 받지 않고 주소(`data-lazy-src` 우선)만 저장한다.
- 블록 종류: `text`(문단별 글·정렬·글자크기·굵게·글자색·형광), `image`, `imageGroup`, `imageStrip`, `quotation`, `heading`, `divider`, `place`, `sticker`, `link`, `video`, `legacy`, `other`(class와 글 300자).
- 예절: 글 요청 사이 1.5초 + 0~1초 무작위, 목록 페이지 사이 0.8초. 글 요청 간격은 설정으로도 1초 아래로 못 내린다. User-Agent는 일반 브라우저 문자열. 이미 저장된 logNo는 다시 받지 않으므로 끊긴 수집은 다시 돌리면 이어받는다. 목록은 새 logNo가 없는 페이지가 오거나 `totalCount`만큼 봤으면 멈춘다.
- `internal/review/analyze`: 순수 함수. 종결어미(문장 끝 2·3글자 상위 N), 이모지(글당·문단당·많이 쓴 것), 문단 길이 분포, 사진 사이 글 줄 수, 정렬·굵게·글자색·형광 비율, 글자 크기, 블록 순서(첫 블록 종류, 사진 블록 비율, 글당 사진 수)를 전체와 월별(KST)로 낸다. `emojiShift`는 문단당 이모지가 가장 크게 바뀐 달(앞 달들과 뒤 달들의 차가 가장 큰 경계)로, Gemini를 쓰기 시작한 때를 짐작하는 데 쓴다.
- `internal/review/admin`: 관리자 API(handler·service·repository).

### 테이블

| 테이블 | 내용 |
|---|---|
| `yu_review_post` | 수집한 글. `post_id` ULID, `log_no` 고유, `title`, `published_at`(KST 벽시계 TIMESTAMP), `category_no`, `editor`(`SMARTEDITOR_ONE`/`LEGACY`), `blocks` JSONB, `image_count`, `source`(`ORIGINAL`/`GEMINI`/`PIPELINE`/`UNKNOWN`, 기본 `UNKNOWN`), `edit_ratio`(0~1, 다음 단계가 채움), `collected_at`, 기본 컬럼 |
| `yu_review_collect_run` | 수집 실행. `run_id` ULID, `started_at`, `finished_at`, `status`(`RUNNING`/`DONE`/`FAILED`), `limit_count`, `new_count`, `skipped_count`, `failed_count`, `error_message`, 기본 컬럼. `RUNNING`은 부분 고유 인덱스로 한 줄만 허용한다 |

`editor`·`source`·`status`는 이 서비스만 읽는 짧은 고정 목록이라 코드 테이블 대신 CHECK 제약으로 둔다. 관리 화면에서 늘리거나 고칠 목록이 되면 코드 테이블로 옮긴다. 서버가 멈춰 `RUNNING`으로 남은 실행은 다음 시작 때 `FAILED`로 닫는다.

다음 마이그레이션 번호는 `00002`다.

### 환경변수

| 이름 | 기본값 | 설명 |
|---|---|---|
| `PORT` | `8086` | |
| `DB_URL` | `postgres://localhost:55432/myworld_yuunnmy?sslmode=disable` | |
| `DB_USERNAME` | `myworld_yuunnmy` | |
| `DB_PASSWORD` | (없음) | 비밀. 기본값을 두지 않는다 |
| `YUUNNMY_NAVER_BLOG_ID` | (없음) | 수집할 블로그 아이디. 비어 있으면 수집 API가 400 `REVIEW001` |
| `YUUNNMY_NAVER_BASE_URL` | `https://blog.naver.com` | 테스트·로컬 확인에서는 가짜 서버를 가리킨다 |
| `YUUNNMY_NAVER_REQUEST_DELAY_MS` | `1500` | 글 요청 사이 기본 대기. 1000 아래는 1000으로 올린다 |
| `YUUNNMY_NAVER_REQUEST_JITTER_MS` | `1000` | 위에 더하는 무작위 대기의 최댓값 |
| `YUUNNMY_NAVER_PAGE_DELAY_MS` | `800` | 목록 페이지 사이 대기 |
| `YUUNNMY_IT_ADMIN_URL` | (없음) | 통합 테스트용 Postgres 관리자 연결. 없으면 `TestIntegration`은 건너뛴다 |

### 관리자 API

모두 `ADMIN` 역할이 필요하다(go-common `authheader.RequireAdmin`, blog 관리자 API와 같은 방식). 로그인 안 했으면 401, 관리자가 아니면 403. 응답은 go-common `response` 모양이다.

| 메서드·경로 | 하는 일 |
|---|---|
| `POST /api/v1/yuunnmy/review/admin/collect` | 수집을 백그라운드로 한 번 돌린다. 본문 `{"limit": n}` 또는 `?limit=n`(선택, 0~10000, 0은 전부). 201과 `RUNNING` 실행. 이미 돌고 있으면 409 `REVIEW002`, 블로그 아이디가 없으면 400 `REVIEW001` |
| `GET /api/v1/yuunnmy/review/admin/collect-runs` | 최근 실행 50개, 최신 순. 도는 중에도 글마다 수가 갱신된다 |
| `GET /api/v1/yuunnmy/review/admin/posts?page=&size=` | 수집한 글 목록(제목·날짜·편집기·블록 수·사진 수·source), 날짜 최신 순, page는 0부터 |
| `GET /api/v1/yuunnmy/review/admin/posts/{logNo}` | 글 하나와 블록 전체. 없으면 404 `REVIEW003` |
| `PATCH /api/v1/yuunnmy/review/admin/posts/{logNo}` | `{"source": "GEMINI"}`처럼 source만 바꾼다 |
| `GET /api/v1/yuunnmy/review/admin/stats?from=&to=&source=` | 말투 수치. `from`·`to`는 `yyyy-MM-dd`(KST, 둘 다 포함), `source`는 선택. 전체·월별·`emojiShift` |

## 공개 저장소 규칙

이 저장소는 공개다. 블로그 아이디, 블로그 주인이 누구인지, 실제 글 제목·본문·사진, 수집 결과를 코드·테스트 fixture·문서·PR 본문·커밋·로그 예시·블로그 초안 어디에도 넣지 않는다.

- 블로그 아이디는 `YUUNNMY_NAVER_BLOG_ID` 환경변수(운영에서는 k8s Secret)로만 받는다.
- 테스트 fixture(`internal/review/collect/testdata/`)는 같은 HTML 구조를 흉내 낸 지어낸 글이다. 테스트는 `httptest` 가짜 서버만 부르고 실제 네이버로 요청하지 않는다.
- 수집 결과를 확인할 때는 운영 DB에서 보고, 저장소나 PR에 옮기지 않는다.

## 열린 과제

- 스타일 가이드: `stats` 수치와 대표 문단을 모아 말투 가이드를 만든다.
- 초안: Claude API로 협찬 리뷰 초안을 쓴다(주인 결정 2026-12-16). 수정 비율(`edit_ratio`)을 채운다.
- 사진 파일 받기(지금은 주소만 저장).
- 데스크톱 앱, 웹 관리 화면.
- 배포: `go.work`·`CLAUDE.md` 접두 표·`scripts/verify.sh` e2e 통합 테스트·`scripts/dev-stack.sh` 등록(T-40b), 게이트웨이 라우트·k8s(뒤 Sensitive PR).
