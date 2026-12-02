package com.zemnnni.plan.domain.period.dto;

import lombok.*;

import java.time.LocalDate;

/* 1:1 공유 코드로 나(viewer)와 연결된 상대(owner) 한 명의 생리 기간 하나 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class SharedPeriodResponse {

    private String userId;
    private LocalDate startDate;
    private LocalDate endDate;
    private boolean predicted; /* true면 다음 예정일 투사값 - 확정 기록이 아님 */
    private String nickname; /* owner가 지정한 label, 없으면 계정 닉네임 */
}
