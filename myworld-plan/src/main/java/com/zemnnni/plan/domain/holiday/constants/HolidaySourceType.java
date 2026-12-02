/* ==========================================================================
   [myworld-plan] 한국천문연구원 특일 정보 오퍼레이션 구분 열거형 (HolidaySourceType.java)
   ========================================================================== */

package com.zemnnni.plan.domain.holiday.constants;

public enum HolidaySourceType {

    REST_DE("getRestDeInfo"),
    HOLI_DE("getHoliDeInfo"),
    ANNIVERSARY("getAnniversaryInfo");

    private final String operation;

    HolidaySourceType(String operation) { this.operation = operation; }

    public String operation() { return operation; }
}
