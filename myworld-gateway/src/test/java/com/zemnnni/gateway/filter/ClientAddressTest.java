package com.zemnnni.gateway.filter;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.springframework.mock.http.server.reactive.MockServerHttpRequest;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : ClientAddressTest
 * @작성일 : 2026-12-26
 * @설명 : X-Real-Ip에서 세는 단위와 로그에 남길 값을 만드는지 검증(문서용 주소만 쓴다). 머리가 없거나 이상한 경우는 PublicAuthRateLimitTest가 본다
 */
class ClientAddressTest {

    @ParameterizedTest
    @CsvSource({
            "192.0.2.10, 192.0.2.10, 192.0.2.*",
            "' 192.0.2.10 ', 192.0.2.10, 192.0.2.*",
            "::ffff:192.0.2.10, 192.0.2.10, 192.0.2.*",
            "2001:db8:1:2::1, 2001:0db8:0001:0002, 2001:0db8:0001:*",
            "2001:db8:1:2:ffff::9, 2001:0db8:0001:0002, 2001:0db8:0001:*",
            "2001:db8:1:3::1, 2001:0db8:0001:0003, 2001:0db8:0001:*"})
    @DisplayName("IPv4는 주소 하나로, IPv6는 앞 64비트로 세고, 로그 값은 뒤를 가린다")
    void readsRealIp(final String header, final String key, final String masked) {
        ClientAddress address = ClientAddress.of(MockServerHttpRequest.get("/").header("X-Real-Ip", header).build());

        assertThat(address).isEqualTo(new ClientAddress(key, masked));
    }
}
