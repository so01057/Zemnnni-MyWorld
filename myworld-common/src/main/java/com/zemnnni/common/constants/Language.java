/* ==========================================================================
   [myworld-common] 전사 공통 Language 열거형 (Language.java)
   ========================================================================== */

package com.zemnnni.common.constants;

public enum Language {

    KOREAN("ko"),
    ENGLISH("en");

    private final String code;

    Language(String code) {
        this.code = code;
    }

    public String value() {
        return code;
    }
}
