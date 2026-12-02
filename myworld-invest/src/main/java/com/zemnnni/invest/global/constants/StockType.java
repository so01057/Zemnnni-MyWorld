/* ==========================================================================
   [myworld-invest] 종목 유형 열거형 (StockType.java)
   ========================================================================== */

package com.zemnnni.invest.global.constants;

public enum StockType {

    STOCK("STOCK"),
    ETF("ETF");

    private final String code;

    StockType(String code) { this.code = code; }

    public String value() { return code; }
}
