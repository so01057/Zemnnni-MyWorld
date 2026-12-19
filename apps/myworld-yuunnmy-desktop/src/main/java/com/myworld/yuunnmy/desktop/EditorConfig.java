package com.myworld.yuunnmy.desktop;

import com.google.gson.Gson;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;

import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.Reader;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Map;

/**
 * @작성자 : zemnnni
 * @파일명 : EditorConfig
 * @작성일 : 2026-12-19
 * @설명 : 네이버 에디터 주소·선택자 설정. 기본값은 naver-editor.json, 사람이 --config 파일로 몇 칸만 덮어쓸 수 있다(다시 빌드하지 않고 선택자를 고치려고).
 */
public class EditorConfig {

    static final String DEFAULT_RESOURCE = "/naver-editor.json";

    String loginUrl;
    String loginCookie;
    String writeUrl;
    List<String> popupCloseButtons;
    String title;
    String component;
    String paragraph;
    Map<String, String> componentTypes;
    String imageButton;
    String fileInput;
    String dividerButton;
    String quoteButton;
    String saveButton;
    String saveConfirmPattern;
    long editorTimeoutMs;
    long loginTimeoutMs;
    long imageTimeoutMs;
    long settleMs;

    public static EditorConfig load(Path overridePath) throws IOException {
        JsonObject merged;
        try (InputStream in = EditorConfig.class.getResourceAsStream(DEFAULT_RESOURCE)) {
            if (in == null) {
                throw new IOException("기본 설정 " + DEFAULT_RESOURCE + " 이 없습니다.");
            }
            merged = JsonParser.parseReader(new InputStreamReader(in, StandardCharsets.UTF_8)).getAsJsonObject();
        }
        if (overridePath != null) {
            try (Reader reader = Files.newBufferedReader(overridePath, StandardCharsets.UTF_8)) {
                JsonObject override = JsonParser.parseReader(reader).getAsJsonObject();
                for (Map.Entry<String, JsonElement> entry : override.entrySet()) {
                    merged.add(entry.getKey(), entry.getValue());
                }
            }
        }
        return new Gson().fromJson(merged, EditorConfig.class);
    }

    public String writeUrlFor(String blogId) {
        return writeUrl.replace("{blogId}", blogId);
    }
}
