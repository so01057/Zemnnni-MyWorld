/* ==========================================================================
   [myworld-invest] 증권사 코드 열거형 (BrokerCode.java)
   ========================================================================== */

package com.zemnnni.invest.global.constants;

public enum BrokerCode {

    TOSS("TOSS"),
    KIS("KIS"),
    KIWOOM("KIWOOM"),
    EBEST("EBEST");

    private final String code;

    BrokerCode(String code) { this.code = code; }

    public String value() { return code; }
}
