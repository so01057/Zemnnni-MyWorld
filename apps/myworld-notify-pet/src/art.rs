//! 캐릭터 그림. 그림 파일 없이 도형으로 그려 어떤 배율에서도 흐리지 않다.
//!
//! 그림 좌표는 발이 닿는 곳이 (0, 0)이고 위가 음수다. x는 -44..44, y는 -88..0 안에 그린다.
//! 캐릭터는 오른쪽을 보고 그리고, 왼쪽을 볼 때는 뒤집는다.

use crate::geometry::Edge;
use crate::motion::{Frame, Mode, DOZE_FRAMES, HELD_FRAMES, HOP_FRAMES, SIZE, WALK_FRAMES};
use crate::theme::Rgb;
use std::f32::consts::{PI, TAU};
use tiny_skia::{
    FillRule, LineCap, LineJoin, Paint, Path, PathBuilder, Pixmap, Point, Rect, Stroke, Transform,
};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub enum Character {
    Robot,
    Bell,
    Bird,
}

impl Character {
    pub const ALL: [Character; 3] = [Character::Robot, Character::Bell, Character::Bird];

    pub fn key(self) -> &'static str {
        match self {
            Character::Robot => "robot",
            Character::Bell => "bell",
            Character::Bird => "bird",
        }
    }

    pub fn from_key(key: &str) -> Option<Character> {
        Character::ALL.into_iter().find(|c| c.key() == key)
    }

    pub fn label(self) -> &'static str {
        match self {
            Character::Robot => "꼬마 로봇",
            Character::Bell => "종 친구",
            Character::Bird => "네모난 우편 새",
        }
    }
}

const INK: Rgb = Rgb(0x2b, 0x2d, 0x42);
const WHITE: Rgb = Rgb(0xff, 0xff, 0xff);
const BLUSH: Rgb = Rgb(0xff, 0x9e, 0x9e);
const METAL: Rgb = Rgb(0xb8, 0xc4, 0xd6);
const SCREEN: Rgb = Rgb(0x17, 0x2a, 0x3a);
const CLAPPER: Rgb = Rgb(0xb5, 0x65, 0x1d);
const SHOE: Rgb = Rgb(0x8a, 0x4b, 0x2a);
const BEAK: Rgb = Rgb(0xff, 0xb7, 0x33);

#[derive(Clone, Copy, PartialEq)]
enum Eyes {
    Open,
    Closed,
    Wide,
    Happy,
}

/// 발 하나: 제자리에서 앞으로 간 거리와 들린 높이
#[derive(Clone, Copy, Default)]
struct Foot {
    x: f32,
    lift: f32,
}

/// 한 그림의 자세
struct Rig {
    /// 몸이 뜬 높이
    bob: f32,
    /// 기울기(도)
    tilt: f32,
    /// 세로로 눌린 정도. 1이 보통
    squash: f32,
    feet: [Foot; 2],
    eyes: Eyes,
    /// 얼굴의 방향. 1이면 앞(오른쪽), 0이면 이쪽
    look: f32,
    /// 두 팔(날개)을 든 정도. 0이면 내림, 1이면 번쩍
    arms: [f32; 2],
    sitting: bool,
    /// 조는 동안의 숨: 0..1
    sleep: Option<f32>,
    /// 알림이 와서 반짝인다
    ringing: bool,
}

impl Rig {
    fn standing() -> Rig {
        Rig {
            bob: 0.0,
            tilt: 0.0,
            squash: 1.0,
            feet: [Foot::default(); 2],
            eyes: Eyes::Open,
            look: 0.6,
            arms: [0.0; 2],
            sitting: false,
            sleep: None,
            ringing: false,
        }
    }

    fn of(frame: Frame) -> Rig {
        let mut rig = Rig::standing();
        let i = frame.index;
        let turn = |count: u8| f32::from(i) / f32::from(count) * TAU;
        match frame.mode {
            Mode::Walk => {
                let phase = turn(WALK_FRAMES);
                let foot = |p: f32| Foot {
                    x: 7.0 * p.cos(),
                    lift: 5.0 * p.sin().max(0.0),
                };
                rig.feet = [foot(phase), foot(phase + PI)];
                rig.bob = 1.8 * phase.sin().abs();
                rig.tilt = 2.0 * phase.cos();
                rig.look = 1.0;
                rig.arms = [0.12 + 0.12 * phase.cos(), 0.12 - 0.12 * phase.cos()];
            }
            Mode::Stand => match i {
                1 => rig.eyes = Eyes::Closed,
                2 => rig.look = -0.6,
                _ => {}
            },
            Mode::Doze => {
                let breath = 0.5 - 0.5 * turn(DOZE_FRAMES).cos();
                rig.sitting = true;
                rig.eyes = Eyes::Closed;
                rig.look = 0.3;
                rig.tilt = 3.0;
                rig.squash = 0.97 + 0.03 * breath;
                rig.sleep = Some(f32::from(i) / f32::from(DOZE_FRAMES));
            }
            Mode::Alert => {
                rig.look = 0.0;
                rig.eyes = Eyes::Happy;
                rig.ringing = true;
                if i < HOP_FRAMES {
                    let up = (f32::from(i) / f32::from(HOP_FRAMES - 1) * PI).sin();
                    rig.bob = 9.0 * up;
                    rig.feet = [Foot {
                        x: 0.0,
                        lift: 9.0 * up,
                    }; 2];
                    rig.eyes = Eyes::Wide;
                    rig.arms = [0.4 + 0.6 * up; 2];
                } else {
                    let left = i == HOP_FRAMES;
                    rig.tilt = if left { -4.0 } else { 4.0 };
                    rig.arms = if left { [0.2, 1.0] } else { [0.2, 0.7] };
                }
            }
            Mode::Held => {
                let swing = turn(HELD_FRAMES).sin();
                rig.bob = 6.0;
                rig.tilt = 6.0 * swing;
                rig.look = 0.0;
                rig.eyes = Eyes::Wide;
                rig.arms = [0.8 + 0.2 * swing, 0.8 - 0.2 * swing];
                rig.feet = [
                    Foot {
                        x: 4.0 * swing,
                        lift: 1.5 + 1.5 * swing,
                    },
                    Foot {
                        x: 4.0 * swing,
                        lift: 1.5 - 1.5 * swing,
                    },
                ];
            }
            Mode::Fall => {
                rig.bob = 5.0;
                rig.look = 0.0;
                rig.eyes = Eyes::Wide;
                rig.arms = [1.0; 2];
                rig.feet = [Foot { x: -3.0, lift: 1.0 }, Foot { x: 3.0, lift: 3.0 }];
            }
            Mode::Land => {
                rig.squash = [0.82, 0.92, 1.03][usize::from(i.min(2))];
                rig.eyes = Eyes::Closed;
                rig.look = 0.0;
                rig.arms = [0.3; 2];
            }
        }
        rig
    }
}

/// 그림판과 지금의 좌표
struct Pen<'a> {
    pixmap: &'a mut Pixmap,
    at: Transform,
}

impl Pen<'_> {
    fn with(&mut self, change: Transform, draw: impl FnOnce(&mut Pen)) {
        let at = self.at.pre_concat(change);
        draw(&mut Pen {
            pixmap: self.pixmap,
            at,
        });
    }

    fn fill(&mut self, path: &Path, color: Rgb) {
        let at = self.at;
        self.pixmap
            .fill_path(path, &paint(color), FillRule::Winding, at, None);
    }

    fn line(&mut self, path: &Path, width: f32, color: Rgb) {
        let stroke = Stroke {
            width,
            line_cap: LineCap::Round,
            line_join: LineJoin::Round,
            ..Stroke::default()
        };
        let at = self.at;
        self.pixmap
            .stroke_path(path, &paint(color), &stroke, at, None);
    }

    /// 테두리를 두른 도형
    fn part(&mut self, path: &Path, color: Rgb) {
        self.line(path, 3.6, INK);
        self.fill(path, color);
    }

    /// 테두리를 두른 굵은 선 (팔, 다리)
    fn limb(&mut self, path: &Path, width: f32, color: Rgb) {
        self.line(path, width + 3.6, INK);
        self.line(path, width, color);
    }
}

fn paint(color: Rgb) -> Paint<'static> {
    let mut paint = Paint::default();
    paint.set_color_rgba8(color.0, color.1, color.2, 255);
    paint.anti_alias = true;
    paint
}

fn path(build: impl FnOnce(&mut PathBuilder)) -> Path {
    let mut builder = PathBuilder::new();
    build(&mut builder);
    builder.finish().expect("빈 도형은 그리지 않는다")
}

fn oval(cx: f32, cy: f32, rx: f32, ry: f32) -> Path {
    path(|p| p.push_oval(Rect::from_ltrb(cx - rx, cy - ry, cx + rx, cy + ry).expect("뒤집힌 타원")))
}

fn segment(x1: f32, y1: f32, x2: f32, y2: f32) -> Path {
    path(|p| {
        p.move_to(x1, y1);
        p.line_to(x2, y2);
    })
}

/// 모서리가 둥근 네모
pub fn rounded(x: f32, y: f32, w: f32, h: f32, r: f32) -> Path {
    path(|p| rounded_into(p, x, y, w, h, r))
}

fn rounded_into(p: &mut PathBuilder, x: f32, y: f32, w: f32, h: f32, r: f32) {
    // 원호를 3차 곡선으로 옮길 때의 비율
    let k = r * 0.447_7;
    let (right, bottom) = (x + w, y + h);
    p.move_to(x + r, y);
    p.line_to(right - r, y);
    p.cubic_to(right - k, y, right, y + k, right, y + r);
    p.line_to(right, bottom - r);
    p.cubic_to(right, bottom - k, right - k, bottom, right - r, bottom);
    p.line_to(x + r, bottom);
    p.cubic_to(x + k, bottom, x, bottom - k, x, bottom - r);
    p.line_to(x, y + r);
    p.cubic_to(x, y + k, x + k, y, x + r, y);
    p.close();
}

/// 그림 좌표를 픽셀로 옮기는 변환. 발이 작업 표시줄을 향하게 돌린다
fn placement(edge: Edge, scale: f32) -> Transform {
    let angle = match edge {
        Edge::Bottom => 0.0,
        Edge::Left => 90.0,
        Edge::Top => 180.0,
        Edge::Right => -90.0,
    };
    let half = SIZE / 2.0;
    Transform::from_scale(scale, scale)
        .pre_concat(Transform::from_rotate_at(angle, half, half))
        .pre_concat(Transform::from_translate(half, SIZE))
}

/// 배지 가운데의 픽셀 자리
pub fn badge_center(edge: Edge, scale: f32) -> (f32, f32) {
    spot(edge, scale, 25.0, -72.0)
}

fn spot(edge: Edge, scale: f32, x: f32, y: f32) -> (f32, f32) {
    let mut point = Point::from_xy(x, y);
    placement(edge, scale).map_point(&mut point);
    (point.x, point.y)
}

/// 창에 담을 그림의 한 변(픽셀)
pub fn sprite_pixels(scale: f32) -> i32 {
    (SIZE * scale).round() as i32
}

/// `forward`는 그림의 오른쪽을 보면 1, 왼쪽을 보면 -1
pub fn sprite(character: Character, frame: Frame, forward: i8, edge: Edge, scale: f32) -> Pixmap {
    let side = sprite_pixels(scale).max(1) as u32;
    let mut pixmap = Pixmap::new(side, side).expect("그림 크기");
    let rig = Rig::of(frame);
    let flip = f32::from(forward);
    Pen {
        pixmap: &mut pixmap,
        at: placement(edge, scale).pre_scale(flip, 1.0),
    }
    .with(
        Transform::from_scale(1.6 - 0.6 * rig.squash, rig.squash),
        |pen| draw(character, &rig, pen),
    );
    if let Some(sleep) = rig.sleep {
        snore(&mut pixmap, edge, scale, sleep);
    }
    pixmap
}

/// 트레이 아이콘. 얼굴이 꽉 차게 그린다
pub fn icon(character: Character, side: u32) -> Pixmap {
    let mut pixmap = Pixmap::new(side.max(1), side.max(1)).expect("아이콘 크기");
    let scale = side as f32 / 76.0;
    let at = Transform::from_scale(scale, scale).pre_translate(38.0, 75.0);
    let mut rig = Rig::standing();
    rig.look = 0.0;
    draw(
        character,
        &rig,
        &mut Pen {
            pixmap: &mut pixmap,
            at,
        },
    );
    pixmap
}

fn draw(character: Character, rig: &Rig, pen: &mut Pen) {
    if !rig.sitting {
        legs(character, rig, pen);
    }
    match character {
        Character::Robot => robot(rig, pen),
        Character::Bell => bell(rig, pen),
        Character::Bird => bird(rig, pen),
    }
    // 앉으면 발이 몸 앞으로 나온다
    if rig.sitting {
        legs(character, rig, pen);
    }
}

/// 코 고는 z. 돌리거나 뒤집으면 읽히지 않으므로 늘 똑바로, 배지 반대쪽에 그린다
fn snore(pixmap: &mut Pixmap, edge: Edge, scale: f32, sleep: f32) {
    for (i, size) in [6.0_f32, 8.5].into_iter().enumerate() {
        let rise = (sleep + i as f32 * 0.5) % 1.0;
        let (x, y) = spot(
            edge,
            scale,
            -22.0 - 6.0 * i as f32 - 4.0 * rise,
            -58.0 - 7.0 * i as f32 - 6.0 * rise,
        );
        let half = size / 2.0;
        let z = path(|p| {
            p.move_to(-half, -half);
            p.line_to(half, -half);
            p.line_to(-half, half);
            p.line_to(half, half);
        });
        let mut pen = Pen {
            pixmap,
            at: Transform::from_translate(x, y).pre_scale(scale, scale),
        };
        pen.line(&z, 4.6, WHITE);
        pen.line(&z, 2.0, INK);
    }
}

/// 몸을 `rig`의 높이와 기울기에 둔다. 앉으면 `sit`만큼 내려앉는다
fn body(rig: &Rig, pen: &mut Pen, sit: f32, draw: impl FnOnce(&mut Pen)) {
    let down = if rig.sitting { sit } else { 0.0 };
    let at = Transform::from_translate(0.0, down - rig.bob)
        .pre_concat(Transform::from_rotate_at(rig.tilt, 0.0, -20.0));
    pen.with(at, draw);
}

/// 다리 두 개. `hip`은 몸에 붙은 자리(가운데에서의 거리, 높이)
fn legs(character: Character, rig: &Rig, pen: &mut Pen) {
    let (hip, width, leg, shoe) = match character {
        Character::Robot => ((9.0, -14.0), 4.5, METAL, SCREEN),
        Character::Bell => ((8.0, -12.0), 3.6, CLAPPER, SHOE),
        Character::Bird => ((7.0, -12.0), 2.6, BEAK, BEAK),
    };
    for (side, foot) in [(-1.0, rig.feet[0]), (1.0, rig.feet[1])] {
        let hip_x = side * hip.0;
        let (x, y) = if rig.sitting {
            (hip_x + side * 5.0, -5.0)
        } else {
            (hip_x + foot.x, -4.5 - foot.lift)
        };
        if !rig.sitting {
            pen.limb(&segment(hip_x, hip.1 - rig.bob, x, y - 1.0), width, leg);
        }
        pen.part(&rounded(x - 5.5, y - 2.5, 12.5, 5.0, 2.4), shoe);
    }
}

fn eyes(rig: &Rig, pen: &mut Pen, x: f32, y: f32, gap: f32, size: f32, color: Rgb) {
    for side in [-1.0, 1.0] {
        let cx = x + side * gap;
        match rig.eyes {
            Eyes::Open => pen.fill(&oval(cx, y, size, size * 1.25), color),
            Eyes::Wide => pen.fill(&oval(cx, y, size * 1.35, size * 1.6), color),
            Eyes::Closed => pen.line(
                &path(|p| {
                    p.move_to(cx - size * 1.2, y);
                    p.quad_to(cx, y + size * 1.4, cx + size * 1.2, y);
                }),
                size * 0.75,
                color,
            ),
            Eyes::Happy => pen.line(
                &path(|p| {
                    p.move_to(cx - size * 1.3, y + size * 0.6);
                    p.quad_to(cx, y - size * 1.8, cx + size * 1.3, y + size * 0.6);
                }),
                size * 0.8,
                color,
            ),
        }
    }
}

/// 어깨에서 `length`만큼 뻗은 손의 자리. `raise`가 0이면 아래로, 1이면 위로
fn hand(x: f32, y: f32, side: f32, raise: f32, length: f32) -> (f32, f32) {
    let angle = (65.0 - 105.0 * raise).to_radians();
    (x + side * length * angle.cos(), y + length * angle.sin())
}

/// 네모난 몸에 화면 얼굴, 더듬이가 달린 로봇
fn robot(rig: &Rig, pen: &mut Pen) {
    const BODY: Rgb = Rgb(0x3f, 0xb8, 0xaf);
    const LIGHT: Rgb = Rgb(0x8f, 0xe3, 0xd6);
    const GLOW: Rgb = Rgb(0x9b, 0xf6, 0xff);
    const LAMP: Rgb = Rgb(0xff, 0xc8, 0x57);
    const DIM: Rgb = Rgb(0xf0, 0x6c, 0x64);

    body(rig, pen, 9.0, |pen| {
        for (side, raise) in [(-1.0, rig.arms[0]), (1.0, rig.arms[1])] {
            let (x, y) = hand(side * 20.0, -29.0, side, raise, 12.0);
            pen.limb(&segment(side * 20.0, -29.0, x, y), 4.5, METAL);
            pen.part(&oval(x, y, 3.4, 3.4), BODY);
        }
        pen.limb(&segment(0.0, -60.0, 0.0, -68.0), 1.6, METAL);
        pen.part(
            &oval(0.0, -71.0, 4.2, 4.2),
            if rig.ringing { LAMP } else { DIM },
        );
        pen.part(&rounded(-26.0, -48.0, 6.0, 13.0, 2.5), METAL);
        pen.part(&rounded(20.0, -48.0, 6.0, 13.0, 2.5), METAL);
        pen.part(&rounded(-22.0, -61.0, 44.0, 47.0, 11.0), BODY);
        pen.fill(&rounded(-15.0, -58.5, 22.0, 3.0, 1.5), LIGHT);
        let face = rig.look * 2.5;
        pen.fill(&rounded(-17.0 + face, -53.0, 34.0, 24.0, 7.0), SCREEN);
        let x = rig.look * 5.5;
        eyes(rig, pen, x, -43.0, 7.5, 2.7, GLOW);
        let smile = if rig.eyes == Eyes::Wide {
            oval(x, -34.5, 2.0, 2.2)
        } else {
            path(|p| {
                p.move_to(x - 3.0, -36.0);
                p.quad_to(x, -33.0, x + 3.0, -36.0);
            })
        };
        pen.line(&smile, 1.5, GLOW);
        pen.fill(&oval(-6.0, -21.5, 2.2, 2.2), LAMP);
        pen.fill(&oval(0.0, -21.5, 2.2, 2.2), WHITE);
        pen.fill(&oval(6.0, -21.5, 2.2, 2.2), DIM);
    });
}

/// 통통한 종. 알림이 오면 몸을 흔들어 울린다
fn bell(rig: &Rig, pen: &mut Pen) {
    const GOLD: Rgb = Rgb(0xff, 0xc9, 0x3c);
    const SHINE: Rgb = Rgb(0xff, 0xe9, 0xa8);
    const RIM: Rgb = Rgb(0xe8, 0x9b, 0x1c);

    body(rig, pen, 4.0, |pen| {
        let swing = -rig.tilt * 1.2 - rig.feet[0].x * 0.4;
        pen.part(&oval(swing, -11.0, 5.0, 5.0), CLAPPER);
        for (side, raise) in [(-1.0, rig.arms[0]), (1.0, rig.arms[1])] {
            let (x, y) = hand(side * 19.0, -30.0, side, raise, 11.0);
            pen.limb(&segment(side * 17.0, -30.0, x, y), 4.0, RIM);
        }
        pen.line(&oval(0.0, -66.0, 4.5, 4.5), 6.4, INK);
        pen.line(&oval(0.0, -66.0, 4.5, 4.5), 2.8, RIM);
        let dome = path(|p| {
            p.move_to(-27.0, -17.0);
            p.cubic_to(-19.0, -24.0, -21.0, -34.0, -19.0, -44.0);
            p.cubic_to(-17.0, -56.0, -9.0, -62.0, 0.0, -62.0);
            p.cubic_to(9.0, -62.0, 17.0, -56.0, 19.0, -44.0);
            p.cubic_to(21.0, -34.0, 19.0, -24.0, 27.0, -17.0);
            p.close();
        });
        pen.part(&dome, GOLD);
        pen.line(
            &path(|p| {
                p.move_to(-13.0, -42.0);
                p.cubic_to(-12.0, -50.0, -9.0, -54.0, -4.0, -56.0);
            }),
            3.0,
            SHINE,
        );
        pen.part(&rounded(-29.0, -20.0, 58.0, 7.0, 3.5), RIM);
        let x = rig.look * 6.0;
        eyes(rig, pen, x, -38.0, 7.0, 2.5, INK);
        pen.fill(&oval(x - 11.5, -32.0, 2.8, 1.9), BLUSH);
        pen.fill(&oval(x + 11.5, -32.0, 2.8, 1.9), BLUSH);
        if rig.eyes == Eyes::Wide || rig.ringing {
            pen.fill(&oval(x, -30.5, 2.8, 3.4), CLAPPER);
        } else {
            pen.line(
                &path(|p| {
                    p.move_to(x - 2.5, -32.0);
                    p.quad_to(x, -29.6, x + 2.5, -32.0);
                }),
                1.5,
                INK,
            );
        }
    });
    if rig.ringing {
        for side in [-1.0_f32, 1.0] {
            for (x, half) in [(29.0, 5.0), (35.0, 8.0)] {
                let wave = path(|p| {
                    p.move_to(side * x, -48.0 - half - rig.bob);
                    p.quad_to(
                        side * (x + 4.0),
                        -48.0 - rig.bob,
                        side * x,
                        -48.0 + half - rig.bob,
                    );
                });
                pen.line(&wave, 4.4, INK);
                pen.line(&wave, 2.0, GOLD);
            }
        }
    }
}

/// 편지 가방을 멘 네모난 새. 알림이 오면 편지를 들어 보인다
fn bird(rig: &Rig, pen: &mut Pen) {
    const FEATHER: Rgb = Rgb(0xf4, 0x7c, 0x6c);
    const WING: Rgb = Rgb(0xd6, 0x55, 0x55);
    const BELLY: Rgb = Rgb(0xff, 0xe3, 0xd3);
    const BAG: Rgb = Rgb(0x5b, 0x6c, 0xb8);

    body(rig, pen, 8.0, |pen| {
        for lift in [0.0, 6.0] {
            pen.part(
                &path(|p| {
                    p.move_to(-18.0, -24.0 - lift);
                    p.line_to(-33.0, -25.0 - lift * 1.6);
                    p.line_to(-31.0, -31.0 - lift * 1.6);
                    p.line_to(-18.0, -32.0 - lift);
                    p.close();
                }),
                WING,
            );
        }
        for (x, tip) in [(-4.0, -9.0), (1.0, 0.0), (6.0, 8.0)] {
            pen.limb(&segment(x, -58.0, tip, -68.0), 2.6, WING);
        }
        pen.part(&rounded(-21.0, -60.0, 42.0, 48.0, 7.0), FEATHER);
        let face = rig.look * 5.0;
        pen.fill(&rounded(-12.0 + face, -34.0, 24.0, 20.0, 7.0), BELLY);
        pen.line(&segment(-20.0, -40.0, 13.0, -18.0), 3.0, BAG);
        eyes(rig, pen, face, -47.0, 9.0, 2.8, INK);
        pen.fill(&oval(face - 13.0, -40.5, 2.8, 1.9), BLUSH);
        pen.fill(&oval(face + 13.0, -40.5, 2.8, 1.9), BLUSH);
        let open = if rig.eyes == Eyes::Wide { 3.0 } else { 0.0 };
        let beak = path(|p| {
            p.move_to(face - 5.0, -43.0);
            p.quad_to(face, -46.0, face + 5.0, -43.0);
            p.line_to(face + rig.look * 5.0, -36.0 + open);
            p.close();
        });
        pen.line(&beak, 2.4, INK);
        pen.fill(&beak, BEAK);
        if !rig.ringing {
            letter(pen, 13.0, -19.0, BAG);
        }
        for (side, raise) in [(-1.0, rig.arms[0]), (1.0, rig.arms[1])] {
            let turn = -side * (12.0 + 125.0 * raise);
            pen.with(Transform::from_rotate_at(turn, side * 21.0, -38.0), |pen| {
                pen.part(&oval(side * 21.5, -30.0, 5.0, 10.0), WING);
            });
        }
        if rig.ringing {
            letter(pen, 0.0, -67.0, WHITE);
        }
    });
}

/// 봉투
fn letter(pen: &mut Pen, x: f32, y: f32, color: Rgb) {
    let flap = path(|p| {
        p.move_to(x - 8.0, y - 5.0);
        p.line_to(x, y + 1.0);
        p.line_to(x + 8.0, y - 5.0);
    });
    pen.part(&rounded(x - 9.0, y - 6.0, 18.0, 12.0, 2.0), color);
    pen.line(&flap, 1.5, INK);
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::motion::LAND_FRAMES;

    fn frames() -> Vec<Frame> {
        [
            (Mode::Walk, WALK_FRAMES),
            (Mode::Stand, 3),
            (Mode::Doze, DOZE_FRAMES),
            (Mode::Alert, HOP_FRAMES + 2),
            (Mode::Held, HELD_FRAMES),
            (Mode::Fall, 1),
            (Mode::Land, LAND_FRAMES),
        ]
        .into_iter()
        .flat_map(|(mode, count)| (0..count).map(move |index| Frame { mode, index }))
        .collect()
    }

    fn alpha(pixmap: &Pixmap, x: u32, y: u32) -> u8 {
        pixmap.pixel(x, y).unwrap().alpha()
    }

    const STAND: Frame = Frame {
        mode: Mode::Stand,
        index: 0,
    };

    #[test]
    fn every_pose_fits_the_window_on_every_edge() {
        for character in Character::ALL {
            for frame in frames() {
                for edge in [Edge::Bottom, Edge::Top, Edge::Left, Edge::Right] {
                    let picture = sprite(character, frame, 1, edge, 1.0);
                    let last = picture.width() - 1;
                    // 발이 닿는 변만 그림이 닿을 수 있다. 다른 변에 닿으면 잘린 것이다
                    for i in 0..=last {
                        let sides = [
                            (Edge::Bottom, alpha(&picture, i, last)),
                            (Edge::Top, alpha(&picture, i, 0)),
                            (Edge::Left, alpha(&picture, 0, i)),
                            (Edge::Right, alpha(&picture, last, i)),
                        ];
                        for (side, alpha) in sides {
                            assert!(
                                side == edge || alpha == 0,
                                "{character:?} {frame:?} {edge:?}: {side:?} 변에 닿았다"
                            );
                        }
                    }
                }
            }
        }
    }

    #[test]
    fn corners_are_empty_and_the_body_is_solid() {
        for character in Character::ALL {
            for scale in [1.0, 1.5, 2.0] {
                let picture = sprite(character, STAND, 1, Edge::Bottom, scale);
                assert_eq!(picture.width() as i32, sprite_pixels(scale));
                let at = |x: f32, y: f32| alpha(&picture, (x * scale) as u32, (y * scale) as u32);
                assert_eq!(at(2.0, 2.0), 0);
                assert_eq!(at(85.0, 2.0), 0);
                assert_eq!(at(44.0, 55.0), 255);
            }
        }
    }

    #[test]
    fn feet_touch_the_floor() {
        for character in Character::ALL {
            let picture = sprite(character, STAND, 1, Edge::Bottom, 1.0);
            let row = picture.height() - 1;
            assert!((0..picture.width()).any(|x| alpha(&picture, x, row) > 0));
        }
    }

    #[test]
    fn bigger_scales_are_drawn_again_not_stretched() {
        let small = sprite(Character::Robot, STAND, 1, Edge::Bottom, 1.0);
        let big = sprite(Character::Robot, STAND, 1, Edge::Bottom, 2.0);
        let doubled = (0..big.height())
            .flat_map(|y| (0..big.width()).map(move |x| (x, y)))
            .filter(|(x, y)| big.pixel(*x, *y) != small.pixel(x / 2, y / 2))
            .count();
        assert!(doubled > 200);
    }

    #[test]
    fn walking_frames_and_both_directions_differ() {
        for character in Character::ALL {
            let walk = |index, forward| {
                let frame = Frame {
                    mode: Mode::Walk,
                    index,
                };
                sprite(character, frame, forward, Edge::Bottom, 1.0).take()
            };
            assert_ne!(walk(0, 1), walk(2, 1));
            assert_ne!(walk(0, 1), walk(0, -1));
        }
    }

    #[test]
    fn keys_name_every_character() {
        for character in Character::ALL {
            assert_eq!(Character::from_key(character.key()), Some(character));
        }
        assert_eq!(Character::from_key("cat"), None);
    }
}
