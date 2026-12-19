package com.myworld.yuunnmy.desktop;

import java.util.Locale;
import java.util.regex.Pattern;

/**
 * @작성자 : zemnnni
 * @파일명 : ReportText
 * @작성일 : 2026-12-19
 * @설명 : 보고서에 남길 오류 문구를 거른다. 첫 줄만(Playwright call log 에는 요소 HTML 이 들어 글 내용이 샌다), 주소·이메일·블로그 아이디를 가린다.
 */
public final class ReportText {

    static final int MAX_LENGTH = 300;
    private static final Pattern URL = Pattern.compile("(?i)\\b[a-z][a-z0-9+.-]*://\\S+|\\bwww\\.\\S+|\\b[a-z0-9-]+(\\.[a-z0-9-]+)*\\.(com|net|kr|io|org)(/\\S*)?");
    private static final Pattern EMAIL = Pattern.compile("[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\\.[A-Za-z]{2,}");
    private static final Pattern CONTROL = Pattern.compile("\\p{Cntrl}");

    private ReportText() {
    }

    public static String clean(String message, String blogId) {
        if (message == null || message.isBlank()) {
            return null;
        }
        String text = message.strip();
        int newline = text.indexOf('\n');
        if (newline >= 0) {
            text = text.substring(0, newline);
        }
        text = EMAIL.matcher(text).replaceAll("[이메일]");
        text = URL.matcher(text).replaceAll("[주소]");
        if (blogId != null && !blogId.isBlank()) {
            text = Pattern.compile(Pattern.quote(blogId.toLowerCase(Locale.ROOT)), Pattern.CASE_INSENSITIVE)
                    .matcher(text).replaceAll("[아이디]");
        }
        text = CONTROL.matcher(text).replaceAll(" ").strip();
        if (text.length() > MAX_LENGTH) {
            text = text.substring(0, MAX_LENGTH);
        }
        return text;
    }
}
