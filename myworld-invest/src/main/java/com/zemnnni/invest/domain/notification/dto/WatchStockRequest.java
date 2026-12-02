/**
 * @작성자 : jaemin.shin
 * @파일명 : WatchStockRequest
 * @작성일 : 2026-06-26
 * @설명 : 관심 종목 추가 요청 DTO
 */
package com.zemnnni.invest.domain.notification.dto;

import lombok.*;

@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class WatchStockRequest {

    private String stockCode;
    private String stockName;
    private String country;    /* KR / US */
    private boolean include;   /* 브리핑 포함 여부 */
}
