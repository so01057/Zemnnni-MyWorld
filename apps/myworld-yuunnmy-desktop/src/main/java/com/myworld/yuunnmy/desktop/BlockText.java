package com.myworld.yuunnmy.desktop;

import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * @작성자 : zemnnni
 * @파일명 : BlockText
 * @작성일 : 2026-12-19
 * @설명 : 블록을 에디터에 넣을 HTML·글자와, 넣은 뒤 비교할 줄 목록으로 바꾼다. 허용 서식(p, b, strong, br, span)만 다룬다.
 */
public final class BlockText {

    private static final Pattern PARAGRAPH = Pattern.compile("(?is)<p\\b[^>]*>(.*?)</p>");
    private static final Pattern BREAK = Pattern.compile("(?i)<br\\s*/?>");
    private static final Pattern TAG = Pattern.compile("(?s)<[^>]*>");

    private BlockText() {
    }

    /**
     * 문단마다 줄 목록. 문단 사이는 Enter, 문단 안 br 은 Shift+Enter 로 친다.
     */
    public static List<List<String>> paragraphs(Draft.Block block) {
        List<List<String>> result = new ArrayList<>();
        switch (block.type()) {
            case "text" -> {
                Matcher m = PARAGRAPH.matcher(block.html());
                boolean found = false;
                while (m.find()) {
                    found = true;
                    addParagraph(result, m.group(1));
                }
                if (!found) {
                    addParagraph(result, block.html());
                }
            }
            case "quote", "heading" -> result.add(List.of(block.text().trim()));
            default -> {
            }
        }
        return result;
    }

    /** 비교용: 문단·줄바꿈을 모두 줄 하나씩 편 목록. */
    public static List<String> lines(Draft.Block block) {
        List<String> lines = new ArrayList<>();
        for (List<String> paragraph : paragraphs(block)) {
            lines.addAll(paragraph);
        }
        return lines;
    }

    public static String plainText(Draft.Block block) {
        return String.join("\n", lines(block));
    }

    private static final Pattern ALIGN = Pattern.compile("(?i)text-align\\s*:\\s*(center|right|justify)");
    private static final Pattern BOLD = Pattern.compile("(?i)<(b|strong)\\b");
    private static final Pattern COLOR = Pattern.compile("(?i)<span\\b[^>]*\\bstyle\\s*=\\s*\"[^\"]*\\bcolor\\s*:");

    /** 글 블록 HTML 이 요구하는 서식 이름(bold, color, align:*). 보고서에는 이 이름만 남긴다. */
    public static Set<String> formats(Draft.Block block) {
        Set<String> formats = new TreeSet<>();
        if (!"text".equals(block.type())) {
            return formats;
        }
        String html = block.html();
        Matcher align = ALIGN.matcher(html);
        while (align.find()) {
            formats.add("align:" + align.group(1).toLowerCase());
        }
        if (BOLD.matcher(html).find()) {
            formats.add("bold");
        }
        if (COLOR.matcher(html).find()) {
            formats.add("color");
        }
        return formats;
    }

    public static String html(Draft.Block block) {
        return switch (block.type()) {
            case "text" -> block.html();
            case "heading" -> "<h3>" + escape(block.text()) + "</h3>";
            case "quote" -> "<blockquote><p>" + escape(block.text()) + "</p></blockquote>";
            case "divider" -> "<hr>";
            default -> "";
        };
    }

    static String escape(String text) {
        return text.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;").replace("\"", "&quot;");
    }

    static String unescape(String text) {
        return text.replace("&nbsp;", " ").replace("&lt;", "<").replace("&gt;", ">")
                .replace("&quot;", "\"").replace("&#39;", "'").replace("&amp;", "&");
    }

    private static void addParagraph(List<List<String>> result, String inner) {
        List<String> lines = new ArrayList<>();
        for (String piece : BREAK.split(inner, -1)) {
            String line = unescape(TAG.matcher(piece).replaceAll("")).replaceAll("\\s+", " ").trim();
            if (!line.isEmpty()) {
                lines.add(line);
            }
        }
        if (!lines.isEmpty()) {
            result.add(lines);
        }
    }
}
