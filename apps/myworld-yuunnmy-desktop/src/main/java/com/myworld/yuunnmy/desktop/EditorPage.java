package com.myworld.yuunnmy.desktop;

import com.microsoft.playwright.FileChooser;
import com.microsoft.playwright.Frame;
import com.microsoft.playwright.Locator;
import com.microsoft.playwright.Page;
import com.microsoft.playwright.PlaywrightException;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Base64;
import java.util.List;
import java.util.Map;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * @작성자 : zemnnni
 * @파일명 : EditorPage
 * @작성일 : 2026-12-19
 * @설명 : 글쓰기 창 하나. 에디터가 든 프레임(네이버는 mainFrame iframe 안)을 찾고, 넣기 방법마다 필요한 동작을 한다. 클릭·키는 모두 SafeActions 를 지난다.
 */
public class EditorPage {

    private static final String OUTLINE_JS = """
            (cfg) => {
              const clean = (s) => (s || '').replace(/\\u200b/g, '').replace(/\\u00a0/g, ' ');
              return [...document.querySelectorAll(cfg.component)].map((c) => {
                let type = 'other';
                for (const [name, cls] of Object.entries(cfg.types)) {
                  if (c.classList.contains(cls)) { type = name; break; }
                }
                const ps = [...c.querySelectorAll(cfg.paragraph)];
                const formats = new Set();
                for (const p of ps) {
                  const cs = getComputedStyle(p);
                  if (['center', 'right', 'justify'].includes(cs.textAlign)) formats.add('align:' + cs.textAlign);
                  if (parseInt(cs.fontWeight, 10) >= 600) formats.add('bold');
                  for (const el of p.querySelectorAll('*')) {
                    const s = getComputedStyle(el);
                    if (parseInt(s.fontWeight, 10) >= 600) formats.add('bold');
                    if (s.color !== cs.color) formats.add('color');
                  }
                }
                return {type, paragraphs: ps.map((p) => clean(p.innerText)), images: c.querySelectorAll('img').length,
                        formats: [...formats].sort()};
              });
            }
            """;

    private static final String CLIPBOARD_WRITE_JS = """
            async ({html, text}) => {
              await navigator.clipboard.write([new ClipboardItem({
                'text/html': new Blob([html], {type: 'text/html'}),
                'text/plain': new Blob([text], {type: 'text/plain'})
              })]);
            }
            """;

    private static final String PASTE_EVENT_JS = """
            ({html, text, fileBase64, fileName, fileType}) => {
              const dt = new DataTransfer();
              if (fileBase64) {
                const bin = atob(fileBase64);
                const bytes = new Uint8Array(bin.length);
                for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
                dt.items.add(new File([bytes], fileName, {type: fileType}));
              } else {
                dt.setData('text/html', html);
                dt.setData('text/plain', text);
              }
              const sel = getSelection();
              let target = document.activeElement || document.body;
              if (sel && sel.anchorNode) {
                target = sel.anchorNode.nodeType === 1 ? sel.anchorNode : sel.anchorNode.parentElement;
              }
              target.dispatchEvent(new ClipboardEvent('paste', {clipboardData: dt, bubbles: true, cancelable: true}));
            }
            """;

    private static final String BODY_TEXT_JS = "() => document.body ? document.body.innerText : ''";

    private final Page page;
    private final Frame frame;
    private final EditorConfig config;

    EditorPage(Page page, Frame frame, EditorConfig config) {
        this.page = page;
        this.frame = frame;
        this.config = config;
    }

    public static EditorPage open(Page page, EditorConfig config, String url) {
        page.navigate(url);
        long deadline = System.currentTimeMillis() + config.editorTimeoutMs;
        while (System.currentTimeMillis() < deadline) {
            for (Frame candidate : page.frames()) {
                if (!candidate.isDetached() && candidate.locator(config.title).count() > 0) {
                    return new EditorPage(page, candidate, config);
                }
            }
            page.waitForTimeout(500);
        }
        throw new PlaywrightException("글쓰기 에디터(제목 칸)를 찾지 못했습니다.");
    }

    public Page page() {
        return page;
    }

    List<Frame> focusFrames() {
        List<Frame> frames = new ArrayList<>();
        frames.add(page.mainFrame());
        if (frame != page.mainFrame()) {
            frames.add(frame);
        }
        return frames;
    }

    /** 이어 쓰기·도움말 같은 팝업을 닫는다. 닫은 개수. */
    public int dismissPopups() {
        int closed = 0;
        for (String selector : config.popupCloseButtons) {
            for (Frame f : page.frames()) {
                if (f.isDetached()) {
                    continue;
                }
                Locator button = f.locator(selector).first();
                if (button.count() > 0 && button.isVisible()) {
                    SafeActions.click(button, "팝업 닫기");
                    page.waitForTimeout(300);
                    closed++;
                }
            }
        }
        return closed;
    }

    public void typeTitle(String title) {
        SafeActions.click(frame.locator(config.title).first(), "제목 칸");
        SafeActions.insertText(page, focusFrames(), title);
    }

    public String titleText() {
        return frame.locator(config.title).first().innerText().replace("​", "").trim();
    }

    public Outline outline() {
        return Outline.from(frame.evaluate(OUTLINE_JS,
                Map.of("component", config.component, "paragraph", config.paragraph, "types", config.componentTypes)));
    }

    /**
     * 본문 맨 끝에 캐럿을 둔다. 마지막이 글 컴포넌트가 아니면(사진 뒤 빈 줄이 없는 에디터) 그 컴포넌트를 고르고 아래로 내린다.
     */
    public void focusEnd() {
        Locator components = frame.locator(config.component);
        int count = components.count();
        if (count == 0) {
            return;
        }
        Locator last = components.nth(count - 1);
        Outline.Component lastShape = outline().components().get(count - 1);
        if ("text".equals(lastShape.type())) {
            Locator paragraph = last.locator(config.paragraph).last();
            SafeActions.click(paragraph, "본문 마지막 문단");
            SafeActions.press(page, focusFrames(), "End");
            return;
        }
        SafeActions.click(last, "본문 마지막 컴포넌트");
        SafeActions.press(page, focusFrames(), "ArrowDown");
    }

    /** 끝에 캐럿을 두고, 마지막 문단에 글이 있으면 새 문단을 연다. */
    public void startNewParagraph() {
        focusEnd();
        List<Outline.Component> components = outline().components();
        if (components.isEmpty()) {
            return;
        }
        Outline.Component last = components.get(components.size() - 1);
        List<String> paragraphs = last.paragraphs();
        if (!"text".equals(last.type()) || (!paragraphs.isEmpty() && !paragraphs.get(paragraphs.size() - 1).isBlank())) {
            SafeActions.press(page, focusFrames(), "Enter");
        }
    }

    public void clipboardPaste(String html, String text) {
        page.bringToFront();
        Map<String, Object> arg = Map.of("html", html, "text", text);
        try {
            page.mainFrame().evaluate(CLIPBOARD_WRITE_JS, arg);
        } catch (PlaywrightException e) {
            frame.evaluate(CLIPBOARD_WRITE_JS, arg);
        }
        SafeActions.press(page, focusFrames(), "ControlOrMeta+V");
    }

    public void pasteEvent(String html, String text) {
        SafeActions.guardFocus(focusFrames(), "paste 이벤트");
        frame.evaluate(PASTE_EVENT_JS, Map.of("html", html, "text", text, "fileBase64", "", "fileName", "", "fileType", ""));
    }

    public void pasteImageEvent(Path photo) throws IOException {
        SafeActions.guardFocus(focusFrames(), "사진 paste 이벤트");
        String name = photo.getFileName().toString();
        String type = name.toLowerCase().endsWith(".png") ? "image/png" : "image/jpeg";
        String base64 = Base64.getEncoder().encodeToString(Files.readAllBytes(photo));
        frame.evaluate(PASTE_EVENT_JS, Map.of("html", "", "text", "", "fileBase64", base64, "fileName", name, "fileType", type));
    }

    public void typeParagraphs(List<List<String>> paragraphs) {
        for (int p = 0; p < paragraphs.size(); p++) {
            if (p > 0) {
                SafeActions.press(page, focusFrames(), "Enter");
            }
            List<String> lines = paragraphs.get(p);
            for (int l = 0; l < lines.size(); l++) {
                if (l > 0) {
                    SafeActions.press(page, focusFrames(), "Shift+Enter");
                }
                SafeActions.insertText(page, focusFrames(), lines.get(l));
            }
        }
    }

    public void clickDividerButton() {
        SafeActions.click(frame.locator(config.dividerButton).first(), "구분선 버튼");
    }

    public void insertQuoteWithButton(String text) {
        SafeActions.click(frame.locator(config.quoteButton).first(), "인용구 버튼");
        page.waitForTimeout(300);
        SafeActions.insertText(page, focusFrames(), text);
    }

    public void chooseFileWithImageButton(Path photo) {
        FileChooser chooser = page.waitForFileChooser(new Page.WaitForFileChooserOptions().setTimeout(10_000),
                () -> SafeActions.click(frame.locator(config.imageButton).first(), "사진 버튼"));
        chooser.setFiles(photo);
    }

    public void setFileInput(Path photo) {
        frame.locator(config.fileInput).first().setInputFiles(photo, new Locator.SetInputFilesOptions().setTimeout(5_000));
    }

    /** 임시저장 버튼을 찾아 누른다. 어느 프레임에도 없으면 예외. */
    public void clickSave() {
        for (Frame f : page.frames()) {
            if (f.isDetached()) {
                continue;
            }
            Locator button = f.locator(config.saveButton).first();
            if (button.count() > 0) {
                SafeActions.click(button, "임시저장 버튼");
                return;
            }
        }
        throw new PlaywrightException("임시저장 버튼을 찾지 못했습니다.");
    }

    /** 모든 프레임 글자에서 저장 확인 문구가 몇 번 보이는지. 누르기 전후를 비교한다. */
    public int countSaveConfirm() {
        Pattern pattern = Pattern.compile(config.saveConfirmPattern);
        int total = 0;
        for (Frame f : page.frames()) {
            if (f.isDetached()) {
                continue;
            }
            try {
                Matcher m = pattern.matcher(String.valueOf(f.evaluate(BODY_TEXT_JS)));
                while (m.find()) {
                    total++;
                }
            } catch (PlaywrightException e) {
                /* 사라지는 중인 프레임은 세지 않는다. */
                continue;
            }
        }
        return total;
    }
}
