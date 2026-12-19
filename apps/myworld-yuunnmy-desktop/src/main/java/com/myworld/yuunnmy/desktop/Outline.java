package com.myworld.yuunnmy.desktop;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;

/**
 * @작성자 : zemnnni
 * @파일명 : Outline
 * @작성일 : 2026-12-19
 * @설명 : 에디터 본문의 컴포넌트 모양(종류, 문단 글자, 사진 수). 넣기 전후를 비교해 순서·줄바꿈·사진 위치를 본다. 보고서에는 글자를 남기지 않는다.
 */
public record Outline(List<Component> components) {

    /**
     * @설명 : 컴포넌트 하나.
     */
    public record Component(String type, List<String> paragraphs, int images, List<String> formats) {

        public Component(String type, List<String> paragraphs, int images) {
            this(type, paragraphs, images, List.of());
        }

        boolean isEmpty() {
            if (images > 0) {
                return false;
            }
            if (!"text".equals(type) && !"other".equals(type)) {
                return false;
            }
            for (String p : paragraphs) {
                if (!p.isBlank()) {
                    return false;
                }
            }
            return true;
        }
    }

    @SuppressWarnings("unchecked")
    static Outline from(Object raw) {
        List<Component> list = new ArrayList<>();
        if (raw instanceof List<?> items) {
            for (Object item : items) {
                Map<String, Object> map = (Map<String, Object>) item;
                List<String> paragraphs = new ArrayList<>();
                Object rawParagraphs = map.get("paragraphs");
                if (rawParagraphs instanceof List<?> ps) {
                    for (Object p : ps) {
                        paragraphs.add(String.valueOf(p));
                    }
                }
                List<String> formats = new ArrayList<>();
                if (map.get("formats") instanceof List<?> fs) {
                    for (Object f : fs) {
                        formats.add(String.valueOf(f));
                    }
                }
                Object images = map.get("images");
                list.add(new Component(String.valueOf(map.get("type")), paragraphs,
                        images instanceof Number n ? n.intValue() : 0, formats));
            }
        }
        return new Outline(list);
    }

    public List<Component> nonEmpty() {
        return components.stream().filter(c -> !c.isEmpty()).toList();
    }

    public int count(String type) {
        return (int) components.stream().filter(c -> type.equals(c.type())).count();
    }

    public String lastNonEmptyType() {
        List<Component> list = nonEmpty();
        return list.isEmpty() ? null : list.get(list.size() - 1).type();
    }

    /** 글이 들어가는 컴포넌트의 줄을 순서대로. 사진·구분선 안 글(캡션)은 뺀다. */
    public List<String> lines() {
        List<String> lines = new ArrayList<>();
        for (Component c : components) {
            if ("image".equals(c.type()) || "divider".equals(c.type())) {
                continue;
            }
            for (String paragraph : c.paragraphs()) {
                for (String line : paragraph.split("\n")) {
                    String trimmed = line.replaceAll("\\s+", " ").trim();
                    if (!trimmed.isEmpty()) {
                        lines.add(trimmed);
                    }
                }
            }
        }
        return lines;
    }

    /** from 번째 컴포넌트부터 끝까지 보인 서식(bold, color, align:*) 합. */
    public Set<String> formatsFrom(int from) {
        Set<String> formats = new TreeSet<>();
        for (int i = Math.max(0, from); i < components.size(); i++) {
            formats.addAll(components.get(i).formats());
        }
        return formats;
    }

    /** 이어진 text 는 하나로 접은 종류 순서. */
    public List<String> collapsedTypes() {
        return collapse(nonEmpty().stream().map(Component::type).toList());
    }

    static List<String> collapse(List<String> types) {
        List<String> result = new ArrayList<>();
        for (String type : types) {
            if ("text".equals(type) && !result.isEmpty() && "text".equals(result.get(result.size() - 1))) {
                continue;
            }
            result.add(type);
        }
        return result;
    }
}
