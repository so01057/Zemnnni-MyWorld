/* ==========================================================================
   [myworld-auth] 사용자 앱 아이콘 상태 열거형 (IconStatus.java)
   ========================================================================== */

package com.zemnnni.auth.domain.user.constants;

public enum IconStatus {

    ACTIVE("ACTIVE"),
    ORPHANED("ORPHANED");

    private final String code;

    IconStatus(String code) { this.code = code; }

    public String value() { return code; }
}
