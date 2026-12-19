package com.myworld.yuunnmy.desktop;

import java.util.List;
import java.util.Locale;
import java.util.Map;

/**
 * @작성자 : zemnnni
 * @파일명 : PublishGuard
 * @작성일 : 2026-12-19
 * @설명 : 누르거나 키를 보내기 전에 대상의 글자와 속성에 "발행"이 있으면 멈춘다. 이 도구는 발행을 절대 누르지 않는다.
 */
public final class PublishGuard {

    static final List<String> FORBIDDEN_WORDS = List.of("발행", "publish");

    private PublishGuard() {
    }

    /**
     * @param purpose 무엇을 누르려 했는지(보고용, 글 내용이 아닌 고정 이름)
     * @param text 대상과 가장 가까운 버튼·링크의 글자
     * @param attributes 대상과 가장 가까운 버튼·링크의 속성
     */
    public static void check(String purpose, String text, Map<String, String> attributes) {
        if (containsForbidden(text)) {
            throw new PublishClickRefusedException("발행으로 보이는 대상이라 누르지 않음: " + purpose + " (글자)");
        }
        if (attributes == null) {
            return;
        }
        for (Map.Entry<String, String> entry : attributes.entrySet()) {
            if (containsForbidden(entry.getKey()) || containsForbidden(entry.getValue())) {
                throw new PublishClickRefusedException(
                        "발행으로 보이는 대상이라 누르지 않음: " + purpose + " (속성 " + entry.getKey() + ")");
            }
        }
    }

    static boolean containsForbidden(String value) {
        if (value == null || value.isBlank()) {
            return false;
        }
        String lower = value.toLowerCase(Locale.ROOT);
        for (String word : FORBIDDEN_WORDS) {
            if (lower.contains(word)) {
                return true;
            }
        }
        return false;
    }
}
