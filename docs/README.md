# docs

사람이 읽는 문서다. 에이전트가 따르는 절차는 `.claude/skills/`에, 규칙은 루트 `CLAUDE.md`와 zstack 플러그인에 있다. 문서는 Diátaxis 네 갈래로 나눈다.

## How-to (특정 일을 하는 법)

| 문서 | 내용 |
|---|---|
| [send-email.md](./how-to/send-email.md) | 새 서비스에서 공통 메일 발송 쓰기, SMTP 계정과 k8s 시크릿 |
| [screen-e2e.md](./how-to/screen-e2e.md) | 화면 e2e(`verify:e2e`)가 바뀐 앱만 고르는 규칙, 큰 앱의 장면 묶음, 예산, 강제 전체 실행 |
| [orca-bot-team.md](./how-to/orca-bot-team.md) | Orca 봇 팀: 단계별 봇(planner, builder, verifier, reviewer, ops), 넘기는 형식, Worker spec, Docker 규칙 |
| [`myworld-deploy` 스킬](../.claude/skills/myworld-deploy/SKILL.md) | k3s 배포, 운영 명령, 도메인 변경 |
| [`myworld-new-service` 스킬](../.claude/skills/myworld-new-service/SKILL.md) | 새 백엔드 서비스, 새 프론트엔드 앱 추가 |
| [`myworld-local-run` 스킬](../.claude/skills/myworld-local-run/SKILL.md) | 로컬에서 서비스와 앱 띄우기 |

## Reference (찾아보는 사실)

| 문서 | 내용 |
|---|---|
| [toss-openapi.md](./reference/toss-openapi.md) | 토스증권 Open API 엔드포인트와 연동 방식 |
| [ui-style.md](./reference/ui-style.md) | Google·Toss 스타일 디자인 토큰과 컴포넌트 예시 |
| [k8s-cloud-deployment.yaml](./reference/k8s-cloud-deployment.yaml) | 클라우드(EKS, OKE) 배포용 참고 매니페스트. 지금 운영은 `k8s/` |
| [service-settings.md](./reference/service-settings.md) | 서비스 설정 규격: 운영 중에 바꾸는 값을 각 서비스와 관리자 포털에서 고치는 법 |
| [OpenAPI활용가이드_한국천문연구원_천문우주정보__특일_정보제공_서비스_v1.4.docx](./reference/OpenAPI활용가이드_한국천문연구원_천문우주정보__특일_정보제공_서비스_v1.4.docx) | 한국천문연구원 특일 정보 OpenAPI 활용 가이드 v1.4 (plan 공휴일 동기화가 호출하는 API) |
| [open-api.md](./reference/open-api.md) | 개인 API 키: 밖에서 내 계정으로 API를 부르는 법, 헤더, scope, 오류 |
| [notification-events.md](./reference/notification-events.md) | 알림 이벤트 계약: Redis Stream 필드와 검사, outbox로 보내는 법, 운영 Redis에서 알아둘 것 |
| [ui-common README](../apps/myworld-ui-common/README.md) | 공통 UI 컴포넌트 |
| [services/](./reference/services/) | 서비스별로 작업 전에 알아야 할 사실: [auth-gateway](./reference/services/auth-gateway.md), [portfolio](./reference/services/portfolio.md), [plan](./reference/services/plan.md), [invest](./reference/services/invest.md), [blog](./reference/services/blog.md), [yuunnmy](./reference/services/yuunnmy.md), [notify](./reference/services/notify.md), [stt](./reference/services/stt.md), [web-ui](./reference/services/web-ui.md) |

## Explanation (왜 이렇게 생겼나)

| 문서 | 내용 |
|---|---|
| [auth-architecture.md](./explanation/auth-architecture.md) | 인증 서버, 게이트웨이, 서비스의 역할과 SSO 흐름 |
| [gateway-auth-integration-design.md](./explanation/gateway-auth-integration-design.md) | 게이트웨이 인가, 개인화 설정 분산, 미인증 사용자 정책 |
| [jwt-security.md](./explanation/jwt-security.md) | 웹·모바일 토큰 저장과 JWT 위협 대응 |
| [broker-open-api-architecture.md](./explanation/broker-open-api-architecture.md) | 증권사 오픈 API 연동 구조 검토 |
| [project-history.md](./explanation/project-history.md) | 초기 구축부터의 결정 이력 |
| [data-model-review-dm1.md](./explanation/data-model-review-dm1.md) | DM-1 데이터 모델 정비: Flyway 이전, 제약 이름, 외래 키, 탈퇴 흐름 |
| [blog-service-design.md](./explanation/blog-service-design.md) | 개발 블로그(첫 Go 서비스): 공개 우선 접근, 원본 md 하나에서 뷰어용·학습용 출력, 비회원 댓글, 에이전트 글쓰기 흐름 |
