package com.zemnnni.plan.domain.push.dto;

import lombok.*;

@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class PushUnsubscribeRequest {

    private String endpoint;
}
