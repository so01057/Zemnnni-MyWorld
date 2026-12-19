package com.myworld.yuunnmy.desktop;

import java.util.ArrayList;
import java.util.List;

/**
 * @작성자 : zemnnni
 * @파일명 : InsertMethod
 * @작성일 : 2026-12-19
 * @설명 : 블록을 에디터에 넣는 방법. 블록 종류마다 두세 가지를 시험한다.
 */
public enum InsertMethod {
    CLIPBOARD_PASTE("클립보드 HTML 붙여넣기(Ctrl+V)"),
    PASTE_EVENT("paste 이벤트 직접 보내기"),
    KEYBOARD("키 입력"),
    TOOLBAR("에디터 버튼"),
    FILE_CHOOSER("사진 버튼 + 파일 선택 창(setFiles)"),
    FILE_INPUT("파일 입력에 바로 setInputFiles"),
    IMAGE_PASTE_EVENT("사진 파일 paste 이벤트");

    private final String label;

    InsertMethod(String label) {
        this.label = label;
    }

    public String label() {
        return label;
    }

    public static List<InsertMethod> forType(String type) {
        return switch (type) {
            case "text", "heading" -> List.of(CLIPBOARD_PASTE, PASTE_EVENT, KEYBOARD);
            case "quote" -> List.of(TOOLBAR, CLIPBOARD_PASTE, PASTE_EVENT);
            case "divider" -> List.of(TOOLBAR, CLIPBOARD_PASTE);
            case "image" -> List.of(FILE_CHOOSER, FILE_INPUT, IMAGE_PASTE_EVENT);
            default -> List.of();
        };
    }

    /**
     * 회차(1부터)마다 먼저 쓸 방법을 바꾸고, 나머지는 그 방법이 아무것도 못 넣었을 때 이어서 쓴다.
     */
    public static List<InsertMethod> orderForPass(String type, int pass) {
        List<InsertMethod> all = forType(type);
        if (all.isEmpty()) {
            return all;
        }
        InsertMethod first = all.get(Math.min(pass - 1, all.size() - 1));
        List<InsertMethod> ordered = new ArrayList<>();
        ordered.add(first);
        for (InsertMethod method : all) {
            if (method != first) {
                ordered.add(method);
            }
        }
        return ordered;
    }
}
