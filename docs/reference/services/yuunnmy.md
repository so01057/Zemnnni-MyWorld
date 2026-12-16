# yuunnmy

어느 봇이든 yuunnmy 서비스를 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 이 서비스는

- 블로그 주인 한 사람을 위한 기능을 모아 두는 Go 서비스다. 기능마다 `internal/<기능>/` 아래 하위 패키지로 두고, API는 `/api/v1/yuunnmy/<기능>/...`, 테이블은 `yu_<기능>_...`로 나란히 붙인다. 공통 뼈대는 `internal/app`(라우터·의존성 조립)과 `internal/platform`(설정·DB·마이그레이션)이다.
- 서비스: `myworld-yuunnmy/` (Go, 마이그레이션은 `myworld-yuunnmy/migrations/`, embed + goose, 버전 테이블 `yu_goose_db_version`)
- 포트 `8086`, DB `myworld_yuunnmy`(사용자 `myworld_yuunnmy`). blog(8085, `myworld_blog`) 다음 빈 값이다.
- 테이블 접두: `yu_` + 기능 (`yu_review_*`)
- 화면은 아직 없다. `go.work`·`scripts/verify.sh`(go 단계, e2e 통합 테스트)·`scripts/dev-stack.sh`(`up` 기본 대상, 포트 8086) 등록은 T-40b에서 했다. 게이트웨이 라우트·k8s는 아직 없다(뒤 Sensitive PR).
- 로컬 스택은 `YUUNNMY_NAVER_BLOG_ID`를 비워서 띄운다. 로컬에서 실제 네이버를 부르지 않는다.
- 로컬 스택은 실제 Claude도 부르지 않는다. `YUUNNMY_ANTHROPIC_API_KEY`·`CLAUDE_CODE_OAUTH_TOKEN`·`ANTHROPIC_API_KEY`를 비우고 `YUUNNMY_LLM_MODE=api`로 띄워 생성 요청은 503 `LLM002`가 된다. 가짜 서버는 셸의 `YUUNNMY_ANTHROPIC_BASE_URL`로 가리키고, 실제 Claude가 꼭 필요할 때만 `MYWORLD_ALLOW_REAL_LLM=1`로 셸 값을 그대로 넘긴다.

```bash
npm run verify                     # go 단계에서 gofmt·vet·test
cd myworld-yuunnmy
YUUNNMY_IT_ADMIN_URL="postgres://postgres@127.0.0.1:55432/postgres?sslmode=disable" go test -count=1 -run TestIntegration ./internal/app/
```

## 기능 목록

| 기능 | 패키지 | API | 테이블 |
|---|---|---|---|
| 블로그 리뷰 (T-40) | `internal/review/` | `/api/v1/yuunnmy/review/admin/*` | `yu_review_post`, `yu_review_collect_run`, `yu_review_style_guide`, `yu_review_style_guide_run` |
| Claude 호출 층 (공통) | `internal/llm/` | `/api/v1/yuunnmy/llm/admin/*` | `yu_llm_call` |

## Claude 호출 층 (`internal/llm`)

서비스 안에서 Claude를 부르는 곳은 여기 하나다. 기능은 `llm.Client.Generate(ctx, Request{Feature, System, Prompt, Model, MaxTokens})`만 부르고 `Result{Text, Backend, Model, InputTokens, OutputTokens}`를 받는다. `Model`을 비우면 기본 모델, `MaxTokens`를 비우면 16000이다. 다음 기능(초안 작가 등)도 이 층을 쓴다.

- API 백엔드: Messages API(`POST {YUUNNMY_ANTHROPIC_BASE_URL}/v1/messages`)를 `net/http`로 직접 부른다. 요청 모양이 하나(system + user 한 개, 글 답)라 SDK 의존성을 더하지 않았다. 헤더 `x-api-key`, `anthropic-version: 2026-10-21`, `anthropic-beta: server-side-fallback-2026-07-01` + 본문 `"fallbacks": "default"`(안전 분류기가 거절하면 API가 같은 호출 안에서 대체 모델로 다시 돌린다). 답의 `text` 블록만 모으고, `stop_reason`이 `refusal`이나 `max_tokens`면 실패로 본다. 한 요청 시간 제한 10분.
- CLI 백엔드: `claude -p --output-format json --tools "" --strict-mcp-config --disable-slash-commands --permission-mode dontAsk --permission-prompts none --no-session-persistence --model <모델> [--system-prompt <system>]`를 exec로 돌린다. 프롬프트는 stdin으로만 넘긴다. 호출마다 빈 임시 폴더를 만들어 작업 폴더이자 `HOME`으로 주고 끝나면 지운다(CLAUDE.md·설정·플러그인·메모리를 읽지 않게). 프로세스 환경은 `PATH`·`HOME`·`DISABLE_AUTOUPDATER=1`·`CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`·`CLAUDE_CODE_OAUTH_TOKEN`만 넘기고 서비스의 다른 환경변수(API 키 포함)는 물려주지 않는다. 시간 제한 5분, 한 번에 하나만 돈다(다음 호출은 기다린다). 플래그는 claude 2.1.347의 `claude --help`로 확인했다. CLI 버전을 올리면 다시 확인한다.
- 모드 `YUUNNMY_LLM_MODE`: `api`(API만, 키가 없으면 503 `LLM002`), `cli`(CLI만), `api-then-cli`(기본). `api-then-cli`는 API 키가 없으면 바로 CLI로 보내고, API가 아래로 거절했을 때만 같은 요청을 CLI로 다시 보낸다.
  - 429 `rate_limit_error`(월 지출 한도 `enforced_spend_limit_reached` 포함)
  - 402 `billing_error`
  - 400 `invalid_request_error` 중 메시지에 `credit balance`가 든 것(선불 잔액 부족은 따로 오류 코드가 없어 메시지로만 알 수 있다)
  - 그 밖(잘못된 요청, 인증, 529 과부하, 5xx)은 대체하지 않고 실패한다. 같은 요청을 두 번 쓰는 일을 막기 위해서다.
- 하루 호출 제한 `YUUNNMY_LLM_DAILY_LIMIT`(기본 50, 0이면 호출하지 않음): 한국 시간 날짜 기준, API·CLI 합산, 실패한 호출도 센다. API가 거절해 CLI로 다시 보내면 두 번으로 센다. 넘으면 429 `LLM001`. 세기와 기록 추가는 advisory lock을 건 한 트랜잭션이라 동시에 마지막 한 번을 둘이 가져가지 못한다.
- 기록 `yu_llm_call`: 호출 하나(백엔드 시도 하나)에 한 줄. 프롬프트·답 본문은 저장하지 않는다. API 키와 CLI 토큰 값은 오류 메시지에서 `***`로 바꾼 뒤 저장·로그·반환한다. 서버가 멈춰 `RUNNING`으로 남은 호출은 다음 시작 때 `FAILED`로 닫는다.
- `GET /api/v1/yuunnmy/llm/admin/usage`(ADMIN): 오늘 날짜, 모드, 한도·사용·남은 수, 백엔드별(`API`·`CLI`) 호출·실패·토큰 합, 전체 토큰 합, 모델 두 개, 키·토큰이 설정됐는지(값은 내보내지 않는다).

## 블로그 리뷰

협찬 음식점 리뷰 초안을 블로그 주인의 말투로 쓰기 위한 기능이다. T-40a는 기존 글 수집과 말투 수치 집계, T-40c는 그 둘로 말투 가이드 초안을 만드는 데까지다.

- `internal/review/collect`: 네이버 블로그 공개 글을 브라우저 없이 HTTP로 읽는다. 목록은 `PostTitleListAsync.naver`(JSON인데 `\'` 이스케이프가 섞여 있어 `'`로 바꾼 뒤 파싱, 제목은 URL 인코딩), 본문은 `PostView.naver`를 goquery로 파싱한다. 스마트에디터 ONE은 `.se-main-container`의 자식 `.se-component`를 순서대로 블록으로 만들고, 구에디터는 `#postViewArea` 텍스트를 `legacy` 블록 하나로 만든다. 둘 다 없으면(비공개·이웃공개) 건너뛴다. 사진 파일은 받지 않고 주소(`data-lazy-src` 우선)만 저장한다.
- 블록 종류: `text`(문단별 글·정렬·글자크기·굵게·글자색·형광), `image`, `imageGroup`, `imageStrip`, `quotation`, `heading`, `divider`, `place`, `sticker`, `link`, `video`, `legacy`, `other`(class와 글 300자).
- 예절: 글 요청 사이 1.5초 + 0~1초 무작위, 목록 페이지 사이 0.8초. 글 요청 간격은 설정으로도 1초 아래로 못 내린다. User-Agent는 일반 브라우저 문자열. 이미 저장된 logNo는 다시 받지 않으므로 끊긴 수집은 다시 돌리면 이어받는다. 목록은 새 logNo가 없는 페이지가 오거나 `totalCount`만큼 봤으면 멈춘다.
- `internal/review/analyze`: 순수 함수. 종결어미(문장 끝 2·3글자 상위 N), 이모지(글당·문단당·많이 쓴 것), 문단 길이 분포, 사진 사이 글 줄 수, 정렬·굵게·글자색·형광 비율, 글자 크기, 블록 순서(첫 블록 종류, 사진 블록 비율, 글당 사진 수)를 전체와 월별(KST)로 낸다. `emojiShift`는 문단당 이모지가 가장 크게 바뀐 달(앞 달들과 뒤 달들의 차가 가장 큰 경계)로, Gemini를 쓰기 시작한 때를 짐작하는 데 쓴다.
- `internal/review/admin`: 관리자 API(handler·service·repository).
- 수집 오류의 blogId 가리기: 네트워크 오류는 요청 URL 전체를 담으므로, collect는 오류 메시지에서 블로그 아이디(그대로·URL 인코딩 둘 다)를 `***`로 바꾼 뒤 돌려주고 로그에 남긴다(`collect.Redact`). admin도 저장 전에 한 번 더 바꾼다. 그래서 `yu_review_collect_run.error_message`, 관리자 API 응답, 로그 어디에도 아이디가 남지 않는다.
- `internal/review/styleguide`: 말투 가이드 생성(아래).

### 스타일 가이드 (`internal/review/styleguide`)

나중에 초안을 쓰는 작가 프롬프트가 기준으로 삼을 말투 가이드를 만든다.

1. 글 고르기: 기간(`from`·`to`, KST, 둘 다 포함)과 `source`(비우면 `GEMINI`를 뺀 전부)로 고르고, `ORIGINAL`을 먼저, 그다음 최신 순으로 `maxPosts`개(기본 100, 최대 500)까지.
2. 1차 묶음 요약(기본 모델, `review.styleguide.batch`): 고른 글을 날짜 순으로 `batchSize`개(기본 10, 최대 30)씩 묶는다. 글은 텍스트, 블록 순서, 사진 자리(`[사진 N장]`), 빈 문단(`[빈 줄]`), 정렬·굵게·글자색·형광 표시만 넣고 사진·링크 주소는 넣지 않는다. 묶음마다 구성·표현·종결어미·이모지·줄바꿈·사진·강조·안 쓰는 표현을 JSON으로 받는다. JSON이 아니면 `{"raw": 답}`으로 남긴다.
3. 2차 합치기(강한 모델, `review.styleguide.final`): 묶음 요약들과 analyze 수치(종결어미, 이모지, 월별 문단당 이모지, `emojiShift`, 문단 길이, 사진 사이 줄 수, 강조 비율, 첫 블록)로 마크다운을 쓰게 한다. 절은 고정이다: 글 구성 순서 / 자주 쓰는 표현과 종결어미 / 이모지와 줄바꿈 습관 / 사진 배치 패턴 / 정렬·강조 습관 / 쓰지 않는 표현 / 수치 요약. 이모지 절에는 "최근 글의 이모지 습관은 따르되 과하지 않은 수준까지만" 원칙을 적게 한다. 서버는 여섯 절만 정해진 순서로 남기고(빠진 절은 "직접 채워 주세요" 자리 표시), 마지막 "수치 요약" 절은 모델이 아니라 서버가 analyze 결과로 쓴다. 숫자가 그대로 들어가게 하기 위해서다.
4. 저장: 다음 버전 번호로 `DRAFT` 저장. 묶음 요약(`batch_summaries`, 묶음별 모델·백엔드 포함), 수치(`stats`, analyze 전체), 글 수, 고른 조건(`post_filter`)을 함께 남긴다.

프롬프트 문구는 `prompt.go`의 상수다. 작업 설명만 있고 실제 글 내용은 넣지 않는다(공개 저장소). 생성 한 번에 Claude 호출은 묶음 수 + 1번이다. 시작할 때 오늘 남은 호출 수가 그보다 적으면 429 `REVIEW008`로 거절한다.

상태 규칙:

- `DRAFT`: 생성 직후. `PUT`으로 사람이 내용을 고칠 수 있는 유일한 상태다.
- `APPROVED`: 한 번에 하나만(부분 고유 인덱스). 승인하면 `approved_at`을 남긴다. 이미 `APPROVED`인 버전을 다시 승인하면 아무것도 바꾸지 않는다.
- `SUPERSEDED`: 다른 버전을 승인하면 전에 `APPROVED`였던 것이 이 상태가 된다. `DRAFT`로 되돌리지 않고 `approved_at`은 그대로 둔다(언제 쓰였는지 남기려고). 고칠 수는 없지만 다시 승인할 수 있다(되돌리기).
- 생성 실행(`yu_review_style_guide_run`)은 `RUNNING` 하나만 허용한다(부분 고유 인덱스, 수집 실행과 같은 규칙). 서버가 멈춰 남은 `RUNNING`은 다음 시작 때 `FAILED`로 닫는다.

### 테이블

| 테이블 | 내용 |
|---|---|
| `yu_review_post` | 수집한 글. `post_id` ULID, `log_no` 고유, `title`, `published_at`(KST 벽시계 TIMESTAMP), `category_no`, `editor`(`SMARTEDITOR_ONE`/`LEGACY`), `blocks` JSONB, `image_count`, `source`(`ORIGINAL`/`GEMINI`/`PIPELINE`/`UNKNOWN`, 기본 `UNKNOWN`), `edit_ratio`(0~1, 다음 단계가 채움), `collected_at`, 기본 컬럼 |
| `yu_review_collect_run` | 수집 실행. `run_id` ULID, `started_at`, `finished_at`, `status`(`RUNNING`/`DONE`/`FAILED`), `limit_count`, `new_count`, `skipped_count`, `failed_count`, `error_message`, 기본 컬럼. `RUNNING`은 부분 고유 인덱스로 한 줄만 허용한다 |

| `yu_review_style_guide` | 말투 가이드 버전. `guide_id` ULID, `version`(1부터 증가, 고유), `status`(`DRAFT`/`APPROVED`/`SUPERSEDED`, `APPROVED`는 부분 고유 인덱스로 하나), `content` TEXT(마크다운), `batch_summaries` JSONB, `stats` JSONB(analyze), `based_on_post_count`, `post_filter` JSONB, `approved_at`, 기본 컬럼 |
| `yu_review_style_guide_run` | 가이드 생성 실행. `run_id` ULID, `started_at`, `finished_at`, `status`(`RUNNING`/`DONE`/`FAILED`, `RUNNING` 하나만), `post_filter` JSONB, `post_count`, `batch_count`, `done_batches`, `guide_version`, `error_message`, 기본 컬럼 |
| `yu_llm_call` | Claude 호출 기록. `call_id` ULID, `feature`, `backend`(`API`/`CLI`), `model`(답한 모델), `status`(`RUNNING`/`DONE`/`FAILED`), `input_tokens`, `output_tokens`, `error_message`, `created_at`(KST 벽시계, 하루 제한 기준), `finished_at`, 기본 컬럼. 프롬프트·답·키·토큰은 없다 |

`editor`·`source`·`status`·`backend`는 이 서비스만 읽는 짧은 고정 목록이라 코드 테이블 대신 CHECK 제약으로 둔다. 관리 화면에서 늘리거나 고칠 목록이 되면 코드 테이블로 옮긴다. 서버가 멈춰 `RUNNING`으로 남은 실행은 다음 시작 때 `FAILED`로 닫는다.

마이그레이션: `00001_review.sql`(글·수집 실행), `00002_llm_style_guide.sql`(호출 기록·가이드·가이드 생성 실행). 다음 마이그레이션 번호는 `00003`이다.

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
| `YUUNNMY_LLM_MODE` | `api-then-cli` | `api`, `cli`, `api-then-cli` |
| `YUUNNMY_ANTHROPIC_API_KEY` | (없음) | 비밀. Claude API 키. 비어 있으면 `api-then-cli`는 CLI만 쓴다 |
| `YUUNNMY_ANTHROPIC_BASE_URL` | `https://api.anthropic.com` | 테스트·로컬 확인에서는 가짜 서버를 가리킨다 |
| `YUUNNMY_CLAUDE_MODEL` | `claude-sonnet-5-5` | 기본 모델(묶음 요약) |
| `YUUNNMY_CLAUDE_MODEL_STRONG` | `claude-opus-5-5` | 강한 모델(최종 합치기) |
| `YUUNNMY_CLAUDE_CLI_PATH` | `claude` (이미지에서는 `/usr/local/bin/claude`) | 테스트·로컬 확인에서는 가짜 실행 파일을 가리킨다 |
| `CLAUDE_CODE_OAUTH_TOKEN` | (없음) | 비밀. 주인이 `claude setup-token`으로 만든 토큰(운영은 k8s Secret). CLI 프로세스에만 넘긴다 |
| `YUUNNMY_LLM_DAILY_LIMIT` | `50` | 하루(KST) 호출 수 한도, 백엔드 합산 |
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
| `POST /api/v1/yuunnmy/review/admin/style-guides` | 가이드 생성을 백그라운드로 시작. 본문(모두 선택) `{"from","to","source","batchSize","maxPosts"}`. 201과 `RUNNING` 실행. 도는 중이면 409 `REVIEW006`, 고른 글이 없으면 400 `REVIEW005`, 오늘 남은 호출이 묶음 수 + 1보다 적으면 429 `REVIEW008` |
| `GET /api/v1/yuunnmy/review/admin/style-guide-runs` | 최근 생성 실행 20개(진행 `doneBatches`/`batchCount`, 만든 `guideVersion`, 실패 이유) |
| `GET /api/v1/yuunnmy/review/admin/style-guides` | 버전 목록(내용 없이), 최신 버전 먼저 |
| `GET /api/v1/yuunnmy/review/admin/style-guides/{version}` | 버전 하나. 내용·묶음 요약·수치·조건. 없으면 404 `REVIEW004` |
| `PUT /api/v1/yuunnmy/review/admin/style-guides/{version}` | `{"content": "..."}`로 `DRAFT` 내용을 바꾼다(1~200000자). 다른 상태면 409 `REVIEW007` |
| `POST /api/v1/yuunnmy/review/admin/style-guides/{version}/approve` | 그 버전을 `APPROVED`로. 전에 승인된 것은 `SUPERSEDED`(`approved_at` 유지) |
| `GET /api/v1/yuunnmy/llm/admin/usage` | 오늘 Claude 호출 수·남은 수·백엔드별·토큰 합 |

## 공개 저장소 규칙

이 저장소는 공개다. 블로그 아이디, 블로그 주인이 누구인지, 실제 글 제목·본문·사진, 수집 결과를 코드·테스트 fixture·문서·PR 본문·커밋·로그 예시·블로그 초안 어디에도 넣지 않는다.

- 블로그 아이디는 `YUUNNMY_NAVER_BLOG_ID` 환경변수(운영에서는 k8s Secret)로만 받는다.
- 테스트 fixture(`internal/review/collect/testdata/`)는 같은 HTML 구조를 흉내 낸 지어낸 글이다. 테스트는 `httptest` 가짜 서버만 부르고 실제 네이버로 요청하지 않는다.
- 수집 결과를 확인할 때는 운영 DB에서 보고, 저장소나 PR에 옮기지 않는다.
- 스타일 가이드 프롬프트는 작업 설명만 상수로 둔다. 만들어진 가이드(`content`, `batch_summaries`)에는 실제 말투 예시가 들어 있으니 저장소·PR로 옮기지 않는다.
- Claude 테스트는 `httptest` 가짜 Messages API와 가짜 claude(테스트 바이너리가 `-p` 인자를 받으면 CLI 흉내를 낸다)만 쓴다. 실제 Claude를 부르지 않는다. 테스트의 키·토큰 값은 지어낸 것이고 `test`가 들어 있다.

## 이미지

`myworld-yuunnmy/Dockerfile`의 런타임은 `debian:bookworm-slim` + `ca-certificates` + claude CLI다. CLI는 npm의 `@anthropic-ai/claude-code-linux-<arch>@2.1.347`(버전 고정, `CLAUDE_CODE_VERSION` 빌드 인자)를 `npm pack`으로 받아 네이티브 실행 파일만 꺼내 `/usr/local/bin/claude`에 둔다. 설치 스크립트는 돌리지 않고, 런타임에 Node는 없다. CLI가 glibc 실행 파일이라 예전 distroless static 이미지(약 15MB)보다 커진다(CLI만 약 313MB). 배포 연결(k8s Secret으로 `YUUNNMY_ANTHROPIC_API_KEY`·`CLAUDE_CODE_OAUTH_TOKEN` 넣기)은 아직 없다.

## 열린 과제

- 승인된 스타일 가이드를 읽는 초안 작가 프롬프트.
- 초안: Claude API로 협찬 리뷰 초안을 쓴다(주인 결정 2026-12-16). 수정 비율(`edit_ratio`)을 채운다.
- 사진 파일 받기(지금은 주소만 저장).
- 데스크톱 앱, 웹 관리 화면.
- 배포: `go.work`·`CLAUDE.md` 접두 표·`scripts/verify.sh` e2e 통합 테스트·`scripts/dev-stack.sh` 등록은 T-40b에서 했다. 남은 것: 게이트웨이 라우트·k8s·`k8s/deploy.sh` 이미지 목록(뒤 Sensitive PR).
