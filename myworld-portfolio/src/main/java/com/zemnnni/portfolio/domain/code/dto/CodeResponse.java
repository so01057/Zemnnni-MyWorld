package com.zemnnni.portfolio.domain.code.dto;

import com.zemnnni.portfolio.domain.code.entity.Code;
import lombok.*;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class CodeResponse {

    private String code;
    private String codeName;
    private String etcYn;
    private String extJson; /* 코드별 부가 속성 JSON (null 가능) */

    public static CodeResponse of(final Code c) {
        return CodeResponse.builder()
                .code(c.getCode())
                .codeName(c.getCodeName())
                .etcYn(c.getEtcYn())
                .extJson(c.getExtJson())
                .build();
    }
}
