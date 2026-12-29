# portfolio

어느 봇이든 portfolio를 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 서비스: `myworld-portfolio/` (Go, `go.work`에 포함)
- 화면: `apps/myworld-portfolio-ui-web/`
- 테이블: `pf_`

## 지켜야 할 것

- Java 시절의 API, 오류 코드, DB 스키마와 호환을 유지한다.
- `go-common`을 바꿔야 하면 별도 spec으로 myworld-ops에게 넘긴다.

## 만들기와 고치기의 빈 값

`POST /api/v1/portfolios`와 `PUT /api/v1/portfolios/{id}`가 받는 값의 뜻이다. 공백만 있는 글자열은 `""`와 같다.

| 칸 | 보낸 값 | 만들기 | 고치기 |
|---|---|---|---|
| `subtitle`, `description`, `techStack`, `startDt`, `endDt`, `projectRole` | `null` 또는 칸 없음 | NULL로 저장 | 그대로 둠 |
| 위와 같음 | `""` | NULL로 저장 | 지움(NULL로 저장) |
| `portfolioName` | `null` 또는 칸 없음 | 400 `COMMON400` | 그대로 둠 |
| `portfolioName` | `""` | 400 `COMMON400` | 400 `COMMON400` |

- 화면에서 칸을 지우게 하려면 `null`이 아니라 `""`를 보낸다.
- 날짜 칸은 글자열로 저장한다. 서버는 형식이나 시작일과 종료일의 앞뒤를 검사하지 않고, 시작일 없이 종료일만 있어도 저장한다.
- 이 규칙이 생기기 전에 `""`로 저장된 줄은 그대로 남아 있을 수 있다. 서버는 옛 줄의 빈 글자를 그대로 답하고, 화면이 NULL과 `""`를 모두 값 없음으로 보인다.
- 화면의 고치기 창은 창을 열 때와 견줘 바뀐 칸만 보낸다(`apps/myworld-portfolio-ui-web/src/portfolioForm.js`). 지운 선택 칸은 `""`로 보내고, 손대지 않은 칸은 요청에 넣지 않는다. 그래서 낡은 목록에서 열어 고쳐도 다른 곳에서 바꾼 칸을 덮어쓰지 않는다. 링크는 목록이 바뀌었을 때만 통째로 보내고, 바뀐 칸이 없으면 요청 없이 창을 닫는다.
- 만들기 창은 모든 칸을 보내고 빈 날짜는 `null`이다.
- 공통 날짜 칸은 조각을 모두 지운 것을 `onChange`로 알리지 않아, 화면이 조각이 다 빈 것을 보고 날짜를 비운다.

## 열린 과제

- 다음에 `myworld-portfolio/`를 고치는 PR에 서버 시험 둘을 함께 넣는다: 값의 앞뒤 공백이 그대로 저장되는 것, 남의 포트폴리오에 빈 이름을 보내면 이름 오류가 아니라 권한 쪽 답이 오는 것.
