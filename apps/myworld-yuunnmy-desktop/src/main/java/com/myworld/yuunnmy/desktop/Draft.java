package com.myworld.yuunnmy.desktop;

import java.util.List;

/**
 * @작성자 : zemnnni
 * @파일명 : Draft
 * @작성일 : 2026-12-19
 * @설명 : 초안 블록 포맷(docs/reference/services/yuunnmy.md "블록 포맷")과 같은 모양.
 */
public record Draft(String reviewId, String title, List<Block> blocks) {

    /**
     * @설명 : 블록 하나. type 은 text·image·quote·heading·divider 다섯 가지.
     */
    public record Block(String type, String html, String file, String text) {
    }
}
