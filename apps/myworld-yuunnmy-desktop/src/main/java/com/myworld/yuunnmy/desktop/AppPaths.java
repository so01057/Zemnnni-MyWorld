package com.myworld.yuunnmy.desktop;

import java.nio.file.Path;
import java.util.Map;

/**
 * @작성자 : zemnnni
 * @파일명 : AppPaths
 * @작성일 : 2026-12-19
 * @설명 : 전용 Chrome 프로필·보고서 폴더 위치(%LOCALAPPDATA%\myworld-yuunnmy-desktop). 기본 Chrome 프로필은 쓰지 않는다.
 */
public final class AppPaths {

    static final String APP_DIR = "myworld-yuunnmy-desktop";

    private final Path home;
    private final Path defaultChromeUserData;

    private AppPaths(Path home, Path defaultChromeUserData) {
        this.home = home;
        this.defaultChromeUserData = defaultChromeUserData;
    }

    public static AppPaths fromEnvironment(Map<String, String> env, String userHome) {
        String localAppData = env.get("LOCALAPPDATA");
        Path base = localAppData == null || localAppData.isBlank()
                ? Path.of(userHome, "AppData", "Local")
                : Path.of(localAppData);
        base = base.toAbsolutePath().normalize();
        return new AppPaths(base.resolve(APP_DIR), base.resolve("Google").resolve("Chrome").resolve("User Data"));
    }

    public Path home() {
        return home;
    }

    public Path profileDir() {
        return home.resolve("profile");
    }

    public Path reportsDir() {
        return home.resolve("reports");
    }

    public Path defaultChromeUserData() {
        return defaultChromeUserData;
    }

    /**
     * 사람이 평소 쓰는 Chrome 프로필(그 안의 로그인·쿠키)을 도구가 건드리지 않게 막는다.
     */
    public void requireDedicatedProfile(Path profile) {
        Path normalized = profile.toAbsolutePath().normalize();
        if (startsWithIgnoreCase(normalized, defaultChromeUserData) || startsWithIgnoreCase(defaultChromeUserData, normalized)) {
            throw new IllegalArgumentException("기본 Chrome 프로필 폴더는 쓰지 않습니다. 전용 프로필 폴더를 쓰세요.");
        }
    }

    private static boolean startsWithIgnoreCase(Path path, Path prefix) {
        String a = path.toString().replace('\\', '/').toLowerCase();
        String b = prefix.toString().replace('\\', '/').toLowerCase();
        return a.equals(b) || a.startsWith(b.endsWith("/") ? b : b + "/");
    }
}
