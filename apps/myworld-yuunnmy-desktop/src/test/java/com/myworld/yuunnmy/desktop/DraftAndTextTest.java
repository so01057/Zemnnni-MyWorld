package com.myworld.yuunnmy.desktop;

import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

import java.io.IOException;
import java.io.StringReader;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

/**
 * @작성자 : zemnnni
 * @파일명 : DraftAndTextTest
 * @작성일 : 2026-12-19
 * @설명 : 지어낸 초안·블록 글자·넣기 방법 순서·판정·경로·인자.
 */
class DraftAndTextTest {

    @TempDir
    Path temp;

    @Test
    void 지어낸_초안은_다섯_종류를_모두_쓰고_사진은_두세_장이다() throws IOException {
        Draft draft = DraftLoader.load(null);
        List<String> types = draft.blocks().stream().map(Draft.Block::type).distinct().toList();
        assertTrue(types.containsAll(DraftLoader.TYPES));
        long images = draft.blocks().stream().filter(b -> "image".equals(b.type())).count();
        assertTrue(images >= 2 && images <= 3);
        String all = draft.title() + draft.blocks();
        assertFalse(PublishGuard.containsForbidden(all), "초안 글에 발행 단어가 있으면 문단 클릭이 막힌다");
    }

    @Test
    void 초안_검사는_모르는_종류와_겹친_사진을_거절한다() {
        assertThrows(IOException.class, () -> DraftLoader.parse(new StringReader(
                "{\"title\":\"t\",\"blocks\":[{\"type\":\"place\"}]}")));
        assertThrows(IOException.class, () -> DraftLoader.parse(new StringReader(
                "{\"title\":\"t\",\"blocks\":[{\"type\":\"image\",\"file\":\"a.jpg\"},{\"type\":\"image\",\"file\":\"a.jpg\"}]}")));
        assertThrows(IOException.class, () -> DraftLoader.parse(new StringReader(
                "{\"title\":\"t\",\"blocks\":[{\"type\":\"image\",\"file\":\"../a.jpg\"}]}")));
        assertThrows(IOException.class, () -> DraftLoader.parse(new StringReader("{\"title\":\"\",\"blocks\":[]}")));
    }

    @Test
    void 블록_글자는_문단과_줄바꿈을_나눈다() {
        Draft.Block block = new Draft.Block("text",
                "<p style=\"text-align:center\"><b>가 &amp; 나</b><br>다</p><p><span style=\"color:#d33\">라</span></p>", null, null);
        assertEquals(List.of(List.of("가 & 나", "다"), List.of("라")), BlockText.paragraphs(block));
        assertEquals(List.of("가 & 나", "다", "라"), BlockText.lines(block));
        assertEquals("<h3>a &lt;b&gt;</h3>", BlockText.html(new Draft.Block("heading", null, null, "a <b>")));
        assertEquals("<hr>", BlockText.html(new Draft.Block("divider", null, null, null)));
        assertEquals(java.util.Set.of("align:center", "bold", "color"), BlockText.formats(block));
        assertTrue(BlockText.formats(new Draft.Block("text", "<p>plain</p>", null, null)).isEmpty());
    }

    @Test
    void 회차마다_먼저_쓰는_방법이_다르다() {
        assertEquals(List.of(InsertMethod.CLIPBOARD_PASTE, InsertMethod.PASTE_EVENT, InsertMethod.KEYBOARD),
                InsertMethod.orderForPass("text", 1));
        assertEquals(InsertMethod.PASTE_EVENT, InsertMethod.orderForPass("text", 2).get(0));
        assertEquals(InsertMethod.CLIPBOARD_PASTE, InsertMethod.orderForPass("divider", 3).get(0));
        assertEquals(List.of(InsertMethod.IMAGE_PASTE_EVENT, InsertMethod.FILE_CHOOSER, InsertMethod.FILE_INPUT),
                InsertMethod.orderForPass("image", 3));
        for (String type : DraftLoader.TYPES) {
            assertTrue(InsertMethod.forType(type).size() >= 2, type);
        }
    }

    @Test
    void 판정은_글_줄바꿈_종류_위치를_본다() {
        Draft.Block text = new Draft.Block("text", "<p>가<br>나</p>", null, null);
        Outline before = new Outline(List.of(new Outline.Component("image", List.of(), 1)));
        Outline merged = new Outline(List.of(new Outline.Component("image", List.of(), 1),
                new Outline.Component("text", List.of("가\n나"), 0)));
        TrialReport.Attempt ok = new TrialReport.Attempt();
        TrialRunner.judge(ok, text, before, merged);
        assertTrue(ok.inserted && ok.success && ok.textKept && ok.lineBreaksKept && ok.typeKept);

        Outline flat = new Outline(List.of(new Outline.Component("image", List.of(), 1),
                new Outline.Component("text", List.of("가 나"), 0)));
        TrialReport.Attempt lost = new TrialReport.Attempt();
        TrialRunner.judge(lost, text, before, flat);
        assertTrue(lost.textKept);
        assertFalse(lost.lineBreaksKept);

        Draft.Block image = new Draft.Block("image", null, "a.jpg", null);
        Outline textOnly = new Outline(List.of(new Outline.Component("text", List.of("x"), 0)));
        Outline imageFirst = new Outline(List.of(new Outline.Component("image", List.of(), 1),
                new Outline.Component("text", List.of("x"), 0)));
        TrialReport.Attempt misplaced = new TrialReport.Attempt();
        TrialRunner.judge(misplaced, image, textOnly, imageFirst);
        assertTrue(misplaced.typeKept);
        assertFalse(misplaced.positionKept);
        assertFalse(misplaced.success);

        TrialReport.Attempt nothing = new TrialReport.Attempt();
        TrialRunner.judge(nothing, image, textOnly, textOnly);
        assertFalse(nothing.inserted);
    }

    @Test
    void 이어진_글은_하나로_접어_순서를_비교한다() {
        assertEquals(List.of("text", "image", "text", "divider"),
                Outline.collapse(List.of("text", "text", "image", "text", "text", "divider")));
    }

    @Test
    void 경로는_LOCALAPPDATA_아래_전용_폴더이고_기본_Chrome_프로필을_거절한다() {
        AppPaths paths = AppPaths.fromEnvironment(Map.of("LOCALAPPDATA", temp.toString()), "unused");
        assertEquals(temp.toAbsolutePath().resolve("myworld-yuunnmy-desktop").resolve("profile"), paths.profileDir());
        assertEquals(temp.toAbsolutePath().resolve("Google").resolve("Chrome").resolve("User Data"), paths.defaultChromeUserData());
        assertThrows(IllegalArgumentException.class, () -> paths.requireDedicatedProfile(paths.defaultChromeUserData()));
        assertThrows(IllegalArgumentException.class,
                () -> paths.requireDedicatedProfile(paths.defaultChromeUserData().resolve("Default")));
        assertThrows(IllegalArgumentException.class, () -> paths.requireDedicatedProfile(temp));
        paths.requireDedicatedProfile(paths.profileDir());

        AppPaths noEnv = AppPaths.fromEnvironment(Map.of(), temp.toString());
        assertEquals(temp.toAbsolutePath().resolve("AppData").resolve("Local").resolve("myworld-yuunnmy-desktop"), noEnv.home());
    }

    @Test
    void 인자는_블로그_아이디_모양과_회차를_검사한다() {
        Options options = Options.parse(new String[]{"--blog-id", "abc_1-2", "--passes", "1", "--yes"});
        assertEquals("abc_1-2", options.blogId);
        assertEquals(1, options.passes);
        assertThrows(IllegalArgumentException.class, () -> Options.parse(new String[]{"--blog-id", "a/b?x=1"}));
        assertThrows(IllegalArgumentException.class, () -> Options.parse(new String[]{"--passes", "4"}));
        assertThrows(IllegalArgumentException.class, () -> Options.parse(new String[]{"--blog-id"}));
        assertThrows(IllegalArgumentException.class, () -> Options.parse(new String[]{"--unknown"}));
    }

    @Test
    void 단색_사진을_초안의_이름대로_만든다() throws IOException {
        Draft draft = DraftLoader.load(null);
        Map<String, Path> photos = SamplePhotos.write(draft, temp.resolve("photos"));
        for (Draft.Block block : draft.blocks()) {
            if ("image".equals(block.type())) {
                assertTrue(Files.size(photos.get(block.file())) > 0);
            }
        }
        SamplePhotos.delete(temp.resolve("photos"));
        assertFalse(Files.exists(temp.resolve("photos")));
    }
}
