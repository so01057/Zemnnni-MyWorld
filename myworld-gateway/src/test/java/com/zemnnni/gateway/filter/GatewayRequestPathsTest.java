package com.zemnnni.gateway.filter;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : GatewayRequestPathsTest
 * @작성일 : 2026-12-25
 * @설명 : 게이트웨이가 받지 않는 경로 모양(점 조각, 겹친 빗금, 인코딩된 빗금·점·역빗금, NUL, 세미콜론, 디코드 뒤에도 남는 퍼센트)을 가려내고 보통 경로는 그대로 두는지 검증
 */
class GatewayRequestPathsTest {

    @ParameterizedTest
    @ValueSource(strings = {
            "/a/./b",
            "/a/../b",
            "/a/..",
            "/a/.",
            "/..",
            "/a/..;x=1/b",
            "/a/.;/b",
            "/a/;x=1/b",
            "//a/b",
            "/a//b",
            "/a/b//",
            "/a%2fb",
            "/a%2Fb",
            "/a/%2e%2e/b",
            "/a/%2E/b",
            "/a/b%2ejson",
            "/a%5cb",
            "/a%5Cb",
            "/a\\b",
            "/a/b%00",
            "/a/b;x=%2F",
            "/a;x=%2e/b",
            "/a;x=1/b",
            "/a/b;",
            "/a%3bx/b",
            "/a%3Bx/b",
            "/a%25",
            "/a%252fb",
            "/a%253Bb"})
    @DisplayName("점 조각, 겹친 빗금, 인코딩된 빗금·점·역빗금, NUL, 세미콜론, 디코드 뒤에도 남는 퍼센트가 든 경로는 받지 않는다")
    void rejectsUnacceptedShapes(final String rawPath) {
        assertThat(GatewayRequestPaths.isRejected(rawPath)).as(rawPath).isTrue();
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "",
            "/",
            "/health",
            "/api/v1/users",
            "/api/v1/users/",
            "/api/v1/users/01KQZ4V8T9W2X3Y4Z5A6B7C8D9/icon/manifest",
            "/api/v1/users/icon-files/a.b.png",
            "/api/v1/blog/posts/...",
            "/api/v1/blog/posts/..a",
            "/api/v1/blog/%ED%95%9C%EA%B8%80",
            "/api/v1/blog/a%20b"})
    @DisplayName("보통 경로와 다른 퍼센트 인코딩은 받는다")
    void acceptsOrdinaryPaths(final String rawPath) {
        assertThat(GatewayRequestPaths.isRejected(rawPath)).as(rawPath).isFalse();
    }
}
