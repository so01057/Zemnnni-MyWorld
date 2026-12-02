/* ==========================================================================
   [myworld-invest] 통화 코드 열거형 (Currency.java)
   ========================================================================== */

package com.zemnnni.invest.global.constants;

public enum Currency {

    KRW("KRW"),
    USD("USD");

    private final String code;

    Currency(String code) { this.code = code; }

    public String value() { return code; }
}
