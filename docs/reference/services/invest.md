# invest

어느 봇이든 invest를 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 서비스: `myworld-invest/` (Go, `go.work`에 포함, 마이그레이션은 `myworld-invest/migrations/`). 2026-12-15 10:48 KST부터 운영도 Go다(PR #51).
- 화면: `apps/myworld-invest-ui-web/`
  - 대시보드 실시간 스트림: `GET /api/v1/invest/dashboard/stream?interval=<초>`를 `EventSource`가 아니라 fetch로 읽는다(`src/dashboard/dashboardStream.js`, 줄 파서는 `src/dashboard/sseParser.js`). 토큰은 `Authorization` 헤더로만 보내고 주소에 싣지 않는다. 게이트웨이도 주소의 `?access_token=`을 받지 않아(T-58b), 쿼리 토큰만 붙인 요청은 401이다. 끊기면 1초에서 두 배씩, 최대 30초 간격으로 다시 붙고 그때의 최신 토큰을 쓴다(이벤트를 받으면 간격은 1초로 돌아간다). 401이면 공용 세션 갱신(`useAuthSession`의 `refresh`)을 한 번 거쳐 다시 붙고, 그래도 401이거나 다른 4xx(408·429 제외)면 멈춘다. 첫 데이터 전에 실패하면 REST(`GET /api/v1/invest/dashboard`)로 한 번 받아 본다. 서버가 보낸 `event:error`는 연결을 유지한 채 문구만 보인다. 토큰이 갱신돼도 붙어 있는 연결은 다시 열지 않는다.
  - 대시보드 오류 표시: 오류·실패 안내는 앰버(`--mw-color-warning`)와 ! 아이콘, `ALL_BROKERS_FAILED`는 실패 목록 상자 하나로 보인다.
  - 다크 테마의 상승·하락 색은 #ff6b6b / #58a6ff(작은 글자 AA). 라이트는 #D02B2B / #2463D1(흰·#f6f8fa·#eff2f5 위 4.5:1 이상).
  - LIVE 표시는 --color-live(라이트 #1a7f37, 다크 #2F9E44).
  - 주문 결과 오류는 앰버+!, 시장 배지는 라이트·다크 모두 4.5:1 이상.
- 테이블: `inv_`

## 지켜야 할 것

- 증권사 키·카카오 토큰은 `INVEST_ENCRYPTION_KEY`로 암호화해 저장한다. 키를 바꾸거나 암호화 방식을 바꾸는 변경은 기존 데이터 복호화를 깨므로 주인 확인을 받는다.
- DB가 필요한 테스트는 `internal/app/app_integration_test.go`에 있고 `verify:e2e`에서만 돈다(verifier 단계). 로직을 바꾸면 옆에 단위 테스트를 더한다.
- 증권사 호출 실패 로그는 kind/detail만 남긴다. `httpx.StatusError`를 `"err"`로 그대로 로그에 넣지 않는다(`Error()`가 응답 본문을 붙인다).
- KIS는 만료·무효 토큰을 HTTP 200 `rt_cd=1`뿐 아니라 HTTP 5xx + `msg_cd` `EGW00123`/`EGW00121`로도 준다. 둘 다 토큰 거부(AUTH)로 보고 한 번 재발급한다(1분 재발급 간격은 그대로).

## 직접 입력한 보유 종목

증권사 키 없이도 사용자가 종목·수량·평균단가를 적어 두면 대시보드가 증권사 계좌와 함께 합친다(T-74a, 코드는 `internal/holding`과 `internal/dashboard/manual.go`).

- 테이블 `inv_manual_holding`(마이그레이션 `00007`, up·down 있음): `id`(ULID), `user_id`, `account_label`(사용자가 적는 묶음 이름, 1~20자), `stock_code`(종목 마스터 외래 키), `quantity`(양의 정수), `avg_price`(`numeric(24,8)`, 종목 통화 기준, 0 초과), `memo`(100자), `use_yn`, `create_dt`·`creator`·`modify_dt`·`modifier`(사람은 사용자 id). 같은 사용자·묶음·종목은 쓰는 줄(`use_yn = 'Y'`) 가운데 하나뿐이다(부분 유니크 인덱스 `uq_inv_manual_holding_user_label_stock`). 지운 줄은 `N`으로 남고, 같은 묶음·종목을 다시 적을 수 있다.
- API(모두 로그인 필수, 자기 줄만): `GET /api/v1/invest/manual-holdings`, `POST`, `PUT /{id}`, `DELETE /{id}`(`use_yn`을 `N`으로). 본문은 `accountLabel`, `stockCode`, `quantity`, `avgPrice`, `memo`. `PUT`은 다섯 칸을 모두 바꾼다. 응답 한 줄은 거기에 `id`, `stockName`, `market`, `currency`(국내 KRW, 그 밖은 USD)가 붙는다.
  - 오류: 없는 줄·지운 줄 404 `INV011`, 남의 줄 403 `INV012`, 같은 묶음·종목 겹침 409 `INV013`, 사용자당 200줄 초과 400 `INV014`. 입력 오류는 400 `COMMON400`에 `errors`가 칸별 문구를 담는다(틀린 칸을 한 번에 모두). 종목 마스터에 없거나 쓰지 않는(`use_yn = 'N'`) 종목은 `errors.stockCode`. 수량은 1~10억의 정수, 평균단가는 0 초과 1조 미만에 소수 8자리까지.
  - 게이트웨이는 고치지 않았다. `/api/v1/invest/**`가 이미 invest로 가고, 주인 검사(`INVEST_OWNER_USER_ID`)도 이 경로에 그대로 걸린다.
- 대시보드에 합치는 규칙:
  - 직접 입력 줄은 `positions`에 `brokerCode` `MANUAL`로 들어간다. `keyId`는 줄 id가 아니라 묶음 식별자 `MANUAL:<account_label>`(같은 묶음은 같은 값), `accountNickname`은 `account_label`이다. `brokerAssets`에는 묶음마다 한 줄이 생긴다.
  - 현재가는 `stock.DetailService.Quote`(국내 Naver, 해외 Yahoo, 키 필요 없음)로 받는다. 서비스 전체에서 동시에 4건까지만 부르고, 종목별 답(못 받은 것 포함)을 10초 동안 다시 쓴다. 한 건은 8초 안에 답이 없으면 못 받은 것으로 친다.
  - 평가금액 = 수량 × 현재가, 매입금액 = 수량 × 평균단가, 수익 = 둘의 차, 수익률 = 수익 ÷ 매입금액. 국내 종목은 그대로 합계·국내 합계에 더한다.
  - 해외(USD) 종목은 증권사 계좌가 준 환율(`usdKrwRate`, 지금은 토스 계좌만 준다)로 원화로 바꿔 합계·해외 합계에 더한다. 매입금액도 지금 환율로 바꾼다(산 날의 환율은 모른다). invest에는 키 없이 환율을 얻는 다른 길이 없어서, 환율이 없으면(토스 계좌가 없거나 환율 조회 실패) 해외 직접 입력 종목은 자기 통화 값만 보이고 `evaluationAmountKrw`는 null, 원화 합계·비중·`foreignEvaluationUsd`에서 빠지며 응답의 `manualFxMissing`이 true가 된다. USD가 아닌 통화도 같다.
  - 시세를 못 받은 종목은 `currentPrice`·평가금액·수익이 null로 보이고 합계에서 빠진다(매입금액도 뺀다). `failedBrokers`에는 넣지 않는다.
  - `hasKeys`는 증권사 키가 있는지만 말하고, 직접 입력이 있으면 `hasManual`이 true다. 키가 없고 직접 입력만 있어도 빈 대시보드가 아니라 합계가 든 대시보드가 나간다. 증권사 계좌가 모두 실패해도 직접 입력이 한 줄이라도 있으면 `ALL_BROKERS_FAILED` 이벤트를 보내지 않는다(`failedBrokers`는 그대로 나간다).
  - 아침 브리핑도 같은 `Build`를 쓰므로 직접 입력분이 총자산과 보유 종목에 들어간다.
- 탈퇴: `RemoveUser`가 이 테이블의 줄도 지운다(지운 줄 포함).
- 한계: 증권사와 이어지지 않는다. 사고팔면 사용자가 수량과 평균단가를 손으로 고쳐야 하고, 체결내역(`transactions`)은 없다. 수량은 정수만 받는다(소수점 주식은 적지 못한다). 화면(`apps/myworld-invest-ui-web`)은 아직 `hasKeys`가 false면 키 등록 안내만 보이므로, 직접 입력 화면과 `hasManual` 처리는 따로 해야 한다.

## 운영 사실

- 운영 `INVEST_ENCRYPTION_KEY`는 2026-12-08에 새로 만들었다. 그 전에 저장된 증권사 키 2건과 카카오 토큰 1건은 복호화되지 않는다(대시보드 500, 로그 `[crypto] 복호화 실패`).
- 2026-12-15 주인 결정: 옛 키는 없다. 주인이 나중에 증권사 키와 카카오 연결을 다시 등록한다. 지금은 고치지 않는다.
- 되돌리기: Java 이미지 태그 `java-20261215`, DB 덤프 `~/myworld/backup/invest-db-20261215-before-go.dump`. 결과 문서는 deploy-plan-blog 워크스페이스의 `deploy-invest-go-result.md`.
