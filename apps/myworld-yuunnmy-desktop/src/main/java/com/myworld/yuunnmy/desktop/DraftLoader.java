package com.myworld.yuunnmy.desktop;

import com.google.gson.Gson;
import com.google.gson.JsonParseException;

import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.Reader;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.HashSet;
import java.util.List;
import java.util.Set;

/**
 * @작성자 : zemnnni
 * @파일명 : DraftLoader
 * @작성일 : 2026-12-19
 * @설명 : 지어낸 초안 JSON 을 읽고 블록 포맷을 검사한다. 이번 시험은 MyWorld API 를 부르지 않는다.
 */
public final class DraftLoader {

    static final String SAMPLE_RESOURCE = "/sample-draft.json";
    static final Set<String> TYPES = Set.of("text", "image", "quote", "heading", "divider");

    private DraftLoader() {
    }

    public static Draft load(Path path) throws IOException {
        if (path != null) {
            try (Reader reader = Files.newBufferedReader(path, StandardCharsets.UTF_8)) {
                return parse(reader);
            }
        }
        try (InputStream in = DraftLoader.class.getResourceAsStream(SAMPLE_RESOURCE)) {
            if (in == null) {
                throw new IOException("지어낸 초안 " + SAMPLE_RESOURCE + " 이 없습니다.");
            }
            return parse(new InputStreamReader(in, StandardCharsets.UTF_8));
        }
    }

    static Draft parse(Reader reader) throws IOException {
        Draft draft;
        try {
            draft = new Gson().fromJson(reader, Draft.class);
        } catch (JsonParseException e) {
            throw new IOException("초안 JSON 을 읽지 못했습니다: " + e.getClass().getSimpleName(), e);
        }
        validate(draft);
        return draft;
    }

    static void validate(Draft draft) throws IOException {
        if (draft == null || draft.title() == null || draft.title().isBlank()) {
            throw new IOException("초안에 제목이 없습니다.");
        }
        List<Draft.Block> blocks = draft.blocks();
        if (blocks == null || blocks.isEmpty()) {
            throw new IOException("초안에 블록이 없습니다.");
        }
        Set<String> files = new HashSet<>();
        for (int i = 0; i < blocks.size(); i++) {
            Draft.Block block = blocks.get(i);
            int number = i + 1;
            if (block == null || !TYPES.contains(block.type())) {
                throw new IOException("블록 " + number + " 의 종류를 모릅니다.");
            }
            switch (block.type()) {
                case "text" -> requireValue(block.html(), number, "html");
                case "quote", "heading" -> requireValue(block.text(), number, "text");
                case "image" -> {
                    requireValue(block.file(), number, "file");
                    if (!block.file().matches("[A-Za-z0-9_.-]+\\.(jpg|jpeg|png)")) {
                        throw new IOException("블록 " + number + " 의 사진 이름은 영문·숫자와 .jpg/.png 여야 합니다.");
                    }
                    if (!files.add(block.file())) {
                        throw new IOException("블록 " + number + " 의 사진을 두 번 씁니다.");
                    }
                }
                default -> {
                }
            }
        }
    }

    private static void requireValue(String value, int number, String field) throws IOException {
        if (value == null || value.isBlank()) {
            throw new IOException("블록 " + number + " 에 " + field + " 가 없습니다.");
        }
    }
}
