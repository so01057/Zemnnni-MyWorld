package com.zemnnni.invest.domain.stock.support;

/**
 * @작성자 : zemnnni
 * @파일명 : StockCodes
 * @작성일 : 2026-10-28
 * @설명 : 종목 코드 형식으로 국가를 판별한다. 국내 종목 코드는 숫자 6자리, 그 밖(영문 티커)은 미국으로 본다.
 *        종목 마스터에 국가가 없을 때의 대체 판별용(차트·상세 조회 공용).
 */
public final class StockCodes {

    public static final String KR = "KR";
    public static final String US = "US";

    private StockCodes() {
    }

    public static String countryOf(final String stockCode) {
        return stockCode != null && stockCode.matches("\\d{6}") ? KR : US;
    }
}
