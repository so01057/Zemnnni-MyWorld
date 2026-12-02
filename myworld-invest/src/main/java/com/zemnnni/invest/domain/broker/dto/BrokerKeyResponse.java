/**
 * @작성자 : jaemin.shin
 * @파일명 : BrokerKeyResponse
 * @작성일 : 2026-06-15
 * @설명 : 증권사 API 키 조회 응답 DTO (appKey/appSecret 마스킹)
 */
package com.zemnnni.invest.domain.broker.dto;

import com.zemnnni.invest.domain.broker.entity.UserBrokerKey;
import lombok.*;

import java.time.LocalDateTime;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class BrokerKeyResponse {

    private String id;
    private String brokerCode;
    private String nickname;
    private String appKeyMasked;   /* 앞 4자리만 노출 */
    private String accountNo;
    private String useYn;
    private LocalDateTime createDt;
    private LocalDateTime modifyDt;

    public static BrokerKeyResponse from(UserBrokerKey k) {
        return BrokerKeyResponse.builder()
                .id(k.getId())
                .brokerCode(k.getBrokerCode())
                .nickname(k.getNickname())
                .appKeyMasked(mask(k.getAppKey()))
                .accountNo(k.getAccountNo())
                .useYn(k.getUseYn())
                .createDt(k.getCreateDt())
                .modifyDt(k.getModifyDt())
                .build();
    }

    private static String mask(String raw) {
        if (raw == null || raw.length() <= 4) return "****";
        return raw.substring(0, 4) + "****";
    }
}
