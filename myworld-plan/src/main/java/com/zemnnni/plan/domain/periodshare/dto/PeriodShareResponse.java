package com.zemnnni.plan.domain.periodshare.dto;

import lombok.*;

/* owner 입장에서 보는 내 공유 연결 목록 카드 하나 - PENDING(코드 발급, 아직 아무도 안 씀)
   또는 ACTIVE(누군가 코드를 입력해 연결됨) 상태를 가진다 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class PeriodShareResponse {

    private String id;
    private String status; /* PENDING | ACTIVE */
    private String inviteCode; /* PENDING일 때만 값이 있음 - 이 코드를 상대에게 전달 */
    private String viewerId; /* ACTIVE일 때만 값이 있음 */
    private String viewerDisplayName; /* ACTIVE일 때만 - label 우선, 없으면 상대 계정 닉네임 */
    private String label;
}
