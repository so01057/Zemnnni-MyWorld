package com.myworld.yuunnmy.desktop;

import java.nio.file.Path;
import java.util.regex.Pattern;

/**
 * @작성자 : zemnnni
 * @파일명 : Options
 * @작성일 : 2026-12-19
 * @설명 : 실행 인자. 블로그 아이디는 여기서 받아 주소에만 쓰고 어디에도 저장하지 않는다.
 */
public class Options {

    static final Pattern BLOG_ID = Pattern.compile("[A-Za-z0-9_-]{1,40}");
    static final int MAX_PASSES = 3;

    String blogId;
    int passes = MAX_PASSES;
    Path draft;
    Path config;
    Path profileDir;
    Path reportsDir;
    String channel = "chrome";
    boolean headless;
    boolean yes;
    boolean help;

    public static Options parse(String[] args) {
        Options o = new Options();
        for (int i = 0; i < args.length; i++) {
            String arg = args[i];
            switch (arg) {
                case "--blog-id" -> o.blogId = value(args, ++i, arg);
                case "--passes" -> o.passes = parsePasses(value(args, ++i, arg));
                case "--draft" -> o.draft = Path.of(value(args, ++i, arg));
                case "--config" -> o.config = Path.of(value(args, ++i, arg));
                case "--profile-dir" -> o.profileDir = Path.of(value(args, ++i, arg));
                case "--reports-dir" -> o.reportsDir = Path.of(value(args, ++i, arg));
                case "--channel" -> o.channel = value(args, ++i, arg);
                case "--headless" -> o.headless = true;
                case "--yes" -> o.yes = true;
                case "--help", "-h" -> o.help = true;
                default -> throw new IllegalArgumentException("모르는 인자입니다: " + arg);
            }
        }
        if (o.blogId != null) {
            requireBlogId(o.blogId);
        }
        return o;
    }

    static void requireBlogId(String blogId) {
        if (blogId == null || !BLOG_ID.matcher(blogId).matches()) {
            throw new IllegalArgumentException("블로그 아이디는 영문·숫자·_·- 40자 안이어야 합니다.");
        }
    }

    private static int parsePasses(String value) {
        int passes;
        try {
            passes = Integer.parseInt(value);
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException("--passes 는 1~" + MAX_PASSES + " 숫자입니다.", e);
        }
        if (passes < 1 || passes > MAX_PASSES) {
            throw new IllegalArgumentException("--passes 는 1~" + MAX_PASSES + " 입니다.");
        }
        return passes;
    }

    private static String value(String[] args, int index, String name) {
        if (index >= args.length || args[index].startsWith("--")) {
            throw new IllegalArgumentException(name + " 뒤에 값이 필요합니다.");
        }
        return args[index];
    }

    static String usage() {
        return """
                사용법: myworld-yuunnmy-desktop [--blog-id 아이디] [--passes 1~3] [--config 설정.json] [--draft 초안.json]
                                               [--profile-dir 폴더] [--reports-dir 폴더] [--channel chrome] [--headless] [--yes]
                  --blog-id      글쓰기 주소에만 쓴다. 없으면 실행 중에 묻는다. 저장·기록하지 않는다.
                  --passes       새 글을 몇 번 써 볼지(기본 3). 회차마다 먼저 쓰는 넣기 방법이 다르다.
                  --config       선택자·주소 일부를 덮어쓸 JSON(기본값은 앱 안 naver-editor.json).
                  --draft        지어낸 초안 JSON(기본값은 앱 안 sample-draft.json).
                  --profile-dir  전용 Chrome 프로필 폴더(기본 %LOCALAPPDATA%\\myworld-yuunnmy-desktop\\profile). 기본 Chrome 프로필은 거부한다.
                  --reports-dir  보고서를 쓸 폴더(기본 %LOCALAPPDATA%\\myworld-yuunnmy-desktop\\reports).
                  --channel      Playwright 브라우저 채널(기본 chrome, 예: msedge).
                  --headless     창 없이 연다. 사람이 로그인해야 하므로 로그인이 남은 프로필에서만 쓴다.
                  --yes          시작 전 확인을 건너뛴다.
                  --help, -h     이 안내를 보여 준다.
                종료 코드: 0 모두 임시저장, 1 실패·일부 저장, 2 발행 안전장치로 멈춤, 64 잘못된 인자·기본 Chrome 프로필.
                """;
    }
}
