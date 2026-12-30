//! 캐릭터의 움직임. 길이는 100% 배율의 픽셀, 시간은 초다.

/// 캐릭터 그림의 한 변. 바닥에 닿은 이만큼의 정사각형 안에 그린다
pub const SIZE: f32 = 88.0;

const WALK_SPEED: f32 = 26.0;
const GRAVITY: f32 = 1500.0;
/// 걷는 동안 자리를 바꾸는 간격
const WALK_STEP: f32 = 0.05;
const WALK_FRAME: f32 = 0.12;
pub const WALK_FRAMES: u8 = 8;
const DOZE_FRAME: f32 = 0.8;
pub const DOZE_FRAMES: u8 = 4;
const HELD_FRAME: f32 = 0.12;
pub const HELD_FRAMES: u8 = 4;
const HOP_FRAME: f32 = 0.08;
/// 알림이 왔을 때 깡충 뛰는 그림 수. 그 뒤의 둘은 손을 흔든다
pub const HOP_FRAMES: u8 = 6;
const WAVE_FRAME: f32 = 0.4;
const LAND_FRAME: f32 = 0.07;
pub const LAND_FRAMES: u8 = 3;

/// 서 있는 동안의 그림: (끝나는 때, 그림 번호). 끝까지 가면 처음부터
const STAND: [(f32, u8); 6] = [(3.4, 0), (3.55, 1), (5.5, 0), (7.0, 2), (7.15, 1), (8.0, 0)];

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub enum Mode {
    Walk,
    Stand,
    /// 앉아 존다
    Doze,
    /// 알림이 와서 이쪽을 본다
    Alert,
    /// 마우스에 들렸다
    Held,
    Fall,
    Land,
}

/// 그릴 그림 하나
#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub struct Frame {
    pub mode: Mode,
    pub index: u8,
}

pub struct Mover {
    mode: Mode,
    /// 이 동작에 들어온 뒤 지난 시간
    age: f32,
    /// 걷기·서기·졸기가 끝날 때까지
    left: f32,
    pos: f32,
    height: f32,
    fall_speed: f32,
    facing: i8,
    pinned: bool,
    calm: bool,
    waiting: bool,
    /// 재는 동안 한 동작만 한다
    only: Option<Mode>,
    random: Random,
}

impl Mover {
    pub fn new(seed: u64) -> Mover {
        let mut random = Random(seed | 1);
        let facing = if random.unit() < 0.5 { -1 } else { 1 };
        Mover {
            mode: Mode::Stand,
            age: 0.0,
            left: 1.5,
            pos: 0.0,
            height: 0.0,
            fall_speed: 0.0,
            facing,
            pinned: false,
            calm: false,
            waiting: false,
            only: None,
            random,
        }
    }

    pub fn mode(&self) -> Mode {
        self.mode
    }

    pub fn pos(&self) -> f32 {
        self.pos
    }

    pub fn height(&self) -> f32 {
        self.height
    }

    /// 바닥 선을 따라 커지는 쪽을 보면 1
    pub fn facing(&self) -> i8 {
        self.facing
    }

    pub fn pinned(&self) -> bool {
        self.pinned
    }

    pub fn put(&mut self, pos: f32) {
        self.pos = pos;
    }

    /// 말풍선을 띄울 수 있나. 들려 있거나 떨어지는 동안은 미룬다
    pub fn on_floor(&self) -> bool {
        !matches!(self.mode, Mode::Held | Mode::Fall | Mode::Land)
    }

    /// 한자리에 두기
    pub fn set_pinned(&mut self, pinned: bool) {
        self.pinned = pinned;
        self.settle_down();
    }

    /// Windows의 "애니메이션 끄기". 걷지도 졸지도 않고 선다
    pub fn set_calm(&mut self, calm: bool) {
        if self.calm != calm {
            self.calm = calm;
            self.settle_down();
        }
    }

    /// 목록이나 메뉴가 떠 있는 동안 자리를 뜨지 않는다
    pub fn set_waiting(&mut self, waiting: bool) {
        if self.waiting != waiting {
            self.waiting = waiting;
            self.settle_down();
        }
    }

    pub fn set_only(&mut self, mode: Mode) {
        self.only = Some(mode);
        self.enter(mode);
    }

    /// "애니메이션 끄기"가 한 동작만 하기보다 먼저다
    fn only(&self) -> Option<Mode> {
        self.only.filter(|_| !self.calm)
    }

    /// 알림이 왔다. 말풍선이 닫힐 때 `finish_alert`를 부른다
    pub fn alert(&mut self) {
        if self.on_floor() {
            self.enter(Mode::Alert);
        }
    }

    pub fn finish_alert(&mut self) {
        if self.mode == Mode::Alert {
            self.enter(self.only().unwrap_or(Mode::Stand));
        }
    }

    pub fn grab(&mut self) {
        self.enter(Mode::Held);
    }

    pub fn drop_at(&mut self, pos: f32, height: f32) {
        self.pos = pos;
        self.fall_speed = 0.0;
        self.height = if self.calm { 0.0 } else { height.max(0.0) };
        self.enter(if self.calm {
            Mode::Stand
        } else if self.height > 0.0 {
            Mode::Fall
        } else {
            Mode::Land
        });
    }

    /// `length`는 걸을 수 있는 선의 길이
    pub fn tick(&mut self, dt: f32, length: f32) {
        let dt = dt.max(0.0);
        self.age += dt;
        match self.mode {
            Mode::Walk => self.walk(dt.min(0.2), length),
            Mode::Stand | Mode::Doze => self.count_down(dt),
            Mode::Fall => {
                let dt = dt.min(0.05);
                self.fall_speed += GRAVITY * dt;
                self.height = (self.height - self.fall_speed * dt).max(0.0);
                if self.height == 0.0 {
                    self.enter(Mode::Land);
                }
            }
            Mode::Land => {
                if self.age >= LAND_FRAME * f32::from(LAND_FRAMES) {
                    self.enter(Mode::Stand);
                }
            }
            Mode::Alert | Mode::Held => {}
        }
        if self.mode != Mode::Held {
            let half = (SIZE / 2.0).min(length / 2.0);
            self.pos = self.pos.clamp(half, length - half);
        }
    }

    fn walk(&mut self, dt: f32, length: f32) {
        self.pos += WALK_SPEED * dt * f32::from(self.facing);
        if self.pos <= SIZE / 2.0 {
            self.facing = 1;
        } else if self.pos >= length - SIZE / 2.0 {
            self.facing = -1;
        }
        self.count_down(dt);
    }

    fn count_down(&mut self, dt: f32) {
        self.left -= dt;
        if self.left <= 0.0 {
            self.next();
        }
    }

    /// 지금 동작을 마치고 다음 동작을 고른다
    fn next(&mut self) {
        if let Some(only) = self.only() {
            return self.enter(only);
        }
        let next = match self.mode {
            Mode::Walk | Mode::Doze => Mode::Stand,
            _ if self.calm || self.waiting => Mode::Stand,
            _ if self.random.unit() < 0.25 => Mode::Doze,
            _ if self.pinned => Mode::Stand,
            _ => Mode::Walk,
        };
        if next == Mode::Walk && self.random.unit() < 0.4 {
            self.facing = -self.facing;
        }
        self.enter(next);
    }

    /// 조건이 바뀌어 지금 동작을 이어 갈 수 없으면 선다
    fn settle_down(&mut self) {
        let stop = match self.mode {
            Mode::Walk => self.pinned || self.calm || self.waiting,
            Mode::Doze => self.calm || self.waiting,
            _ => false,
        };
        if stop {
            self.enter(Mode::Stand);
        }
    }

    fn enter(&mut self, mode: Mode) {
        self.mode = mode;
        self.age = 0.0;
        self.left = match mode {
            Mode::Walk => self.random.between(8.0, 22.0),
            Mode::Stand => self.random.between(4.0, 10.0),
            Mode::Doze => self.random.between(25.0, 70.0),
            _ => 0.0,
        };
    }

    pub fn frame(&self) -> Frame {
        let step = |length: f32| (self.age / length) as u32;
        let index = match self.mode {
            Mode::Alert if self.calm => HOP_FRAMES,
            _ if self.calm => 0,
            Mode::Walk => (step(WALK_FRAME) % u32::from(WALK_FRAMES)) as u8,
            Mode::Stand => self.stand().1,
            Mode::Doze => (step(DOZE_FRAME) % u32::from(DOZE_FRAMES)) as u8,
            Mode::Alert if self.hopping() => (step(HOP_FRAME) as u8).min(HOP_FRAMES - 1),
            Mode::Alert => HOP_FRAMES + (step(WAVE_FRAME) % 2) as u8,
            Mode::Held => (step(HELD_FRAME) % u32::from(HELD_FRAMES)) as u8,
            Mode::Fall => 0,
            Mode::Land => (step(LAND_FRAME) as u8).min(LAND_FRAMES - 1),
        };
        Frame {
            mode: self.mode,
            index,
        }
    }

    /// 다음에 `tick`을 부를 때까지. 바뀔 것이 없으면 `None`
    pub fn next_delay(&self) -> Option<f32> {
        if self.calm && self.on_floor() {
            return None;
        }
        Some(match self.mode {
            Mode::Walk => WALK_STEP,
            Mode::Stand => self.stand().0.min(self.left.max(0.0)),
            Mode::Doze => DOZE_FRAME.min(self.left.max(0.0)),
            Mode::Alert if self.hopping() => HOP_FRAME,
            Mode::Alert => WAVE_FRAME,
            Mode::Held => HELD_FRAME,
            Mode::Fall => 0.015,
            Mode::Land => LAND_FRAME,
        })
    }

    fn hopping(&self) -> bool {
        self.age < HOP_FRAME * f32::from(HOP_FRAMES)
    }

    /// (이 그림이 끝날 때까지, 그림 번호)
    fn stand(&self) -> (f32, u8) {
        let at = self.age % STAND[STAND.len() - 1].0;
        let (end, index) = STAND
            .into_iter()
            .find(|(end, _)| at < *end)
            .unwrap_or(STAND[0]);
        (end - at, index)
    }
}

/// xorshift64. 움직임이 늘 같지만 않으면 되어 라이브러리를 들이지 않는다
struct Random(u64);

impl Random {
    fn unit(&mut self) -> f32 {
        self.0 ^= self.0 << 13;
        self.0 ^= self.0 >> 7;
        self.0 ^= self.0 << 17;
        (self.0 >> 40) as f32 / (1u64 << 24) as f32
    }

    fn between(&mut self, low: f32, high: f32) -> f32 {
        low + (high - low) * self.unit()
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::collections::HashSet;

    const LENGTH: f32 = 600.0;

    fn mover() -> Mover {
        let mut m = Mover::new(20261230);
        m.put(300.0);
        m
    }

    /// `next_delay`가 부르라는 때마다 불러 `seconds`초를 보낸다
    fn run(m: &mut Mover, seconds: f32, mut each: impl FnMut(&Mover)) {
        let mut spent = 0.0;
        while spent < seconds {
            let dt = m.next_delay().unwrap_or(1.0).max(0.01);
            m.tick(dt, LENGTH);
            spent += dt;
            each(m);
        }
    }

    #[test]
    fn walks_rests_and_dozes_without_leaving_the_floor() {
        let mut m = mover();
        let mut seen = HashSet::new();
        let mut turned = HashSet::new();
        run(&mut m, 1800.0, |m| {
            seen.insert(m.mode());
            turned.insert(m.facing());
            assert!(m.pos() >= SIZE / 2.0 && m.pos() <= LENGTH - SIZE / 2.0);
            assert_eq!(m.height(), 0.0);
        });
        assert_eq!(seen, HashSet::from([Mode::Walk, Mode::Stand, Mode::Doze]));
        assert_eq!(turned.len(), 2);
    }

    #[test]
    fn turns_around_at_the_end() {
        let mut m = mover();
        m.set_only(Mode::Walk);
        m.put(LENGTH);
        m.facing = 1;
        m.tick(0.05, LENGTH);
        assert_eq!(m.facing(), -1);
        let before = m.pos();
        m.tick(0.05, LENGTH);
        assert!(m.pos() < before);
    }

    #[test]
    fn a_floor_shorter_than_the_character_keeps_it_in_the_middle() {
        let mut m = mover();
        m.set_only(Mode::Walk);
        m.tick(0.05, 60.0);
        assert_eq!(m.pos(), 30.0);
    }

    #[test]
    fn a_notice_stops_it_until_the_bubble_closes() {
        let mut m = mover();
        m.enter(Mode::Walk);
        m.alert();
        let at = m.pos();
        run(&mut m, 6.0, |m| assert_eq!(m.mode(), Mode::Alert));
        assert_eq!(m.pos(), at);
        m.finish_alert();
        assert_eq!(m.mode(), Mode::Stand);
        m.enter(Mode::Walk);
        m.finish_alert();
        assert_eq!(m.mode(), Mode::Walk);
    }

    #[test]
    fn falls_after_being_dropped_and_walks_again() {
        let mut m = mover();
        m.grab();
        run(&mut m, 3.0, |m| assert_eq!(m.mode(), Mode::Held));
        m.alert();
        assert_eq!(m.mode(), Mode::Held);
        assert!(!m.on_floor());

        m.drop_at(200.0, 400.0);
        assert_eq!(m.mode(), Mode::Fall);
        let mut order = vec![Mode::Fall];
        let mut height = m.height();
        run(&mut m, 200.0, |m| {
            assert!(m.height() <= height && m.height() >= 0.0);
            height = m.height();
            if order.last() != Some(&m.mode()) {
                order.push(m.mode());
            }
        });
        assert_eq!(order[..3], [Mode::Fall, Mode::Land, Mode::Stand]);
        assert!(order.contains(&Mode::Walk));
    }

    #[test]
    fn dropped_outside_the_floor_comes_back_inside() {
        let mut m = mover();
        m.grab();
        m.drop_at(-500.0, 0.0);
        assert_eq!(m.mode(), Mode::Land);
        m.tick(0.01, LENGTH);
        assert_eq!(m.pos(), SIZE / 2.0);
    }

    #[test]
    fn pinned_never_walks_but_can_be_carried() {
        let mut m = mover();
        m.enter(Mode::Walk);
        m.set_pinned(true);
        let at = m.pos();
        run(&mut m, 900.0, |m| assert_ne!(m.mode(), Mode::Walk));
        assert_eq!(m.pos(), at);
        m.grab();
        m.drop_at(120.0, 50.0);
        run(&mut m, 60.0, |m| assert_ne!(m.mode(), Mode::Walk));
        assert_eq!(m.pos(), 120.0);
        m.set_pinned(false);
        let mut walked = false;
        run(&mut m, 300.0, |m| walked |= m.mode() == Mode::Walk);
        assert!(walked);
    }

    #[test]
    fn calm_stands_still_and_asks_for_no_ticks() {
        let mut m = mover();
        m.enter(Mode::Walk);
        m.set_calm(true);
        assert_eq!(m.mode(), Mode::Stand);
        assert_eq!(m.next_delay(), None);
        let still = m.frame();
        for _ in 0..500 {
            m.tick(1.0, LENGTH);
            assert_eq!(m.mode(), Mode::Stand);
            assert_eq!(m.frame(), still);
        }
        m.grab();
        m.drop_at(100.0, 300.0);
        assert_eq!((m.mode(), m.height()), (Mode::Stand, 0.0));
        m.alert();
        assert_eq!(m.frame().index, HOP_FRAMES);
        assert_eq!(m.next_delay(), None);
    }

    #[test]
    fn calm_comes_before_doing_only_one_thing() {
        let mut m = mover();
        m.set_only(Mode::Walk);
        m.set_calm(true);
        let at = m.pos();
        for _ in 0..60 {
            m.tick(1.0, LENGTH);
            assert_eq!(m.mode(), Mode::Stand);
        }
        m.alert();
        m.finish_alert();
        assert_eq!((m.mode(), m.pos()), (Mode::Stand, at));
        m.set_calm(false);
        run(&mut m, 11.0, |_| {});
        assert_eq!(m.mode(), Mode::Walk);
    }

    #[test]
    fn stays_while_the_list_is_open() {
        let mut m = mover();
        m.enter(Mode::Walk);
        m.set_waiting(true);
        run(&mut m, 300.0, |m| assert_eq!(m.mode(), Mode::Stand));
        m.set_waiting(false);
        let mut walked = false;
        run(&mut m, 300.0, |m| walked |= m.mode() == Mode::Walk);
        assert!(walked);
    }

    #[test]
    fn resting_wakes_far_less_often_than_walking() {
        let count = |mode| {
            let mut m = mover();
            m.set_only(mode);
            let mut ticks = 0;
            run(&mut m, 60.0, |_| ticks += 1);
            ticks
        };
        assert!(count(Mode::Walk) >= 1100);
        assert!(count(Mode::Doze) <= 90);
        assert!(count(Mode::Stand) <= 80);
    }

    #[test]
    fn standing_blinks_and_looks_around() {
        let mut m = mover();
        m.set_only(Mode::Stand);
        let mut seen = HashSet::new();
        run(&mut m, 120.0, |m| {
            seen.insert(m.frame().index);
        });
        assert_eq!(seen, HashSet::from([0, 1, 2]));
    }
}
