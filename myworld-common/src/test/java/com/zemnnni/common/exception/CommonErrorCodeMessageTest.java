package com.zemnnni.common.exception;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.io.InputStream;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.HashSet;
import java.util.Properties;
import java.util.Set;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : CommonErrorCodeMessageTest
 * @작성일 : 2026-10-24
 * @설명 : 모든 CommonErrorCode의 메시지 키가 common-messages.properties에 있고 코드가 중복되지 않는지 검증 (A-3 TC-007)
 */
class CommonErrorCodeMessageTest {

    @Test
    @DisplayName("모든 공통 에러 코드의 문구 키가 있고 코드값이 유일하다")
    void everyCodeHasMessage() throws Exception {
        Properties messages = new Properties();
        try (InputStream in = getClass().getClassLoader().getResourceAsStream("common-messages.properties")) {
            assertThat(in).isNotNull();
            messages.load(new InputStreamReader(in, StandardCharsets.UTF_8));
        }
        for (CommonErrorCode code : CommonErrorCode.values()) {
            assertThat(messages.getProperty(code.getMessageKey())).as(code.name()).isNotBlank();
        }
        Set<String> codes = new HashSet<>();
        Arrays.stream(CommonErrorCode.values()).forEach(c -> assertThat(codes.add(c.getCode())).as(c.getCode()).isTrue());
    }
}
