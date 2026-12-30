//! 알림 목록 창의 상태와 자리. 그리기는 `win::draw`가 한다. 길이는 100% 배율의 픽셀이다.

pub const WIDTH: f32 = 340.0;
pub const HEADER: f32 = 48.0;
pub const ROW: f32 = 72.0;
pub const FOOT: f32 = 8.0;
/// "모두 읽음"을 누를 수 있는 폭 (오른쪽 끝에서)
pub const READ_ALL: f32 = 92.0;
const MOST_ROWS: usize = 6;

/// 마우스나 키보드가 가리키는 곳
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Spot {
    ReadAll,
    Row(usize),
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Key {
    Up,
    Down,
    Home,
    End,
    Tab,
}

#[derive(Clone, Debug)]
pub struct Panel {
    /// 맨 위에 보이는 줄
    pub top: usize,
    /// 한 번에 보이는 줄 수
    pub rows: usize,
    pub hover: Option<Spot>,
    pub cursor: Option<Spot>,
}

impl Panel {
    /// `room`은 창이 쓸 수 있는 높이
    pub fn new(count: usize, room: f32) -> Panel {
        let fit = ((room - HEADER - FOOT) / ROW).floor().max(1.0) as usize;
        Panel {
            top: 0,
            rows: fit.min(MOST_ROWS).min(count.max(1)),
            hover: None,
            cursor: None,
        }
    }

    pub fn height(&self) -> f32 {
        HEADER + ROW * self.rows as f32 + FOOT
    }

    pub fn spot(&self, x: f32, y: f32, count: usize) -> Option<Spot> {
        if !(0.0..WIDTH).contains(&x) || y < 0.0 {
            return None;
        }
        if y < HEADER {
            return (x >= WIDTH - READ_ALL).then_some(Spot::ReadAll);
        }
        let shown = ((y - HEADER) / ROW) as usize;
        let row = self.top + shown;
        (shown < self.rows && row < count).then_some(Spot::Row(row))
    }

    pub fn scroll(&mut self, rows: i32, count: usize) {
        let last = count.saturating_sub(self.rows) as i64;
        self.top = (self.top as i64 + i64::from(rows)).clamp(0, last) as usize;
    }

    pub fn press(&mut self, key: Key, count: usize) {
        if count == 0 {
            return;
        }
        let next = match (key, self.cursor) {
            (Key::Home, _) | (Key::Down | Key::Tab, Some(Spot::ReadAll)) => Spot::Row(0),
            (Key::End, _) => Spot::Row(count - 1),
            (_, None) => Spot::Row(self.top),
            (Key::Up, Some(Spot::Row(i))) if i > 0 => Spot::Row(i - 1),
            (Key::Up | Key::Tab, _) => Spot::ReadAll,
            (Key::Down, Some(Spot::Row(i))) => Spot::Row((i + 1).min(count - 1)),
        };
        self.cursor = Some(next);
        if let Spot::Row(i) = next {
            self.top = self.top.clamp((i + 1).saturating_sub(self.rows), i);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn grows_with_the_list_and_fits_the_screen() {
        assert_eq!(Panel::new(8, 1000.0).rows, 6);
        assert_eq!(Panel::new(2, 1000.0).rows, 2);
        assert_eq!(Panel::new(0, 1000.0).rows, 1);
        assert_eq!(Panel::new(8, 10.0).rows, 1);
        assert!(Panel::new(8, 300.0).height() <= 300.0);
    }

    #[test]
    fn finds_what_is_under_the_mouse() {
        let mut panel = Panel::new(8, 1000.0);
        assert_eq!(panel.spot(10.0, 10.0, 8), None);
        assert_eq!(panel.spot(WIDTH - 10.0, 10.0, 8), Some(Spot::ReadAll));
        assert_eq!(panel.spot(10.0, HEADER, 8), Some(Spot::Row(0)));
        panel.scroll(2, 8);
        assert_eq!(panel.spot(10.0, HEADER + ROW, 8), Some(Spot::Row(3)));
        assert_eq!(panel.spot(10.0, panel.height() - 1.0, 8), None);
        assert_eq!(panel.spot(-1.0, 100.0, 8), None);
        assert_eq!(Panel::new(1, 1000.0).spot(10.0, HEADER + ROW, 1), None);
    }

    #[test]
    fn scrolling_stops_at_both_ends() {
        let mut panel = Panel::new(8, 1000.0);
        panel.scroll(-3, 8);
        assert_eq!(panel.top, 0);
        panel.scroll(99, 8);
        assert_eq!(panel.top, 2);
        panel.scroll(1, 3);
        assert_eq!(panel.top, 0);
    }

    #[test]
    fn keys_move_through_every_row_and_keep_it_in_view() {
        let mut panel = Panel::new(8, 1000.0);
        for i in 0..8 {
            panel.press(Key::Down, 8);
            assert_eq!(panel.cursor, Some(Spot::Row(i)));
            assert!((panel.top..panel.top + panel.rows).contains(&i));
        }
        panel.press(Key::Down, 8);
        assert_eq!(panel.cursor, Some(Spot::Row(7)));
        panel.press(Key::Home, 8);
        assert_eq!((panel.cursor, panel.top), (Some(Spot::Row(0)), 0));
        panel.press(Key::Up, 8);
        assert_eq!(panel.cursor, Some(Spot::ReadAll));
        panel.press(Key::Tab, 8);
        assert_eq!(panel.cursor, Some(Spot::Row(0)));
        panel.press(Key::End, 8);
        assert_eq!(panel.top, 2);
        panel.press(Key::Tab, 8);
        assert_eq!(panel.cursor, Some(Spot::ReadAll));
        let mut empty = Panel::new(0, 1000.0);
        empty.press(Key::Down, 0);
        assert_eq!(empty.cursor, None);
    }
}
