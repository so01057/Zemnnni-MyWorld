package com.zemnnni.plan.domain.push.dto;

import lombok.*;

@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class PushSubscribeRequest {

    private String endpoint;
    private String p256dh;
    private String auth;
}
