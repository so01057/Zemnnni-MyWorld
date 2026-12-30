//! 캐릭터의 모든 동작과 말풍선, 목록을 PNG로 남긴다. 앱과 같은 코드로 그린다.
//!
//! `cargo run --release --example sheet -- <폴더>`

#[cfg(windows)]
fn main() {
    let folder = std::env::args().nth(1).expect("남길 폴더를 준다");
    windows_only::draw(std::path::Path::new(&folder));
}

#[cfg(not(windows))]
fn main() {}

#[cfg(windows)]
mod windows_only {
    use notify_pet::art::{sprite, sprite_pixels, Character};
    use notify_pet::geometry::Edge;
    use notify_pet::motion::{Frame, Mode};
    use notify_pet::notice::{Bubble, FakeSource, Inbox, Notice, NoticeSource};
    use notify_pet::panel::{Panel, Spot};
    use notify_pet::theme::{DARK, LIGHT};
    use notify_pet::win::draw::{draw_badge, draw_panel, BubbleText};
    use notify_pet::win::text::Text;
    use std::path::Path;
    use tiny_skia::{Color, Pixmap, PixmapPaint, Transform};

    const POSES: [(Mode, u8); 12] = [
        (Mode::Stand, 0),
        (Mode::Stand, 1),
        (Mode::Walk, 0),
        (Mode::Walk, 2),
        (Mode::Walk, 4),
        (Mode::Walk, 6),
        (Mode::Doze, 1),
        (Mode::Alert, 2),
        (Mode::Alert, 6),
        (Mode::Held, 1),
        (Mode::Fall, 0),
        (Mode::Land, 0),
    ];

    fn paste(to: &mut Pixmap, picture: &Pixmap, x: i32, y: i32) {
        let paint = PixmapPaint::default();
        to.draw_pixmap(x, y, picture.as_ref(), &paint, Transform::identity(), None);
    }

    fn sheet(w: i32, h: i32) -> Pixmap {
        let mut to = Pixmap::new(w as u32, h as u32).unwrap();
        to.fill(Color::from_rgba8(0xdd, 0xe3, 0xea, 255));
        to
    }

    pub fn draw(folder: &Path) {
        std::fs::create_dir_all(folder).unwrap();
        let mut text = Text::default();
        for scale in [1.0, 1.5, 2.0] {
            let side = sprite_pixels(scale);
            let mut to = sheet(side * POSES.len() as i32, side * 3);
            for (row, character) in Character::ALL.into_iter().enumerate() {
                for (column, (mode, index)) in POSES.into_iter().enumerate() {
                    let frame = Frame { mode, index };
                    let mut picture = sprite(character, frame, 1, Edge::Bottom, scale);
                    if column % 2 == 0 {
                        let count = ["3", "12", "99+"][row];
                        draw_badge(&mut picture, &mut text, count, Edge::Bottom, scale);
                    }
                    paste(&mut to, &picture, side * column as i32, side * row as i32);
                }
            }
            let name = format!("poses-{}.png", (scale * 100.0) as i32);
            to.save_png(folder.join(name)).unwrap();
        }
        edges(folder, &mut text);
        words(folder, &mut text);
    }

    /// 작업 표시줄이 네 변에 있을 때
    fn edges(folder: &Path, text: &mut Text) {
        let side = sprite_pixels(1.5);
        let mut to = sheet(side * 4, side * 3);
        let edges = [Edge::Bottom, Edge::Left, Edge::Top, Edge::Right];
        for (row, character) in Character::ALL.into_iter().enumerate() {
            for (column, edge) in edges.into_iter().enumerate() {
                let frame = Frame {
                    mode: Mode::Walk,
                    index: 0,
                };
                let mut picture = sprite(character, frame, 1, edge, 1.5);
                draw_badge(&mut picture, text, "3", edge, 1.5);
                paste(&mut to, &picture, side * column as i32, side * row as i32);
            }
        }
        to.save_png(folder.join("edges.png")).unwrap();
    }

    fn words(folder: &Path, text: &mut Text) {
        let samples: Vec<Notice> = FakeSource::new(None).existing();
        let inbox = Inbox::new(samples.clone());
        for (name, theme) in [("light", &LIGHT), ("dark", &DARK)] {
            for scale in [1.0, 1.5, 2.0] {
                let px = |v: f32| (v * scale) as i32;
                let mut to = sheet(px(680.0), px(520.0));
                let mut y = px(16.0);
                for count in [1, 5] {
                    let mut bubble = Bubble::default();
                    bubble.push(samples[..count].to_vec(), 0.0);
                    let words = bubble.words().unwrap();
                    let bubble = BubbleText::new(&words, text, scale);
                    let edge = if count == 1 { Edge::Bottom } else { Edge::Left };
                    let picture = bubble.draw(text, edge, px(40.0), theme);
                    paste(&mut to, &picture, px(16.0), y);
                    y += picture.height() as i32 + px(16.0);
                }
                let mut panel = Panel::new(inbox.items().len(), 1000.0);
                panel.hover = Some(Spot::Row(1));
                panel.cursor = Some(Spot::Row(3));
                let picture = draw_panel(&panel, inbox.items(), 0.0, text, theme, scale);
                paste(&mut to, &picture, px(324.0), px(16.0));
                let name = format!("words-{name}-{}.png", (scale * 100.0) as i32);
                to.save_png(folder.join(name)).unwrap();
            }
        }
    }
}
