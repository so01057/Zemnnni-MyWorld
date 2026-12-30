//! 글이 든 그림: 안 읽은 수 배지, 말풍선, 알림 목록.

use super::text::{Font, Text};
use crate::art::{badge_center, rounded};
use crate::geometry::Edge;
use crate::layout::{ellipsize, wrap};
use crate::notice::{ago, Notice, Words};
use crate::panel::{Panel, Spot, HEADER, READ_ALL, ROW, WIDTH};
use crate::theme::{Rgb, Theme, BADGE, ON_BADGE};
use tiny_skia::{FillRule, Paint, Path, PathBuilder, Pixmap, Stroke, Transform};

const BUBBLE_WIDTH: f32 = 280.0;
const PAD: f32 = 14.0;
const TAIL: f32 = 9.0;
const RADIUS: f32 = 12.0;
/// 말풍선 꼬리가 둥근 모서리에 닿지 않게 두는 거리
pub const TAIL_MARGIN: f32 = 24.0;

fn font(px: f32, bold: bool, scale: f32) -> Font {
    Font {
        px: (px * scale).round() as i32,
        bold,
    }
}

fn paint(color: Rgb) -> Paint<'static> {
    let mut paint = Paint::default();
    paint.set_color_rgba8(color.0, color.1, color.2, 255);
    paint.anti_alias = true;
    paint
}

fn fill(to: &mut Pixmap, path: &Path, color: Rgb) {
    let at = Transform::identity();
    to.fill_path(path, &paint(color), FillRule::Winding, at, None);
}

fn outline(to: &mut Pixmap, path: &Path, width: f32, color: Rgb) {
    let stroke = Stroke {
        width,
        ..Stroke::default()
    };
    to.stroke_path(path, &paint(color), &stroke, Transform::identity(), None);
}

/// 캐릭터 그림 위에 안 읽은 수를 얹는다. 캐릭터가 누워 있어도 숫자는 바로 선다
pub fn draw_badge(to: &mut Pixmap, text: &mut Text, count: &str, edge: Edge, scale: f32) {
    let font = font(11.0, true, scale);
    let (w, h) = text.size(count, font);
    let (w, h) = (w as f32, h as f32);
    let (cx, cy) = badge_center(edge, scale);
    let height = 18.0 * scale;
    let width = (w + 9.0 * scale).max(height);
    let side = to.width() as f32;
    let left = (cx - width / 2.0).clamp(scale, side - width - scale);
    let top = (cy - height / 2.0).clamp(scale, side - height - scale);
    let pill = rounded(left, top, width, height, height / 2.0);
    fill(to, &pill, BADGE);
    outline(to, &pill, 1.5 * scale, ON_BADGE);
    let x = (left + (width - w) / 2.0).round() as i32;
    let y = (top + (height - h) / 2.0).round() as i32;
    text.draw(to, (x, y), count, font, ON_BADGE);
}

/// 폭에 맞춰 나눈 말풍선 글
pub struct BubbleText {
    title: String,
    lines: Vec<String>,
    scale: f32,
    /// 꼬리를 뺀 크기
    size: (f32, f32),
    title_height: f32,
    line_height: f32,
}

impl BubbleText {
    pub fn new(words: &Words, text: &mut Text, scale: f32) -> BubbleText {
        let (title_font, line_font) = BubbleText::fonts(scale);
        let room = ((BUBBLE_WIDTH - 2.0 * PAD) * scale) as i32;
        let mut line_width = |s: &str| text.width(s, line_font);
        let (title, lines) = match words {
            Words::One { title, body } => (title.clone(), wrap(body, room, 2, &mut line_width)),
            Words::Many { count, titles } => (
                format!("새 알림 {count}개"),
                titles
                    .iter()
                    .map(|t| ellipsize(&format!("· {t}"), room, &mut line_width))
                    .collect(),
            ),
        };
        let title = ellipsize(&title, room, &mut |s| text.width(s, title_font));
        let mut widest = text.width(&title, title_font);
        for line in &lines {
            widest = widest.max(text.width(line, line_font));
        }
        let title_height = text.size(&title, title_font).1 as f32;
        let line_height = text.size("가", line_font).1 as f32;
        let width = widest as f32 + 2.0 * PAD * scale;
        let gap = if lines.is_empty() { 0.0 } else { 3.0 * scale };
        let height = title_height + gap + line_height * lines.len() as f32 + 22.0 * scale;
        BubbleText {
            title,
            lines,
            scale,
            size: (width.max(2.4 * TAIL_MARGIN * scale).ceil(), height.ceil()),
            title_height,
            line_height,
        }
    }

    fn fonts(scale: f32) -> (Font, Font) {
        (font(14.0, true, scale), font(13.0, false, scale))
    }

    /// 꼬리까지 넣은 창의 크기
    pub fn window(&self, edge: Edge) -> (i32, i32) {
        let tail = (TAIL * self.scale).ceil() as i32;
        let (w, h) = (self.size.0 as i32, self.size.1 as i32);
        match edge {
            Edge::Bottom | Edge::Top => (w, h + tail),
            Edge::Left | Edge::Right => (w + tail, h),
        }
    }

    /// `tail`은 창 왼쪽(위) 끝에서 꼬리까지의 거리
    pub fn draw(&self, text: &mut Text, edge: Edge, tail: i32, theme: &Theme) -> Pixmap {
        let (w, h) = self.window(edge);
        let mut to = Pixmap::new(w as u32, h as u32).expect("말풍선 크기");
        let depth = (TAIL * self.scale).ceil();
        let (left, top) = match edge {
            Edge::Bottom | Edge::Right => (0.0, 0.0),
            Edge::Top => (0.0, depth),
            Edge::Left => (depth, 0.0),
        };
        let shape = self.shape(edge, (left, top), tail as f32, depth);
        outline(&mut to, &shape, 2.4 * self.scale, theme.border);
        fill(&mut to, &shape, theme.surface);

        let (title_font, line_font) = BubbleText::fonts(self.scale);
        let x = (left + PAD * self.scale).round() as i32;
        let mut y = top + 10.0 * self.scale;
        let at = (x, y as i32);
        text.draw(&mut to, at, &self.title, title_font, theme.text);
        y += self.title_height + 3.0 * self.scale;
        for line in &self.lines {
            let at = (x, y as i32);
            text.draw(&mut to, at, line, line_font, theme.text_secondary);
            y += self.line_height;
        }
        to
    }

    /// 둥근 네모와 캐릭터를 가리키는 꼬리
    fn shape(&self, edge: Edge, at: (f32, f32), tail: f32, depth: f32) -> Path {
        let s = self.scale;
        let inset = 1.5 * s;
        let (left, top) = (at.0 + inset, at.1 + inset);
        let (w, h) = (self.size.0 - 2.0 * inset, self.size.1 - 2.0 * inset);
        let (right, bottom) = (left + w, top + h);
        let half = 8.0 * s;
        let tip = depth - inset;
        // 꼬리 밑동을 네모 안으로 조금 넣어 둘이 만나는 곳에 테두리가 남지 않게 한다.
        // 네모와 같은 방향(시계)으로 돌아야 겹친 곳이 비지 않는다
        let deep = 3.0 * s;
        let points = match edge {
            Edge::Bottom => [
                (tail + half, bottom - deep),
                (tail + half, bottom),
                (tail, bottom + tip),
                (tail - half, bottom),
                (tail - half, bottom - deep),
            ],
            Edge::Top => [
                (tail - half, top + deep),
                (tail - half, top),
                (tail, top - tip),
                (tail + half, top),
                (tail + half, top + deep),
            ],
            Edge::Left => [
                (left + deep, tail + half),
                (left, tail + half),
                (left - tip, tail),
                (left, tail - half),
                (left + deep, tail - half),
            ],
            Edge::Right => [
                (right - deep, tail - half),
                (right, tail - half),
                (right + tip, tail),
                (right, tail + half),
                (right - deep, tail + half),
            ],
        };
        let mut path = PathBuilder::new();
        path.push_path(&rounded(left, top, w, h, RADIUS * s));
        path.move_to(points[0].0, points[0].1);
        for (x, y) in &points[1..] {
            path.line_to(*x, *y);
        }
        path.close();
        path.finish().expect("말풍선 모양")
    }
}

/// 목록 창을 그리는 붓
struct Sheet<'a> {
    to: Pixmap,
    text: &'a mut Text,
    theme: &'a Theme,
    scale: f32,
}

/// 알림 목록 창
pub fn draw_panel(
    panel: &Panel,
    items: &[Notice],
    now: f64,
    text: &mut Text,
    theme: &Theme,
    scale: f32,
) -> Pixmap {
    let px = |v: f32| (v * scale).round();
    let (w, h) = (px(WIDTH), px(panel.height()));
    let line = scale.max(1.0);
    let frame = rounded(line / 2.0, line / 2.0, w - line, h - line, px(RADIUS));
    let mut sheet = Sheet {
        to: Pixmap::new(w as u32, h as u32).expect("목록 크기"),
        text,
        theme,
        scale,
    };
    fill(&mut sheet.to, &frame, theme.surface);
    sheet.header(panel, items.iter().filter(|n| !n.read).count());
    let shown = items.iter().enumerate().skip(panel.top).take(panel.rows);
    for (at, (i, notice)) in shown.enumerate() {
        let here = Some(Spot::Row(i));
        let marks = (panel.hover == here, panel.cursor == here);
        sheet.row(HEADER + ROW * at as f32, notice, now, marks);
    }
    if items.len() > panel.rows {
        let track = ROW * panel.rows as f32;
        let part = |n: usize| track * n as f32 / items.len() as f32;
        let at = HEADER + part(panel.top);
        sheet.block((WIDTH - 7.0, at, 3.0, part(panel.rows)), 1.5, theme.border);
    }
    outline(&mut sheet.to, &frame, line, theme.border);
    sheet.to
}

impl Sheet<'_> {
    fn px(&self, v: f32) -> f32 {
        (v * self.scale).round()
    }

    fn rounded(&self, (x, y, w, h): (f32, f32, f32, f32), r: f32) -> Path {
        rounded(self.px(x), self.px(y), self.px(w), self.px(h), self.px(r))
    }

    fn block(&mut self, area: (f32, f32, f32, f32), r: f32, color: Rgb) {
        let path = self.rounded(area, r);
        fill(&mut self.to, &path, color);
    }

    /// 마우스가 올라간 곳은 바탕을, 키보드가 있는 곳은 테두리를 그린다
    fn marks(&mut self, area: (f32, f32, f32, f32), (hover, cursor): (bool, bool)) {
        let path = self.rounded(area, 8.0);
        if hover {
            fill(&mut self.to, &path, self.theme.raised);
        }
        if cursor {
            let width = 2.0 * self.scale;
            outline(&mut self.to, &path, width, self.theme.primary_text);
        }
    }

    /// 글 한 줄. `x`는 왼쪽 끝, `middle`은 글자 상자의 세로 가운데
    fn write(&mut self, x: i32, middle: f32, words: &str, font: Font, color: Rgb) {
        let height = self.text.size(words, font).1;
        let y = self.px(middle) as i32 - height / 2;
        self.text.draw(&mut self.to, (x, y), words, font, color);
    }

    fn header(&mut self, panel: &Panel, unread: usize) {
        let theme = self.theme;
        let heading = font(16.0, true, self.scale);
        let small = font(12.0, false, self.scale);
        let middle = HEADER / 2.0;
        let left = self.px(16.0) as i32;
        self.write(left, middle, "알림", heading, theme.text);
        let after = left + self.text.width("알림", heading) + self.px(8.0) as i32;
        if unread == 0 {
            return self.write(after, middle, "모두 읽었어요", small, theme.text_muted);
        }
        let count = format!("안 읽음 {unread}");
        self.write(after, middle, &count, small, theme.text_muted);
        let area = (WIDTH - READ_ALL + 4.0, 8.0, READ_ALL - 12.0, HEADER - 16.0);
        let here = Some(Spot::ReadAll);
        self.marks(area, (panel.hover == here, panel.cursor == here));
        let label = "모두 읽음";
        let free = self.px(area.2) as i32 - self.text.width(label, small);
        let x = self.px(area.0) as i32 + free / 2;
        self.write(x, middle, label, small, theme.primary_text);
    }

    fn row(&mut self, top: f32, notice: &Notice, now: f64, marks: (bool, bool)) {
        let theme = self.theme;
        self.marks((8.0, top + 1.0, WIDTH - 18.0, ROW - 2.0), marks);
        if !notice.read {
            self.block((14.0, top + 32.0, 8.0, 8.0), 4.0, BADGE);
        }
        let small = font(12.0, false, self.scale);
        let title = font(14.0, !notice.read, self.scale);
        let body = font(13.0, false, self.scale);
        let left = self.px(28.0) as i32;
        let right = self.px(WIDTH - 20.0) as i32;
        self.write(left, top + 15.0, &notice.room, small, theme.text_muted);
        let when = ago(now, notice.at);
        let at = right - self.text.width(&when, small);
        self.write(at, top + 15.0, &when, small, theme.text_muted);
        let mut fit =
            |s: &str, font| ellipsize(s, right - left, &mut |s: &str| self.text.width(s, font));
        let head = fit(&notice.title, title);
        let line = fit(&notice.body, body);
        self.write(left, top + 35.0, &head, title, theme.text);
        self.write(left, top + 56.0, &line, body, theme.text_secondary);
    }
}
