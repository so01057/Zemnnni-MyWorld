/**
 * @작성자 : jaemin.shin
 * @파일명 : WatchStockResponse
 * @작성일 : 2026-06-26
 * @설명 : 관심 종목 응답 DTO
 */
package com.zemnnni.invest.domain.notification.dto;

import com.zemnnni.invest.domain.notification.entity.InvWatchStock;
import lombok.*;

@Getter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class WatchStockResponse {

    private String  id;
    private String  stockCode;
    private String  stockName;
    private String  country;
    private boolean include;

    public static WatchStockResponse from(InvWatchStock e) {
        return WatchStockResponse.builder()
                .id(e.getId())
                .stockCode(e.getStockCode())
                .stockName(e.getStockName())
                .country(e.getCountry())
                .include("Y".equals(e.getIncludeYn()))
                .build();
    }
}
