/**
 * @작성자 : jaemin.shin
 * @파일명 : StockChartResponse
 * @작성일 : 2026-06-16
 * @설명 : 토스증권 종목 일봉 차트 응답 DTO
 */
package com.zemnnni.invest.domain.stock.dto;

import lombok.*;

import java.util.List;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class StockChartResponse {

    private String stockCode;
    private String stockName;
    private String currency;   /* KRW | USD */
    private List<CandleItem> candles;

    @Getter
    @Setter
    @Builder
    @NoArgsConstructor
    @AllArgsConstructor
    public static class CandleItem {
        private String  date;   /* yyyy-MM-dd 또는 인트라데이 yyyy-MM-dd HH:mm */
        private double  open;
        private double  high;
        private double  low;
        private double  close;
        private long    volume;
        private boolean extended;   /* 시간외(프리/애프터마켓) 구간 여부 */
    }
}
