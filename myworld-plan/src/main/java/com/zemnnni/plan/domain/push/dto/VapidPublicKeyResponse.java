package com.zemnnni.plan.domain.push.dto;

import lombok.*;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class VapidPublicKeyResponse {

    private String publicKey;
}
