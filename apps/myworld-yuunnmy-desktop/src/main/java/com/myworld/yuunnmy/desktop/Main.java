package com.myworld.yuunnmy.desktop;

import com.microsoft.playwright.BrowserContext;
import com.microsoft.playwright.Playwright;
import com.microsoft.playwright.PlaywrightException;

import java.io.BufferedReader;
import java.io.Console;
import java.io.IOException;
import java.io.InputStreamReader;
import java.io.PrintStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.LocalDateTime;
import java.time.format.DateTimeFormatter;
import java.util.Map;

/**
 * @작성자 : zemnnni
 * @파일명 : Main
 * @작성일 : 2026-12-19
 * @설명 : 네이버 에디터 붙여넣기 시험 도구 시작점. 전용 Chrome 프로필을 열고, 사람이 로그인하면 지어낸 초안을 넣고 임시저장만 한다.
 */
public final class Main {

    static final int EXIT_OK = 0;
    static final int EXIT_FAILED = 1;
    static final int EXIT_STOPPED = 2;
    static final int EXIT_USAGE = 64;

    private static BufferedReader stdin;

    private Main() {
    }

    public static void main(String[] args) {
        int code = run(args, System.out);
        pauseIfConsole();
        System.exit(code);
    }

    static int run(String[] args, PrintStream out) {
        Options options;
        try {
            options = Options.parse(args);
        } catch (IllegalArgumentException e) {
            out.println(e.getMessage());
            out.println(Options.usage());
            return EXIT_USAGE;
        }
        if (options.help) {
            out.println(Options.usage());
            return EXIT_OK;
        }

        AppPaths paths = AppPaths.fromEnvironment(System.getenv(), System.getProperty("user.home"));
        Path profile = options.profileDir != null ? options.profileDir : paths.profileDir();
        Path reportsRoot = options.reportsDir != null ? options.reportsDir : paths.reportsDir();
        Path reportDir = reportsRoot.resolve(LocalDateTime.now().format(DateTimeFormatter.ofPattern("yyyyMMdd-HHmmss")));

        out.println("네이버 에디터 붙여넣기 시험 도구 " + appVersion());
        out.println("새 글 " + options.passes + "개에 지어낸 초안을 넣고 각각 임시저장합니다. 발행은 누르지 않습니다.");
        out.println("전용 Chrome 프로필: " + profile);
        out.println("보고서 폴더: " + reportDir);

        String blogId = options.blogId;
        try {
            paths.requireDedicatedProfile(profile);
            if (blogId == null) {
                blogId = ask("블로그 아이디(주소에만 쓰고 저장하지 않음): ");
                Options.requireBlogId(blogId);
            }
            if (!options.yes) {
                ask("시작하려면 Enter 를 누르세요. 그동안 클립보드를 씁니다.");
            }
        } catch (IllegalArgumentException | IOException e) {
            out.println(e.getMessage());
            return EXIT_USAGE;
        }

        TrialReport report = new TrialReport();
        int code;
        try {
            EditorConfig config = EditorConfig.load(options.config);
            Draft draft = DraftLoader.load(options.draft);
            Path photoDir = Files.createTempDirectory("myworld-yuunnmy-photos");
            try {
                Map<String, Path> photos = SamplePhotos.write(draft, photoDir);
                try (Playwright playwright = BrowserSession.playwright();
                     BrowserContext context = BrowserSession.open(playwright, paths, profile, options.channel, options.headless)) {
                    new TrialRunner(context, config, draft, photos, reportDir, blogId, out)
                            .run(options.passes, appVersion(), report);
                }
            } finally {
                SamplePhotos.delete(photoDir);
            }
            code = TrialRunner.RESULT_SAVED.equals(report.result) ? EXIT_OK : EXIT_FAILED;
        } catch (PublishClickRefusedException e) {
            out.println("멈춤: " + e.getMessage());
            code = EXIT_STOPPED;
        } catch (IOException | IllegalArgumentException | PlaywrightException e) {
            report.result = report.result == null ? TrialRunner.RESULT_FAILED : report.result;
            report.error = ReportText.clean(e.getMessage(), blogId);
            out.println("실패: " + report.error);
            code = EXIT_FAILED;
        }

        try {
            ReportWriter.write(report, reportDir);
            out.println("보고서: " + reportDir.resolve("report.txt"));
        } catch (IOException e) {
            out.println("보고서를 쓰지 못했습니다: " + e.getClass().getSimpleName());
            code = EXIT_FAILED;
        }
        return code;
    }

    static String appVersion() {
        String version = Main.class.getPackage().getImplementationVersion();
        return version == null ? "dev" : version;
    }

    private static String ask(String prompt) throws IOException {
        Console console = System.console();
        if (console != null) {
            String line = console.readLine("%s", prompt);
            return line == null ? "" : line.trim();
        }
        System.out.print(prompt);
        System.out.flush();
        if (stdin == null) {
            stdin = new BufferedReader(new InputStreamReader(System.in));
        }
        String line = stdin.readLine();
        return line == null ? "" : line.trim();
    }

    private static void pauseIfConsole() {
        Console console = System.console();
        if (console != null) {
            console.readLine("%s", "닫으려면 Enter 를 누르세요.");
        }
    }
}
