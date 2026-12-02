/**
 * @작성자 : jaemin.shin
 * @파일명 : BrokerApiConfigLoader
 * @작성일 : 2026-06-15
 * @설명 : 앱 시작 시 inv_broker_api_config 테이블에 기본 데이터를 씨딩하고
 *         BrokerApiConfigCache에 로드하는 ApplicationRunner
 *
 *         실제 API 경로 출처: https://developers.tossinvest.com/docs
 *         (OpenAPI JSON: https://openapi.tossinvest.com/openapi-docs/latest/openapi.json)
 */
package com.zemnnni.invest.global.cache;

import com.zemnnni.invest.domain.broker.entity.BrokerApiConfig;
import com.zemnnni.invest.domain.broker.repository.BrokerApiConfigRepository;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.invest.global.constants.BrokerCode;
import lombok.extern.slf4j.Slf4j;
import org.springframework.boot.ApplicationArguments;
import org.springframework.boot.ApplicationRunner;

import java.time.LocalDateTime;
import java.util.List;

@Slf4j
public class BrokerApiConfigLoader implements ApplicationRunner {

    private final BrokerApiConfigRepository dao;
    private final BrokerApiConfigCache cache;

    public BrokerApiConfigLoader(BrokerApiConfigRepository dao, BrokerApiConfigCache cache) {
        this.dao = dao;
        this.cache = cache;
    }

    @Override
    public void run(ApplicationArguments args) {
        seedDefaults();
        reload();
    }

    public void reload() {
        List<BrokerApiConfig> configs = dao.findByUseYn(YnUtils.Y);
        cache.load(configs);
    }

    /* 최초 기동 시 DB에 기본 API 경로 삽입 (이미 존재하면 스킵) */
    private void seedDefaults() {
        LocalDateTime now = LocalDateTime.now();
        List<BrokerApiConfig> defaults = List.of(
            /* ── 토스증권 (Toss Securities Open API) ─────────────────────────── */
            /* POST /oauth2/token — OAuth2 Client Credentials 토큰 발급           */
            /* 요청: application/x-www-form-urlencoded (grant_type, client_id, client_secret) */
            /* 응답: { access_token, token_type, expires_in }                     */
            cfg("01TOSSAPICONFIG0000000001", BrokerCode.TOSS.value(), "TOKEN",
                "POST", "/oauth2/token", "OAuth2 액세스 토큰 발급", now),

            /* GET /api/v1/accounts — 계좌 목록 조회                             */
            /* Header: Authorization: Bearer {token}                              */
            /* 응답: [{ accountNo, accountSeq, accountType }]                     */
            cfg("01TOSSAPICONFIG0000000002", BrokerCode.TOSS.value(), "ACCOUNTS",
                "GET", "/api/v1/accounts", "계좌 목록 조회", now),

            /* GET /api/v1/holdings — 보유 주식 조회                             */
            /* Header: Authorization, X-Tossinvest-Account: {accountSeq}         */
            /* 응답: { result: HoldingsOverview }                                 */
            cfg("01TOSSAPICONFIG0000000003", BrokerCode.TOSS.value(), "HOLDINGS",
                "GET", "/api/v1/holdings", "보유 주식 조회", now),

            /* GET /api/v1/orders — 주문 목록 조회 (체결 완료 기준)               */
            /* Header: Authorization, X-Tossinvest-Account: {accountSeq}         */
            /* Params: status=CLOSED, from, to, limit (max 100)                  */
            /* 응답: { result: { orders, nextCursor, hasNext } }                  */
            cfg("01TOSSAPICONFIG0000000004", BrokerCode.TOSS.value(), "ORDERS",
                "GET", "/api/v1/orders", "주문(거래) 목록 조회", now),

            /* GET /api/v1/exchange-rate — USD/KRW 결제 기준 환율 조회            */
            /* Header: Authorization: Bearer {token}                              */
            /* 응답: { result: { baseCurrency: "USD", quoteCurrency: "KRW",      */
            /*          rate: "1380.5", midRate, rateChangeType,                  */
            /*          validFrom, validUntil } }                                  */
            cfg("01TOSSAPICONFIG0000000005", BrokerCode.TOSS.value(), "EXCHANGE_RATE",
                "GET", "/api/v1/exchange-rate", "USD/KRW 결제 기준 환율 조회", now),

            /* ── 한국투자증권 (KIS Open API) ────────────────────────────────── */
            /* POST /oauth2/tokenP — KIS OAuth2 토큰 발급                        */
            cfg("01KISAPICONFIG00000000001", BrokerCode.KIS.value(), "TOKEN",
                "POST", "/oauth2/tokenP", "KIS OAuth2 토큰 발급", now),

            /* GET .../inquire-balance — 주식잔고조회 (tr_id: TTTC8434R)         */
            cfg("01KISAPICONFIG00000000002", BrokerCode.KIS.value(), "BALANCE",
                "GET", "/uapi/domestic-stock/v1/trading/inquire-balance", "KIS 잔고 조회", now),

            /* GET .../inquire-daily-ccld — 주식일별주문체결조회 (tr_id: TTTC8001R) */
            cfg("01KISAPICONFIG00000000003", BrokerCode.KIS.value(), "TRANSACTIONS",
                "GET", "/uapi/domestic-stock/v1/trading/inquire-daily-ccld", "KIS 거래내역 조회", now)
        );

        int seeded = 0;
        for (BrokerApiConfig c : defaults) {
            if (!dao.existsById(c.getConfigId())) {
                dao.save(c);
                seeded++;
            }
        }
        if (seeded > 0) {
            log.info("[BrokerApiConfigLoader] 기본 API 경로 {}개 씨딩 완료", seeded);
        }
    }

    private BrokerApiConfig cfg(String id, String broker, String type,
                                 String method, String path, String desc, LocalDateTime now) {
        return BrokerApiConfig.builder()
                .configId(id)
                .brokerCode(broker)
                .apiType(type)
                .httpMethod(method)
                .path(path)
                .description(desc)
                .useYn(YnUtils.Y)
                .createDt(now)
                .build();
    }
}
