/* ==========================================================================
   [myworld-invest] 국가 코드 열거형 (Country.java)
   ========================================================================== */

package com.zemnnni.invest.global.constants;

public enum Country {

    KR("KR"),
    US("US");

    private final String code;

    Country(String code) { this.code = code; }

    public String value() { return code; }
}
