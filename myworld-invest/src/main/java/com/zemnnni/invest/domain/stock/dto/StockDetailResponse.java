/**
 * @작성자 : jaemin.shin
 * @파일명 : StockDetailResponse
 * @작성일 : 2026-06-19
 * @설명 : 종목 상세 정보 응답 DTO — 현재가, 52주 고저, 기본 지표(KR only)
 */
package com.zemnnni.invest.domain.stock.dto;

import lombok.Builder;
import lombok.Getter;

import java.math.BigDecimal;

@Getter
@Builder
public class StockDetailResponse {

    private String     stockCode;
    private String     stockName;
    private String     market;        /* KOSPI | KOSDAQ | NYSE | NASDAQ | 등 */
    private String     country;       /* KR | US */
    private String     stockType;     /* STOCK | ETF */
    private String     currency;      /* KRW | USD */

    /* 현재가 */
    private BigDecimal currentPrice;
    private BigDecimal prevClosePrice;
    private BigDecimal priceChange;       /* 전일 대비 (부호 포함) */
    private BigDecimal priceChangeRate;   /* 전일 대비 % (부호 포함) */
    private BigDecimal openPrice;
    private BigDecimal highPrice;
    private BigDecimal lowPrice;

    /* 52주 고저 — Yahoo Finance */
    private BigDecimal weekHigh52;
    private BigDecimal weekLow52;

    /* 거래 정보 */
    private Long       volume;
    private BigDecimal tradingAmount;     /* 거래대금 원화 (KR only) */

    /* 기본 지표 (KR only — Naver) */
    private BigDecimal eps;
    private BigDecimal bps;
    private BigDecimal per;              /* price / eps */
    private BigDecimal pbr;              /* price / bps */
    private BigDecimal dividendPerShare; /* 배당금 (원) */
    private BigDecimal dividendYield;    /* 배당수익률 % (dividendPerShare / price * 100) */
    private Long       sharesOutstanding;
    private BigDecimal marketCap;        /* 시가총액 (price * shares) */
}
