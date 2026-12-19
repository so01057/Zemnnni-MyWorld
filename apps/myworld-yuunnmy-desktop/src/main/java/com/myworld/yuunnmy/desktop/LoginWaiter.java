package com.myworld.yuunnmy.desktop;

import com.microsoft.playwright.BrowserContext;
import com.microsoft.playwright.Page;
import com.microsoft.playwright.PlaywrightException;

import java.io.PrintStream;

/**
 * @작성자 : zemnnni
 * @파일명 : LoginWaiter
 * @작성일 : 2026-12-19
 * @설명 : 사람이 열린 창에서 직접 로그인할 때까지 기다린다. 로그인 쿠키가 있는지만 보고 값은 읽지 않는다. 아이디·비밀번호를 받지 않는다.
 */
public final class LoginWaiter {

    private LoginWaiter() {
    }

    public static void waitForLogin(BrowserContext context, Page page, EditorConfig config, PrintStream out) {
        if (loggedIn(context, config)) {
            out.println("이 전용 프로필은 이미 로그인되어 있습니다.");
            return;
        }
        page.navigate(config.loginUrl);
        out.println("열린 Chrome 창에서 네이버에 직접 로그인하세요. 로그인되면 저절로 이어집니다.");
        long deadline = System.currentTimeMillis() + config.loginTimeoutMs;
        while (System.currentTimeMillis() < deadline) {
            if (page.isClosed()) {
                throw new PlaywrightException("로그인 전에 창이 닫혔습니다.");
            }
            if (loggedIn(context, config)) {
                out.println("로그인을 확인했습니다.");
                return;
            }
            page.waitForTimeout(1_000);
        }
        throw new PlaywrightException("로그인을 기다리다 시간이 지났습니다.");
    }

    static boolean loggedIn(BrowserContext context, EditorConfig config) {
        return context.cookies().stream().anyMatch(c -> config.loginCookie.equals(c.name));
    }
}
