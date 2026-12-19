package com.myworld.yuunnmy.desktop;

import org.junit.jupiter.api.Test;

import java.io.ByteArrayOutputStream;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;

import static org.junit.jupiter.api.Assertions.assertEquals;

/**
 * @작성자 : zemnnni
 * @파일명 : MainTest
 * @작성일 : 2026-12-19
 * @설명 : 종료 코드. 브라우저를 열기 전에 끝나는 경우만 본다.
 */
class MainTest {

    @Test
    void 기본_Chrome_프로필을_가리키면_브라우저를_열지_않고_64로_끝난다() {
        AppPaths paths = AppPaths.fromEnvironment(System.getenv(), System.getProperty("user.home"));
        String defaultProfile = paths.defaultChromeUserData().resolve("Default").toString();
        int code = Main.run(new String[]{"--profile-dir", defaultProfile, "--blog-id", "fake-id", "--yes"}, quiet());
        assertEquals(Main.EXIT_USAGE, code);
        assertEquals(64, Main.EXIT_USAGE);
    }

    @Test
    void 모르는_인자는_64로_끝난다() {
        assertEquals(64, Main.run(new String[]{"--nope"}, quiet()));
    }

    private static PrintStream quiet() {
        return new PrintStream(new ByteArrayOutputStream(), true, StandardCharsets.UTF_8);
    }
}
