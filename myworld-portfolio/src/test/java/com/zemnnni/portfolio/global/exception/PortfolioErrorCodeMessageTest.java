package com.zemnnni.portfolio.global.exception;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.io.InputStream;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.HashSet;
import java.util.Properties;
import java.util.Set;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : PortfolioErrorCodeMessageTest
 * @작성일 : 2026-10-24
 * @설명 : 모든 PortfolioErrorCode의 메시지 키가 messages.properties에 있고 코드값이 유일한지 검증 (A-3 TC-007)
 */
class PortfolioErrorCodeMessageTest {

    @Test
    @DisplayName("모든 에러 코드의 문구 키가 있고 코드값이 유일하다")
    void everyCodeHasMessage() throws Exception {
        Properties messages = new Properties();
        try (InputStream in = getClass().getClassLoader().getResourceAsStream("messages.properties")) {
            assertThat(in).isNotNull();
            messages.load(new InputStreamReader(in, StandardCharsets.UTF_8));
        }
        Set<String> codes = new HashSet<>();
        for (PortfolioErrorCode code : PortfolioErrorCode.values()) {
            assertThat(messages.getProperty(code.getMessageKey())).as(code.name()).isNotBlank();
            assertThat(codes.add(code.getCode())).as(code.getCode()).isTrue();
        }
    }
}
