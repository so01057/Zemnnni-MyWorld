//! 자리 계산. 화면 좌표(픽셀)만 다루고 Windows API를 부르지 않는다.

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct Rect {
    pub left: i32,
    pub top: i32,
    pub right: i32,
    pub bottom: i32,
}

impl Rect {
    pub const fn new(left: i32, top: i32, right: i32, bottom: i32) -> Rect {
        Rect {
            left,
            top,
            right,
            bottom,
        }
    }

    pub fn width(&self) -> i32 {
        self.right - self.left
    }

    pub fn height(&self) -> i32 {
        self.bottom - self.top
    }

    pub fn center(&self) -> (i32, i32) {
        (self.left + self.width() / 2, self.top + self.height() / 2)
    }

    pub fn covers(&self, other: &Rect) -> bool {
        self.left <= other.left
            && self.top <= other.top
            && self.right >= other.right
            && self.bottom >= other.bottom
    }

    /// 겹친 넓이
    pub fn overlap(&self, other: &Rect) -> i64 {
        let w = self.right.min(other.right) - self.left.max(other.left);
        let h = self.bottom.min(other.bottom) - self.top.max(other.top);
        i64::from(w.max(0)) * i64::from(h.max(0))
    }
}

/// 작업 표시줄이 붙은 화면 변
#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub enum Edge {
    Bottom,
    Top,
    Left,
    Right,
}

#[derive(Clone, Debug, PartialEq)]
pub struct Monitor {
    pub name: String,
    pub area: Rect,
    /// 배율. 100%가 1.0
    pub scale: f32,
    pub primary: bool,
}

/// 캐릭터가 딛는 선. 작업 표시줄의 안쪽 변이다
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Floor {
    pub edge: Edge,
    /// 선의 자리. 아래·위면 y, 왼쪽·오른쪽이면 x
    pub line: i32,
    /// 선을 따라 걷는 범위. 아래·위면 x, 왼쪽·오른쪽이면 y
    pub start: i32,
    pub end: i32,
}

/// 작업 표시줄이 화면의 어느 변에 있나. 자동 숨김으로 화면 밖에 밀려나 있어도 맞는다
pub fn edge_of(area: &Rect, bar: &Rect) -> Edge {
    let (ax, ay) = area.center();
    let (bx, by) = bar.center();
    if bar.width() >= bar.height() {
        if by >= ay {
            Edge::Bottom
        } else {
            Edge::Top
        }
    } else if bx >= ax {
        Edge::Right
    } else {
        Edge::Left
    }
}

/// 작업 표시줄이 어느 모니터의 것인가.
///
/// 숨은 작업 표시줄은 몇 픽셀만 제 모니터에 남고 나머지는 옆 모니터에 걸친다.
/// 그래서 통째로 든 모니터가 없으면 앞서 알던 모니터(`last`), 그것도 없으면 조금만 걸친 쪽으로 본다.
pub fn owner_of(bar: &Rect, monitors: &[Monitor], last: Option<&str>) -> Option<usize> {
    if let Some(i) = monitors.iter().position(|m| m.area.covers(bar)) {
        return Some(i);
    }
    let touches = |m: &Monitor| m.area.overlap(bar) > 0;
    if let Some(i) = monitors
        .iter()
        .position(|m| Some(m.name.as_str()) == last && touches(m))
    {
        return Some(i);
    }
    (0..monitors.len())
        .filter(|i| touches(&monitors[*i]))
        .min_by_key(|i| monitors[*i].area.overlap(bar))
}

/// 점에서 가장 가까운 모니터
pub fn nearest((x, y): (i32, i32), monitors: &[Monitor]) -> Option<usize> {
    let away = |a: &Rect| {
        let dx = i64::from((a.left - x).max(x - a.right + 1).max(0));
        let dy = i64::from((a.top - y).max(y - a.bottom + 1).max(0));
        dx * dx + dy * dy
    };
    (0..monitors.len()).min_by_key(|i| away(&monitors[*i].area))
}

/// 작업 표시줄이 없는 모니터는 화면의 아래 변이 바닥이다
pub fn floor_of(area: &Rect, bar: Option<&Rect>) -> Floor {
    let Some(bar) = bar else {
        return Floor {
            edge: Edge::Bottom,
            line: area.bottom,
            start: area.left,
            end: area.right,
        };
    };
    let edge = edge_of(area, bar);
    let line = match edge {
        Edge::Bottom => bar.top.clamp(area.top, area.bottom),
        Edge::Top => bar.bottom.clamp(area.top, area.bottom),
        Edge::Left => bar.right.clamp(area.left, area.right),
        Edge::Right => bar.left.clamp(area.left, area.right),
    };
    let (start, end) = match edge {
        Edge::Bottom | Edge::Top => (area.left, area.right),
        Edge::Left | Edge::Right => (area.top, area.bottom),
    };
    Floor {
        edge,
        line,
        start,
        end,
    }
}

impl Floor {
    pub fn length(&self) -> i32 {
        self.end - self.start
    }

    /// 캐릭터 창의 자리. `along`은 선을 따라 간 거리, `height`는 선에서 뜬 높이다
    pub fn sprite(&self, along: i32, height: i32, size: i32) -> Rect {
        let near = self.start + along - size / 2;
        let (left, top) = match self.edge {
            Edge::Bottom => (near, self.line - height - size),
            Edge::Top => (near, self.line + height),
            Edge::Left => (self.line + height, near),
            Edge::Right => (self.line - height - size, near),
        };
        Rect::new(left, top, left + size, top + size)
    }

    /// `sprite`를 거꾸로: 창 자리에서 (선을 따라 간 거리, 뜬 높이)
    pub fn locate(&self, sprite: &Rect) -> (i32, i32) {
        let (x, y) = sprite.center();
        match self.edge {
            Edge::Bottom => (x - self.start, (self.line - sprite.bottom).max(0)),
            Edge::Top => (x - self.start, (sprite.top - self.line).max(0)),
            Edge::Left => (y - self.start, (sprite.left - self.line).max(0)),
            Edge::Right => (y - self.start, (self.line - sprite.right).max(0)),
        }
    }

    /// 작업 표시줄을 뺀 화면. 말풍선과 목록이 이 안에 뜬다
    pub fn free_area(&self, area: &Rect) -> Rect {
        let mut out = *area;
        match self.edge {
            Edge::Bottom => out.bottom = self.line,
            Edge::Top => out.top = self.line,
            Edge::Left => out.left = self.line,
            Edge::Right => out.right = self.line,
        }
        out
    }

    /// 선을 따라 커지는 쪽으로 걸을 때 그림의 오른쪽이 앞이면 1, 왼쪽이 앞이면 -1.
    /// 그림은 발이 작업 표시줄을 향하게 돌려 그린다
    pub fn forward(&self) -> i8 {
        match self.edge {
            Edge::Bottom | Edge::Left => 1,
            Edge::Top | Edge::Right => -1,
        }
    }
}

/// 캐릭터 곁에 뜨는 창의 자리
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Popup {
    pub rect: Rect,
    /// 꼬리의 자리. 창 왼쪽(위) 끝에서의 거리
    pub tail: i32,
}

/// 작업 표시줄 반대쪽에 두고, 화면 끝에서는 안으로 밀되 꼬리는 캐릭터를 가리킨다
pub fn popup_beside(
    edge: Edge,
    anchor: &Rect,
    size: (i32, i32),
    bounds: &Rect,
    gap: i32,
    tail_margin: i32,
) -> Popup {
    let (w, h) = size;
    let (cx, cy) = anchor.center();
    let (left, top) = match edge {
        Edge::Bottom => (cx - w / 2, anchor.top - gap - h),
        Edge::Top => (cx - w / 2, anchor.bottom + gap),
        Edge::Left => (anchor.right + gap, cy - h / 2),
        Edge::Right => (anchor.left - gap - w, cy - h / 2),
    };
    let left = left.min(bounds.right - w).max(bounds.left);
    let top = top.min(bounds.bottom - h).max(bounds.top);
    let (tail, side) = match edge {
        Edge::Bottom | Edge::Top => (cx - left, w),
        Edge::Left | Edge::Right => (cy - top, h),
    };
    Popup {
        rect: Rect::new(left, top, left + w, top + h),
        tail: tail.min(side - tail_margin).max(tail_margin),
    }
}

/// 다른 프로그램의 창 하나 (전체 화면을 가리는지 볼 때)
#[derive(Clone, Copy, Debug)]
pub struct Seen {
    pub rect: Rect,
    /// 제목 줄이 있는 채로 최대화한 창. 작업 표시줄이 자동 숨김이면 화면을 다 덮지만 전체 화면은 아니다
    pub maximized: bool,
    /// 바탕 화면과 작업 표시줄
    pub shell: bool,
}

/// 어느 모니터든 전체 화면 창이 보이면 참. `windows`는 앞에 있는 것부터다.
/// 다른 창들에 거의 가려진 전체 화면 창은 세지 않는다
pub fn fullscreen(windows: &[Seen], monitors: &[Monitor]) -> bool {
    monitors.iter().any(|m| {
        let whole = m.area.overlap(&m.area);
        let mut hidden = 0;
        for w in windows.iter().filter(|w| !w.shell) {
            if w.rect.covers(&m.area) && !w.maximized {
                return true;
            }
            hidden += w.rect.overlap(&m.area);
            if hidden * 10 >= whole * 6 {
                return false;
            }
        }
        false
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    const AREA: Rect = Rect::new(0, 0, 1920, 1080);

    fn monitor(name: &str, area: Rect, scale: f32) -> Monitor {
        Monitor {
            name: name.into(),
            area,
            scale,
            primary: area.left == 0 && area.top == 0,
        }
    }

    fn window(rect: Rect) -> Seen {
        Seen {
            rect,
            maximized: false,
            shell: false,
        }
    }

    #[test]
    fn stands_on_the_inner_side_of_the_taskbar_on_all_four_edges() {
        let cases = [
            (Rect::new(0, 1032, 1920, 1080), Edge::Bottom, 1032, 1920),
            (Rect::new(0, 0, 1920, 48), Edge::Top, 48, 1920),
            (Rect::new(0, 0, 62, 1080), Edge::Left, 62, 1080),
            (Rect::new(1858, 0, 1920, 1080), Edge::Right, 1858, 1080),
        ];
        for (bar, edge, line, length) in cases {
            let floor = floor_of(&AREA, Some(&bar));
            assert_eq!(
                (floor.edge, floor.line, floor.length()),
                (edge, line, length)
            );
            let sprite = floor.sprite(500, 0, 88);
            assert_eq!(sprite.overlap(&bar), 0, "{edge:?}");
            assert!(AREA.covers(&sprite), "{edge:?}");
            let touching = match edge {
                Edge::Bottom => sprite.bottom == bar.top,
                Edge::Top => sprite.top == bar.bottom,
                Edge::Left => sprite.left == bar.right,
                Edge::Right => sprite.right == bar.left,
            };
            assert!(touching, "{edge:?}");
        }
    }

    #[test]
    fn a_hidden_taskbar_leaves_the_screen_edge_as_the_floor() {
        let cases = [
            (Rect::new(0, 1078, 1920, 1126), Edge::Bottom, 1078),
            (Rect::new(0, -46, 1920, 2), Edge::Top, 2),
            (Rect::new(-60, 0, 2, 1080), Edge::Left, 2),
            (Rect::new(1918, 0, 1980, 1080), Edge::Right, 1918),
        ];
        for (bar, edge, line) in cases {
            let floor = floor_of(&AREA, Some(&bar));
            assert_eq!((floor.edge, floor.line), (edge, line));
        }
        let gone = floor_of(&AREA, Some(&Rect::new(0, 1080, 1920, 1128)));
        assert_eq!((gone.edge, gone.line), (Edge::Bottom, 1080));
    }

    #[test]
    fn a_monitor_without_a_taskbar_uses_its_bottom() {
        let area = Rect::new(-2560, -200, 0, 1240);
        let floor = floor_of(&area, None);
        assert_eq!(
            (floor.edge, floor.line, floor.start),
            (Edge::Bottom, 1240, -2560)
        );
        assert!(area.covers(&floor.sprite(44, 0, 88)));
    }

    #[test]
    fn position_survives_the_round_trip_on_every_edge_and_scale() {
        for area in [AREA, Rect::new(-3840, -1080, 0, 1080)] {
            for bar in [
                Rect::new(area.left, area.bottom - 96, area.right, area.bottom),
                Rect::new(area.left, area.top, area.right, area.top + 96),
                Rect::new(area.left, area.top, area.left + 96, area.bottom),
                Rect::new(area.right - 96, area.top, area.right, area.bottom),
            ] {
                let floor = floor_of(&area, Some(&bar));
                for size in [88, 132, 176] {
                    let sprite = floor.sprite(700, 90, size);
                    assert_eq!(sprite.width(), size);
                    assert_eq!(floor.locate(&sprite), (700, 90));
                }
            }
        }
    }

    #[test]
    fn dropped_into_the_taskbar_counts_as_on_the_floor() {
        let floor = floor_of(&AREA, Some(&Rect::new(0, 1032, 1920, 1080)));
        assert_eq!(floor.locate(&Rect::new(100, 980, 188, 1068)), (144, 0));
    }

    #[test]
    fn finds_whose_taskbar_it_is() {
        let monitors = [
            monitor("A", AREA, 1.0),
            monitor("B", Rect::new(0, 1080, 1920, 2160), 1.5),
        ];
        let shown = Rect::new(0, 2088, 1920, 2160);
        assert_eq!(owner_of(&shown, &monitors, None), Some(1));
        let hidden = Rect::new(0, 1078, 1920, 1126);
        assert_eq!(owner_of(&hidden, &monitors, None), Some(0));
        let halfway = Rect::new(0, 1040, 1920, 1088);
        assert_eq!(owner_of(&halfway, &monitors, Some("A")), Some(0));
        let elsewhere = Rect::new(5000, 0, 5100, 40);
        assert_eq!(owner_of(&elsewhere, &monitors, Some("A")), None);
    }

    #[test]
    fn finds_the_monitor_it_was_dropped_on() {
        let monitors = [
            monitor("A", AREA, 1.0),
            monitor("B", Rect::new(1920, 200, 4480, 1640), 1.5),
        ];
        assert_eq!(nearest((10, 10), &monitors), Some(0));
        assert_eq!(nearest((1920, 300), &monitors), Some(1));
        assert_eq!(nearest((1919, 300), &monitors), Some(0));
        assert_eq!(nearest((3000, 100), &monitors), Some(1));
        assert_eq!(nearest((0, 0), &[]), None);
    }

    #[test]
    fn popups_stay_on_the_screen_and_point_at_the_character() {
        for (bar, edge) in [
            (Rect::new(0, 1032, 1920, 1080), Edge::Bottom),
            (Rect::new(0, 0, 1920, 48), Edge::Top),
            (Rect::new(0, 0, 62, 1080), Edge::Left),
            (Rect::new(1858, 0, 1920, 1080), Edge::Right),
        ] {
            let floor = floor_of(&AREA, Some(&bar));
            let free = floor.free_area(&AREA);
            for along in [44, 500, floor.length() - 44] {
                let sprite = floor.sprite(along, 0, 88);
                let popup = popup_beside(edge, &sprite, (340, 440), &free, 4, 20);
                assert!(free.covers(&popup.rect), "{edge:?} {along}");
                assert_eq!(popup.rect.overlap(&sprite), 0, "{edge:?} {along}");
                let (cx, cy) = sprite.center();
                let pointed = match edge {
                    Edge::Bottom | Edge::Top => popup.rect.left + popup.tail - cx,
                    Edge::Left | Edge::Right => popup.rect.top + popup.tail - cy,
                };
                assert_eq!(pointed, 0, "{edge:?} {along}");
            }
        }
    }

    #[test]
    fn only_real_fullscreen_windows_hide_the_character() {
        let side = Rect::new(1920, 0, 3840, 1080);
        let monitors = [monitor("A", AREA, 1.0), monitor("B", side, 1.0)];
        assert!(!fullscreen(&[], &monitors));
        assert!(fullscreen(&[window(AREA)], &monitors));
        assert!(fullscreen(&[window(side)], &monitors));

        let desktop = Seen {
            shell: true,
            ..window(Rect::new(0, 0, 3840, 1080))
        };
        assert!(!fullscreen(&[desktop], &monitors));

        let maximized = Seen {
            maximized: true,
            ..window(Rect::new(-8, -8, 1928, 1088))
        };
        assert!(!fullscreen(&[maximized], &monitors));
        assert!(!fullscreen(&[maximized, window(AREA)], &monitors));

        let chat = window(Rect::new(100, 100, 500, 500));
        assert!(fullscreen(&[chat, window(AREA)], &monitors));
        let halves = [
            window(Rect::new(0, 0, 960, 1032)),
            window(Rect::new(960, 0, 1920, 1032)),
            window(AREA),
        ];
        assert!(!fullscreen(&halves, &monitors));
    }
}
