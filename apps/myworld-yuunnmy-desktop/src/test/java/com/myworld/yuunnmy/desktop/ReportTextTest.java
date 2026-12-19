package com.myworld.yuunnmy.desktop;

import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertTrue;

/**
 * @작성자 : zemnnni
 * @파일명 : ReportTextTest
 * @작성일 : 2026-12-19
 * @설명 : 보고서 오류 문구 거르기.
 */
class ReportTextTest {

    @Test
    void 첫_줄만_남기고_주소와_아이디와_이메일을_가린다() {
        String raw = "Timeout navigating to https://blog.example.com/Some-Id?Redirect=Write&\nCall log:\n  <p>지어낸 글</p>";
        String cleaned = ReportText.clean(raw, "some-id");
        assertEquals("Timeout navigating to [주소]", cleaned);
        assertEquals("[아이디] 창 [이메일]", ReportText.clean("SOME-ID 창 a.b@example.com", "some-id"));
        assertEquals("blog [주소] 실패", ReportText.clean("blog blog.naver.com/x 실패", null));
    }

    @Test
    void 비었으면_null_길면_자른다() {
        assertNull(ReportText.clean("  ", "x"));
        String cleaned = ReportText.clean("가".repeat(500), null);
        assertEquals(ReportText.MAX_LENGTH, cleaned.length());
        String control = ReportText.clean("a\tb\u0007c", null);
        assertFalse(control.contains("\t"));
        assertTrue(control.startsWith("a b"));
    }
}
