package com.zemnnni.plan.domain.period.dto;

import lombok.*;

import java.time.LocalDate;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class PeriodDayResponse {

    private LocalDate date;
    private String type;       /* PERIOD | OVULATION | FERTILE */
    private boolean predicted; /* false면 실제 마커 기반 산출, true면 향후 주기 예측값 */

    /* 이 날짜 자체가 실제 마커(시작/종료)인 경우만 채워짐 - 캘린더에서 바로 그 마커를 수정하러 갈 때 사용.
       기간 중간의 "사잇값" 날짜는 마커가 아니라 계산으로만 채워지는 날짜라 null. */
    private String markerId;
    private String markerType; /* START | END - markerId가 있을 때만 의미 있음 */
}
