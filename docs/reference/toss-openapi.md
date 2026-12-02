# 토스증권 Open API 연동 정리

> 작성: 2026-06-22 · `myworld-invest` 시세/차트 데이터 소스로 사용
> 공식 문서: <https://developers.tossinvest.com/docs>

## 1. 기본 정보

| 항목 | 값 |
|---|---|
| Base URL | `https://openapi.tossinvest.com` |
| 인증 | OAuth2 **Client Credentials** (유저가 발급·등록한 `appKey`/`appSecret`) |
| 토큰 | `POST /oauth2/token` (`grant_type=client_credentials`, form-urlencoded) → `access_token` (기본 30분) |
| 계좌·자산·주문 호출 | 추가로 `X-Tossinvest-Account` 헤더 필요 |

### 문서 위치 (기계 판독용 — WebFetch/curl 가능, 공개)
- 카테고리 요약: `https://developers.tossinvest.com/llms.txt`
- 캐노니컬 스펙(JSON): `https://openapi.tossinvest.com/openapi-docs/latest/openapi.json`
- 마크다운 레퍼런스: `https://openapi.tossinvest.com/openapi-docs/latest/api-reference/README.md`

## 2. 전체 엔드포인트 인벤토리

| 분류 | 메서드 · 경로 | 설명 |
|---|---|---|
| Auth | `POST /oauth2/token` | 액세스 토큰 발급 |
| Market Data | `GET /api/v1/candles` | **캔들 차트** |
| Market Data | `GET /api/v1/prices` | 현재가 |
| Market Data | `GET /api/v1/orderbook` | 호가 |
| Market Data | `GET /api/v1/trades` | 최근 체결 내역 |
| Market Data | `GET /api/v1/price-limits` | 상/하한가 |
| Stock Info | `GET /api/v1/stocks` | 종목 기본 정보 |
| Stock Info | `GET /api/v1/stocks/{symbol}/warnings` | 매수 유의사항 |
| Market Info | `GET /api/v1/exchange-rate` | 환율 |
| Market Info | `GET /api/v1/market-calendar/KR` · `/US` | 장 운영 정보 |
| Account/Asset | `GET /api/v1/accounts` · `/holdings` · `/buying-power` · `/sellable-quantity` · `/commissions` | 계좌·보유·매수가능·매도가능·수수료 |
| Order | `GET·POST /api/v1/orders`, `GET /api/v1/orders/{id}`, `POST /api/v1/orders/{id}/cancel`·`/modify` | 주문 |

> ⚠️ 과거에 시도한 `/api/v1/chart/domestics/{symbol}` · `/chart/overseas/`는 **존재하지 않는 경로(404)**. 실제 차트는 `/api/v1/candles`.

## 3. 차트 — `GET /api/v1/candles`

| 파라미터 | 필수 | 설명 |
|---|---|---|
| `symbol` | ✅ | KRX 6자리 숫자(`005930`) / US 영문 티커(`AAPL`) — **그대로 사용**, 내부 productCode 변환 불필요 |
| `interval` | ✅ | `1m` 또는 `1d` (**이 둘뿐** — 15분봉·시간외 없음) |
| `count` | | 조회 봉 수, **최대 200** |
| `before` | | ISO-8601 페이지네이션 커서(exclusive). 이 시각 이전 봉만 반환 |
| `adjusted` | | 수정주가 적용 여부 (기본 true) |

응답:
```json
{ "result": {
    "candles": [
      { "timestamp": "...", "openPrice": "...", "highPrice": "...",
        "lowPrice": "...", "closePrice": "...", "volume": "...", "currency": "KRW" }
    ],
    "nextBefore": "2026-..." } }
```
- 정렬: **최신 → 과거**. `count` 200 제한은 `nextBefore`를 다음 호출 `before`로 넘겨 페이지네이션해 우회(당일 풀 분봉·1년 일봉 커버).

## 4. 현재가 — `GET /api/v1/prices`

- `symbols` (필수): 콤마 구분, 최대 200개. 예 `005930,000660` 또는 `AAPL,MSFT`
- 응답 `result[]`: `{ symbol, timestamp(nullable), lastPrice, currency }`
- ⚠️ **전일종가·등락·장상태 없음** → 등락/장상태가 필요한 실시간 현재가 폴링은 별도 소스 사용(현재 Naver/Yahoo).

## 5. 본 프로젝트 연동 방식

- **차트(`StockChartService`)**: 요청 유저의 토스 키가 등록돼 있으면 `/api/v1/candles` **우선** 사용
  (당일 `interval=1m`, 그 외 `1d`). 키 없음/실패/`1W`(15분봉 미지원)는 **Yahoo Finance로 폴백**.
- **현재가 폴링(`/{code}/price`)**: 전일종가·장상태가 필요해 Naver(KR)/Yahoo(US) 유지.
- 키는 `inv_user_broker_key`에 AES-256 암호화 저장, `BrokerKeyService.getDecryptedKeys(userId)`로 복호화.

## 6. 토스 API 키 발급

토스증권 앱/웹 → 고객센터/설정의 Open API 메뉴에서 `appKey`/`appSecret` 발급 후
본 서비스 **API 키 관리**에서 등록. 차트·시세를 토스 실데이터로 보려면 토스 키 등록이 필요하다(미등록 시 Yahoo 데이터로 표시).
