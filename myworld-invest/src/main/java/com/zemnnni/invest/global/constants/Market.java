/* ==========================================================================
   [myworld-invest] 증권 거래소(시장) 코드 열거형 (Market.java)
   ========================================================================== */

package com.zemnnni.invest.global.constants;

public enum Market {

    KOSPI("KOSPI"),
    KOSDAQ("KOSDAQ"),
    NASDAQ("NASDAQ"),
    NYSE("NYSE"),
    NYSE_ARCA("NYSE ARCA"),
    AMEX("AMEX");

    private final String code;

    Market(String code) { this.code = code; }

    public String value() { return code; }
}
