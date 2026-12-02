/**
 * @작성자 : jaemin.shin
 * @파일명 : StockQuote
 * @작성일 : 2026-06-22
 * @설명 : 실시간 차트용 경량 현재가 응답 DTO (수 초 단위 폴링 대상)
 *
 *  marketState : REGULAR(장중) | PRE(장전) | POST(장후) | CLOSED(장마감) | null(미상)
 */
package com.zemnnni.invest.domain.stock.dto;

import lombok.Builder;
import lombok.Getter;

import java.math.BigDecimal;

@Getter
@Builder
public class StockQuote {
    private String     stockCode;
    private String     currency;        /* KRW | USD */
    private BigDecimal currentPrice;
    private BigDecimal prevClosePrice;
    private BigDecimal priceChange;
    private BigDecimal priceChangeRate;
    private BigDecimal highPrice;       /* 당일 고가 */
    private BigDecimal lowPrice;        /* 당일 저가 */
    private String     marketState;
    private long       asOf;            /* 조회 시각 epoch millis */
}
