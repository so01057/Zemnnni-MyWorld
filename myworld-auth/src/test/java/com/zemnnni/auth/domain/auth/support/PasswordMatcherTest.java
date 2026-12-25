package com.zemnnni.auth.domain.auth.support;

import com.zemnnni.common.util.UlidUtils;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.security.crypto.factory.PasswordEncoderFactories;
import org.springframework.security.crypto.password.PasswordEncoder;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.regex.Pattern;
import java.util.stream.Stream;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : PasswordMatcherTest
 * @작성일 : 2026-12-25
 * @설명 : 비밀번호 견주기(T-87)를 실제 DelegatingPasswordEncoder로 본다. 비밀번호는 실행 때 만든다.
 */
class PasswordMatcherTest {

    private static final Pattern DIRECT_MATCH = Pattern.compile("[eE]ncoder\\s*\\.\\s*matches\\s*\\(");

    private final PasswordEncoder encoder = PasswordEncoderFactories.createDelegatingPasswordEncoder();

    @Test
    @DisplayName("맞는 비밀번호만 참이다")
    void matchesOnlyTheRightPassword() {
        String password = "pw-" + UlidUtils.generate();
        String stored = encoder.encode(password);

        assertThat(PasswordMatcher.matches(encoder, password, stored)).isTrue();
        assertThat(PasswordMatcher.matches(encoder, password + "x", stored)).isFalse();
    }

    @Test
    @DisplayName("받은 값이나 저장된 값이 없으면 거짓이다")
    void missingValueNeverMatches() {
        String password = "pw-" + UlidUtils.generate();
        String stored = encoder.encode(password);

        for (String missing : new String[] {null, ""}) {
            assertThat(PasswordMatcher.matches(encoder, missing, stored)).isFalse();
            assertThat(PasswordMatcher.matches(encoder, password, missing)).isFalse();
            assertThat(PasswordMatcher.matches(encoder, missing, null)).isFalse();
            assertThat(PasswordMatcher.matches(encoder, missing, "")).isFalse();
            assertThat(PasswordMatcher.hasPassword(missing)).isFalse();
        }
        assertThat(PasswordMatcher.hasPassword(stored)).isTrue();
    }

    @Test
    @DisplayName("저장된 값을 읽을 수 없으면 거짓이다")
    void unreadableStoredValueNeverMatches() {
        assertThat(PasswordMatcher.matches(encoder, "not-an-encoded-value", "not-an-encoded-value")).isFalse();
    }

    @Test
    @DisplayName("auth에서 비밀번호를 견주는 곳은 PasswordMatcher뿐이다")
    void onlyPasswordMatcherComparesPasswords() throws IOException {
        Path root = Path.of("src/main/java");
        assertThat(root).isDirectory();

        List<String> direct;
        try (Stream<Path> files = Files.walk(root)) {
            direct = files
                    .filter(path -> path.toString().endsWith(".java"))
                    .filter(path -> !path.getFileName().toString().equals("PasswordMatcher.java"))
                    .filter(path -> DIRECT_MATCH.matcher(read(path)).find())
                    .map(path -> path.getFileName().toString())
                    .toList();
        }

        assertThat(direct).isEmpty();
    }

    private static String read(final Path path) {
        try {
            return Files.readString(path, StandardCharsets.UTF_8);
        } catch (IOException e) {
            throw new IllegalStateException(e);
        }
    }
}
