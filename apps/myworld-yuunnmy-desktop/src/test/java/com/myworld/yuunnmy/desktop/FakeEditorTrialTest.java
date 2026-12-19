package com.myworld.yuunnmy.desktop;

import com.microsoft.playwright.BrowserContext;
import com.microsoft.playwright.Frame;
import com.microsoft.playwright.Locator;
import com.microsoft.playwright.Page;
import com.microsoft.playwright.Playwright;
import com.microsoft.playwright.PlaywrightException;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNotEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.junit.jupiter.api.Assumptions.assumeTrue;

/**
 * @작성자 : zemnnni
 * @파일명 : FakeEditorTrialTest
 * @작성일 : 2026-12-19
 * @설명 : 로컬 가짜 에디터로 넣기·임시저장·발행 안전장치를 본다. 실제 네이버에는 접속하지 않는다. 설치된 Chrome 이 없으면 건너뛴다.
 */
class FakeEditorTrialTest {

    static final String BLOG_ID = "fake-blog-id";

    static FakeNaverServer server;
    static Playwright playwright;

    @TempDir
    Path temp;

    @BeforeAll
    static void startServer() throws IOException {
        server = new FakeNaverServer();
        playwright = BrowserSession.playwright();
    }

    @AfterAll
    static void stopServer() {
        if (playwright != null) {
            playwright.close();
        }
        if (server != null) {
            server.close();
        }
    }

    @Test
    void 세_회차_모두_넣고_임시저장하고_발행은_누르지_않는다() throws IOException {
        int publishedBefore = server.published.get();
        int savedBefore = server.saved.get();
        Draft draft = DraftLoader.load(null);
        Path reportDir = temp.resolve("report");
        TrialReport report = new TrialReport();

        try (BrowserContext context = openBrowser()) {
            Map<String, Path> photos = SamplePhotos.write(draft, temp.resolve("photos"));
            new TrialRunner(context, fakeConfig(null), draft, photos, reportDir, BLOG_ID, quiet())
                    .run(3, "test", report);
        }
        ReportWriter.write(report, reportDir);
        Files.createDirectories(Path.of("build"));
        Files.copy(reportDir.resolve("report.txt"), Path.of("build", "fake-editor-report.txt"),
                java.nio.file.StandardCopyOption.REPLACE_EXISTING);

        assertEquals(TrialRunner.RESULT_SAVED, report.result, report.error);
        assertEquals(savedBefore + 3, server.saved.get());
        assertEquals(publishedBefore, server.published.get());

        TrialReport.Pass first = report.passes.get(0);
        assertTrue(first.titleOk);
        assertEquals(draft.blocks().size(), first.blocks.size());
        for (TrialReport.BlockResult block : first.blocks) {
            assertTrue(block.success, "회차 1 블록 " + block.index + " " + block.type);
        }
        assertEquals(Boolean.TRUE, first.orderKept);
        assertEquals(Boolean.TRUE, first.blocks.get(3).attempts.get(0).lineBreaksKept);
        assertEquals(Boolean.TRUE, first.blocks.get(0).attempts.get(0).formatKept);
        assertEquals(Boolean.TRUE, first.blocks.get(3).attempts.get(0).formatKept);
        TrialReport.Attempt typed = report.passes.get(2).blocks.get(0).attempts.get(0);
        assertEquals(Boolean.FALSE, typed.formatKept);
        assertEquals(List.of("align:center", "bold"), typed.formatsMissing);

        assertEquals(InsertMethod.CLIPBOARD_PASTE.name(), first.blocks.get(0).attempts.get(0).method);
        assertEquals(InsertMethod.PASTE_EVENT.name(), report.passes.get(1).blocks.get(0).attempts.get(0).method);
        assertEquals(InsertMethod.KEYBOARD.name(), report.passes.get(2).blocks.get(0).attempts.get(0).method);
        assertEquals(InsertMethod.FILE_INPUT.name(), report.passes.get(1).blocks.get(1).attempts.get(0).method);
        assertEquals(InsertMethod.IMAGE_PASTE_EVENT.name(), report.passes.get(2).blocks.get(1).attempts.get(0).method);
        for (TrialReport.Pass pass : report.passes) {
            assertTrue(pass.saved, "회차 " + pass.pass + " 임시저장");
            for (TrialReport.BlockResult block : pass.blocks) {
                if (!"heading".equals(block.type)) {
                    assertTrue(block.success, "회차 " + pass.pass + " 블록 " + block.index + " " + block.type);
                }
            }
        }

        assertNoPrivateText(reportDir, draft);
    }

    @Test
    void 저장_선택자가_발행_버튼을_가리키면_멈추고_누르지_않는다() throws IOException {
        int publishedBefore = server.published.get();
        Path override = temp.resolve("override.json");
        Files.writeString(override, "{\"saveButton\": \"button[class*=publish_btn]\"}");
        Draft draft = DraftLoader.load(null);
        TrialReport report = new TrialReport();

        try (BrowserContext context = openBrowser()) {
            Map<String, Path> photos = SamplePhotos.write(draft, temp.resolve("photos"));
            TrialRunner runner = new TrialRunner(context, fakeConfig(override), draft, photos, temp, BLOG_ID, quiet());
            assertThrows(PublishClickRefusedException.class, () -> runner.run(1, "test", report));
        }
        assertEquals(TrialRunner.RESULT_STOPPED, report.result);
        assertEquals(publishedBefore, server.published.get());

        assertEquals(1, report.passes.size(), "멈춘 회차도 보고서에 남는다");
        TrialReport.Pass stopped = report.passes.get(0);
        assertTrue(stopped.stoppedByGuard);
        assertEquals(draft.blocks().size(), stopped.blocks.size(), "멈추기 전까지의 블록 결과");
        assertTrue(report.error.contains("발행"), report.error);
        Path reportDir = temp.resolve("stopped-report");
        ReportWriter.write(report, reportDir);
        String txt = Files.readString(reportDir.resolve("report.txt"));
        assertTrue(txt.contains(TrialRunner.RESULT_STOPPED) && txt.contains("멈춘 이유: " + report.error), txt);
        assertTrue(Files.readString(reportDir.resolve("report.json")).contains("\"stoppedByGuard\": true"));
        assertNoPrivateText(reportDir, draft);
    }

    @Test
    void 발행_버튼_클릭과_발행_버튼에_포커스된_Enter_를_막는다() throws IOException {
        int publishedBefore = server.published.get();
        try (BrowserContext context = openBrowser()) {
            Page page = context.newPage();
            page.navigate(server.base() + "/editor");
            Frame frame = page.mainFrame();
            Locator publish = page.locator("button.publish_btn__fake");
            assertThrows(PublishClickRefusedException.class, () -> SafeActions.click(publish, "시험"));

            page.evaluate("() => document.querySelector('button.publish_btn__fake').innerHTML = '<span id=inner>올리기</span>'");
            assertThrows(PublishClickRefusedException.class, () -> SafeActions.click(page.locator("#inner"), "안쪽 글자"));

            publish.focus();
            assertThrows(PublishClickRefusedException.class, () -> SafeActions.press(page, List.of(frame), "Enter"));
            page.waitForTimeout(300);
        }
        assertEquals(publishedBefore, server.published.get());
    }

    @Test
    void 전용_프로필은_기본_Chrome_프로필과_다르다() {
        AppPaths paths = AppPaths.fromEnvironment(Map.of("LOCALAPPDATA", temp.toString()), temp.toString());
        assertNotEquals(paths.defaultChromeUserData(), paths.profileDir());
        assertThrows(IllegalArgumentException.class, () -> BrowserSession.open(playwright, paths,
                paths.defaultChromeUserData().resolve("Default"), "chrome", true));
    }

    private BrowserContext openBrowser() throws IOException {
        AppPaths paths = AppPaths.fromEnvironment(Map.of("LOCALAPPDATA", temp.toString()), temp.toString());
        try {
            return BrowserSession.open(playwright, paths, paths.profileDir(), "chrome", true);
        } catch (PlaywrightException e) {
            assumeTrue(false, "설치된 Chrome 이 없어 건너뜀: " + e.getMessage().lines().findFirst().orElse(""));
            throw e;
        }
    }

    private static EditorConfig fakeConfig(Path override) throws IOException {
        Path merged = Files.createTempFile("fake-editor", ".json");
        String extra = override == null ? "" : Files.readString(override).trim().replaceFirst("^\\{", "").replaceFirst("}$", "");
        Files.writeString(merged, "{"
                + "\"loginUrl\": \"" + server.base() + "/login\","
                + "\"loginCookie\": \"" + FakeNaverServer.LOGIN_COOKIE + "\","
                + "\"writeUrl\": \"" + server.base() + "/write?blog={blogId}\","
                + "\"loginTimeoutMs\": 10000, \"editorTimeoutMs\": 10000, \"imageTimeoutMs\": 5000, \"settleMs\": 150"
                + (extra.isBlank() ? "" : "," + extra)
                + "}", StandardCharsets.UTF_8);
        try {
            return EditorConfig.load(merged);
        } finally {
            Files.deleteIfExists(merged);
        }
    }

    private static PrintStream quiet() {
        return new PrintStream(new ByteArrayOutputStream(), true, StandardCharsets.UTF_8);
    }

    private static void assertNoPrivateText(Path reportDir, Draft draft) throws IOException {
        String json = Files.readString(reportDir.resolve("report.json"));
        String txt = Files.readString(reportDir.resolve("report.txt"));
        for (String body : List.of(json, txt)) {
            assertFalse(body.contains(BLOG_ID), "보고서에 블로그 아이디");
            assertFalse(body.contains(draft.title()), "보고서에 제목");
            assertFalse(body.contains("127.0.0.1"), "보고서에 주소");
            for (Draft.Block block : draft.blocks()) {
                for (String line : BlockText.lines(block)) {
                    assertFalse(body.contains(line), "보고서에 글 내용");
                }
            }
        }
    }
}
