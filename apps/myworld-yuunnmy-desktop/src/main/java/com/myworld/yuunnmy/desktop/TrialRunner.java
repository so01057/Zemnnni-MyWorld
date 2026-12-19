package com.myworld.yuunnmy.desktop;

import com.microsoft.playwright.BrowserContext;
import com.microsoft.playwright.Page;
import com.microsoft.playwright.PlaywrightException;

import java.io.IOException;
import java.io.PrintStream;
import java.nio.file.Path;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;

/**
 * @작성자 : zemnnni
 * @파일명 : TrialRunner
 * @작성일 : 2026-12-19
 * @설명 : 로그인을 기다린 뒤 회차마다 새 글쓰기 창에 초안을 넣고 임시저장한다. 회차마다 먼저 쓰는 넣기 방법이 다르다. 발행은 누르지 않는다.
 */
public class TrialRunner {

    public static final String RESULT_SAVED = "SAVED";
    public static final String RESULT_PARTIAL = "PARTIAL";
    public static final String RESULT_FAILED = "FAILED";
    public static final String RESULT_STOPPED = "STOPPED_BY_GUARD";

    private final BrowserContext context;
    private final EditorConfig config;
    private final Draft draft;
    private final Map<String, Path> photos;
    private final Path reportDir;
    private final String blogId;
    private final PrintStream out;

    public TrialRunner(BrowserContext context, EditorConfig config, Draft draft, Map<String, Path> photos,
                       Path reportDir, String blogId, PrintStream out) {
        this.context = context;
        this.config = config;
        this.draft = draft;
        this.photos = photos;
        this.reportDir = reportDir;
        this.blogId = blogId;
        this.out = out;
    }

    /**
     * 보고서는 발행 안전장치에 걸려도 채워서 돌려준다. 그때는 report.result 가 STOPPED_BY_GUARD, report.error 가 멈춘 이유이고,
     * 멈춘 회차도 그때까지의 블록 결과와 함께 report.passes 에 남긴 뒤 예외를 다시 던진다.
     */
    public TrialReport run(int passes, String appVersion, TrialReport report) {
        report.appVersion = appVersion;
        report.startedAt = OffsetDateTime.now().toString();
        report.blockCount = draft.blocks().size();
        Page page = context.pages().isEmpty() ? context.newPage() : context.pages().get(0);
        try {
            LoginWaiter.waitForLogin(context, page, config, out);
            for (int p = 1; p <= passes; p++) {
                out.println("회차 " + p + "/" + passes + ": 새 글쓰기 창에 초안을 넣습니다.");
                TrialReport.Pass pass = new TrialReport.Pass();
                pass.pass = p;
                report.passes.add(pass);
                runPass(page, pass);
                out.println("회차 " + p + " 임시저장: " + (pass.saved ? "됨" : "확인 못 함"));
            }
            long saved = report.passes.stream().filter(x -> x.saved).count();
            report.result = saved == passes ? RESULT_SAVED : saved == 0 ? RESULT_FAILED : RESULT_PARTIAL;
        } catch (PublishClickRefusedException e) {
            report.result = RESULT_STOPPED;
            report.error = ReportText.clean(e.getMessage(), blogId);
            TrialReport.Pass stopped = report.passes.isEmpty() ? null : report.passes.get(report.passes.size() - 1);
            if (stopped != null) {
                stopped.stoppedByGuard = true;
                stopped.error = report.error;
            }
            screenshot(page, "stopped-publish-guard.png", stopped);
            throw e;
        } catch (PlaywrightException e) {
            report.result = RESULT_FAILED;
            report.error = ReportText.clean(e.getMessage(), blogId);
            screenshot(page, "failed.png", null);
        } finally {
            report.finishedAt = OffsetDateTime.now().toString();
        }
        return report;
    }

    /**
     * 결과는 받은 pass 에 바로 채운다. 발행 안전장치 예외가 나도 그때까지의 블록 결과가 pass 에 남는다.
     */
    void runPass(Page page, TrialReport.Pass pass) {
        int passNumber = pass.pass;
        EditorPage editor;
        try {
            editor = EditorPage.open(page, config, config.writeUrlFor(blogId));
            page.waitForTimeout(config.settleMs);
            editor.dismissPopups();
        } catch (PlaywrightException e) {
            pass.error = ReportText.clean(e.getMessage(), blogId);
            screenshot(page, "fail-p" + passNumber + "-open.png", pass);
            return;
        }

        long start = System.nanoTime();
        try {
            editor.typeTitle(draft.title());
            pass.titleOk = draft.title().trim().equals(editor.titleText());
        } catch (PlaywrightException e) {
            pass.error = ReportText.clean(e.getMessage(), blogId);
            screenshot(page, "fail-p" + passNumber + "-title.png", pass);
        }
        pass.titleMillis = millisSince(start);

        List<Draft.Block> blocks = draft.blocks();
        for (int i = 0; i < blocks.size(); i++) {
            TrialReport.BlockResult result = new TrialReport.BlockResult();
            pass.blocks.add(result);
            insertBlock(editor, blocks.get(i), i + 1, passNumber, result);
            if (!result.success) {
                screenshot(page, String.format("fail-p%d-b%02d.png", passNumber, i + 1), pass);
            }
        }

        try {
            pass.orderKept = editor.outline().collapsedTypes().equals(expectedTypes());
        } catch (PlaywrightException e) {
            pass.orderKept = null;
        }

        start = System.nanoTime();
        try {
            pass.saved = save(editor);
        } catch (PlaywrightException e) {
            pass.error = ReportText.clean(e.getMessage(), blogId);
        }
        pass.saveMillis = millisSince(start);
        if (!pass.saved) {
            screenshot(page, "fail-p" + passNumber + "-save.png", pass);
        }
    }

    List<String> expectedTypes() {
        return Outline.collapse(draft.blocks().stream().map(Draft.Block::type).toList());
    }

    void insertBlock(EditorPage editor, Draft.Block block, int index, int passNumber, TrialReport.BlockResult result) {
        result.index = index;
        result.type = block.type();
        for (InsertMethod method : InsertMethod.orderForPass(block.type(), passNumber)) {
            TrialReport.Attempt attempt = new TrialReport.Attempt();
            result.attempts.add(attempt);
            attempt(editor, block, method, attempt);
            if (attempt.success) {
                result.success = true;
            }
            if (attempt.inserted) {
                break;
            }
        }
    }

    void attempt(EditorPage editor, Draft.Block block, InsertMethod method, TrialReport.Attempt attempt) {
        attempt.method = method.name();
        attempt.methodLabel = method.label();
        long start = System.nanoTime();
        Outline before;
        try {
            before = editor.outline();
            perform(editor, block, method);
            Outline after = waitForChange(editor, block, before);
            judge(attempt, block, before, after);
        } catch (PlaywrightException | IOException e) {
            attempt.error = ReportText.clean(e.getMessage(), blogId);
        } catch (PublishClickRefusedException e) {
            attempt.error = ReportText.clean(e.getMessage(), blogId);
            throw e;
        } finally {
            attempt.millis = millisSince(start);
        }
    }

    private void perform(EditorPage editor, Draft.Block block, InsertMethod method) throws IOException {
        String html = BlockText.html(block);
        String text = BlockText.plainText(block);
        Path photo = "image".equals(block.type()) ? photos.get(block.file()) : null;
        switch (method) {
            case CLIPBOARD_PASTE -> {
                editor.startNewParagraph();
                editor.clipboardPaste(html, text);
            }
            case PASTE_EVENT -> {
                editor.startNewParagraph();
                editor.pasteEvent(html, text);
            }
            case KEYBOARD -> {
                editor.startNewParagraph();
                editor.typeParagraphs(BlockText.paragraphs(block));
            }
            case TOOLBAR -> {
                editor.focusEnd();
                if ("divider".equals(block.type())) {
                    editor.clickDividerButton();
                } else {
                    editor.insertQuoteWithButton(text);
                }
            }
            case FILE_CHOOSER -> {
                editor.focusEnd();
                editor.chooseFileWithImageButton(photo);
            }
            case FILE_INPUT -> {
                editor.focusEnd();
                editor.setFileInput(photo);
            }
            case IMAGE_PASTE_EVENT -> {
                editor.focusEnd();
                editor.pasteImageEvent(photo);
            }
        }
    }

    private Outline waitForChange(EditorPage editor, Draft.Block block, Outline before) {
        Page page = editor.page();
        if ("image".equals(block.type())) {
            long deadline = System.currentTimeMillis() + config.imageTimeoutMs;
            while (System.currentTimeMillis() < deadline) {
                Outline now = editor.outline();
                if (now.count("image") > before.count("image")) {
                    page.waitForTimeout(config.settleMs);
                    return editor.outline();
                }
                page.waitForTimeout(300);
            }
            return editor.outline();
        }
        page.waitForTimeout(config.settleMs);
        return editor.outline();
    }

    /**
     * 넣기 전후 모양으로 판정한다. 글은 끝에 그 줄들이 그대로 붙었는지, 사진·구분선은 하나 늘고 맨 끝에 있는지 본다.
     */
    static void judge(TrialReport.Attempt attempt, Draft.Block block, Outline before, Outline after) {
        attempt.inserted = !before.equals(after);
        String type = block.type();
        switch (type) {
            case "image", "divider" -> {
                boolean added = after.count(type) == before.count(type) + 1;
                attempt.typeKept = added;
                attempt.positionKept = added && type.equals(after.lastNonEmptyType());
                attempt.success = attempt.positionKept;
            }
            default -> {
                List<String> expected = BlockText.lines(block);
                List<String> lines = after.lines();
                List<String> beforeLines = before.lines();
                String joinedExpected = String.join(" ", expected);
                String joinedNew = String.join(" ", lines.subList(Math.min(beforeLines.size(), lines.size()), lines.size()));
                attempt.textKept = joinedNew.replaceAll("\\s+", " ").trim().endsWith(joinedExpected.replaceAll("\\s+", " ").trim());
                attempt.lineBreaksKept = lines.size() >= expected.size()
                        && lines.subList(lines.size() - expected.size(), lines.size()).equals(expected);
                attempt.typeKept = type.equals(after.lastNonEmptyType());
                attempt.success = attempt.textKept && attempt.typeKept;
                Set<String> expectedFormats = BlockText.formats(block);
                if (!expectedFormats.isEmpty()) {
                    Set<String> missing = new TreeSet<>(expectedFormats);
                    missing.removeAll(after.formatsFrom(before.components().size() - 1));
                    attempt.formatKept = missing.isEmpty();
                    attempt.formatsMissing = missing.isEmpty() ? null : List.copyOf(missing);
                }
            }
        }
    }

    private boolean save(EditorPage editor) {
        int before = editor.countSaveConfirm();
        editor.clickSave();
        long deadline = System.currentTimeMillis() + 15_000;
        while (System.currentTimeMillis() < deadline) {
            if (editor.countSaveConfirm() > before) {
                return true;
            }
            editor.page().waitForTimeout(300);
        }
        return false;
    }

    private void screenshot(Page page, String name, TrialReport.Pass pass) {
        try {
            page.screenshot(new Page.ScreenshotOptions().setPath(reportDir.resolve(name)));
            if (pass != null) {
                pass.screenshots.add(name);
            }
        } catch (PlaywrightException e) {
            out.println("화면 캡처 실패: " + name);
        }
    }

    private static long millisSince(long startNanos) {
        return (System.nanoTime() - startNanos) / 1_000_000;
    }
}
