package com.zemnnni.gateway.filter;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : GatewayLogPathsTest
 * @작성일 : 2026-12-25
 * @설명 : 게이트웨이 로그의 주소 가리기가 공통 오류 로그(GlobalExceptionHandlerTest의 redactPath 표)와 같은 입력에 같은 결과를 내는지 검증
 */
class GatewayLogPathsTest {

    /* 대기 토큰 모양(영문·숫자 32자)의 지어낸 값. 실행 때마다 새로 만든다 */
    private final String fakeToken = UUID.randomUUID().toString().replace("-", "");

    @Test
    @DisplayName("일회용 값으로 보이는 조각만 가리고, 쿼리·경로 매개변수·조각 표시는 버린다")
    void redactRules() {
        assertThat(GatewayLogPaths.redact(null)).isEmpty();
        assertThat(GatewayLogPaths.redact("")).isEmpty();
        assertThat(GatewayLogPaths.redact("/")).isEqualTo("/");
        assertThat(GatewayLogPaths.redact("/api/v1/users/42/grades/VIP")).isEqualTo("/api/v1/users/42/grades/VIP");
        assertThat(GatewayLogPaths.redact("/api/v1/items/abcdefghij123456789")).isEqualTo("/api/v1/items/abcdefghij123456789");
        assertThat(GatewayLogPaths.redact("/api/v1/items/abcdefghij1234567890")).isEqualTo("/api/v1/items/{redacted}");
        assertThat(GatewayLogPaths.redact("/a/" + fakeToken + "/b/" + fakeToken + "/")).isEqualTo("/a/{redacted}/b/{redacted}/");
        assertThat(GatewayLogPaths.redact("/a/b?token=" + fakeToken)).isEqualTo("/a/b");
        assertThat(GatewayLogPaths.redact("/a/b#" + fakeToken)).isEqualTo("/a/b");
        assertThat(GatewayLogPaths.redact("/a/b;v=" + fakeToken + "/c")).isEqualTo("/a/b/c");
        assertThat(GatewayLogPaths.redact("/a/" + fakeToken + ";v=1")).isEqualTo("/a/{redacted}");
        assertThat(GatewayLogPaths.redact("/a/" + fakeToken + ".json")).isEqualTo("/a/{redacted}");
        assertThat(GatewayLogPaths.redact("/a/%46AKE-" + fakeToken.substring(0, 20) + "_XYZ")).isEqualTo("/a/{redacted}");
        assertThat(GatewayLogPaths.redact("/a/%ED%95%9C%EA%B8%80")).isEqualTo("/a/%ED%95%9C%EA%B8%80");
        assertThat(GatewayLogPaths.redact("/api/v1/auth/oauth/pending/" + fakeToken)).isEqualTo("/api/v1/auth/oauth/pending/{redacted}");
    }
}
