# portfolio

어느 봇이든 portfolio를 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 서비스: `myworld-portfolio/` (Go, `go.work`에 포함)
- 화면: `apps/myworld-portfolio-ui-web/`
- 테이블: `pf_`

## 지켜야 할 것

- Java 시절의 API, 오류 코드, DB 스키마와 호환을 유지한다.
- `go-common`을 바꿔야 하면 별도 spec으로 myworld-ops에게 넘긴다.
