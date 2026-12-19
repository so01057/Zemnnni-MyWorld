package com.myworld.yuunnmy.desktop;

import com.microsoft.playwright.BrowserContext;
import com.microsoft.playwright.BrowserType;
import com.microsoft.playwright.Playwright;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Map;

/**
 * @작성자 : zemnnni
 * @파일명 : BrowserSession
 * @작성일 : 2026-12-19
 * @설명 : 설치된 Chrome(channel "chrome")을 전용 프로필로 연다. 브라우저를 내려받지 않는다.
 */
public final class BrowserSession {

    static final Map<String, String> DRIVER_ENV = Map.of("PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD", "1");

    private BrowserSession() {
    }

    public static Playwright playwright() {
        return Playwright.create(new Playwright.CreateOptions().setEnv(DRIVER_ENV));
    }

    public static BrowserContext open(Playwright playwright, AppPaths paths, Path profile, String channel, boolean headless)
            throws IOException {
        paths.requireDedicatedProfile(profile);
        Files.createDirectories(profile);
        BrowserType.LaunchPersistentContextOptions options = new BrowserType.LaunchPersistentContextOptions()
                .setChannel(channel)
                .setHeadless(headless)
                .setViewportSize(1400, 1000)
                .setLocale("ko-KR")
                .setPermissions(List.of("clipboard-read", "clipboard-write"));
        return playwright.chromium().launchPersistentContext(profile, options);
    }
}
