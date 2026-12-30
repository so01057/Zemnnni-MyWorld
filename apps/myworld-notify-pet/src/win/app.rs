//! 캐릭터, 말풍선, 목록 창을 잇는 앱의 상태. 시각은 앱을 켠 때부터의 초다.

use super::desktop::Desktop;
use super::draw::{draw_badge, draw_panel, BubbleText, TAIL_MARGIN};
use super::layer::Layer;
use super::text::Text;
use super::tray::{Command, Item, Tray};
use crate::art::{sprite, sprite_pixels, Character};
use crate::geometry::{floor_of, nearest, popup_beside, Edge, Floor, Monitor, Rect};
use crate::motion::{Frame, Mode, Mover};
use crate::notice::{badge, Bubble, Inbox, Notice, NoticeSource};
use crate::panel::{Key, Panel, Spot, WIDTH};
use crate::settings::Settings;
use crate::theme::theme;
use std::collections::HashMap;
use std::path::PathBuf;
use std::time::Instant;
use tiny_skia::Pixmap;
use windows::Win32::Foundation::{HWND, POINT};
use windows::Win32::UI::Input::KeyboardAndMouse::{ReleaseCapture, SetCapture};
use windows::Win32::UI::WindowsAndMessaging::{
    GetCursorPos, GetForegroundWindow, GetSystemMetrics, PostQuitMessage, SetForegroundWindow,
    SetTimer, SM_CXDRAG,
};

/// 바탕 화면이 바뀌었는지 보는 간격
const LOOK: f64 = 1.0;
/// 자동 숨김 작업 표시줄이 오르내리는 것을 따라가는 간격
const LOOK_AUTO_HIDE: f64 = 0.2;
const HOUR: f64 = 3600.0;

pub struct Windows {
    pub pet: Layer,
    pub bubble: Layer,
    pub panel: Layer,
}

pub struct Options {
    pub settings: Settings,
    /// 고른 것을 적을 파일. 없으면 적지 않는다
    pub path: Option<PathBuf>,
    pub source: Box<dyn NoticeSource>,
    /// 재는 동안 한 동작만 한다
    pub only: Option<Mode>,
    pub hidden: bool,
}

/// 그림을 다시 그려야 하는지 가르는 것
#[derive(Clone, PartialEq)]
struct Look {
    character: Character,
    edge: Edge,
    scale: f32,
    badge: Option<String>,
}

/// 왼쪽 단추를 누르고 있다
struct Press {
    cursor: (i32, i32),
    origin: (i32, i32),
    dragging: bool,
}

pub struct App {
    windows: Windows,
    tray: Tray,
    text: Text,
    started: Instant,
    last: f64,
    next_look: f64,
    desktop: Desktop,
    mover: Mover,
    /// 걷는 선의 길이(100% 배율). 바뀌면 자리를 비율로 다시 잡는다
    length: f32,
    settings: Settings,
    path: Option<PathBuf>,
    source: Box<dyn NoticeSource>,
    inbox: Inbox,
    /// 아직 말풍선에 싣지 않은 알림
    queue: Vec<Notice>,
    bubble: Bubble,
    panel: Option<Panel>,
    /// 목록을 열기 전에 쓰던 창
    before_panel: HWND,
    wheel: i32,
    look: Option<Look>,
    pictures: HashMap<(Frame, i8), Pixmap>,
    drawn: Option<(Frame, i8)>,
    press: Option<Press>,
    menu_open: bool,
    hidden_until: Option<f64>,
}

impl App {
    pub fn new(windows: Windows, mut options: Options) -> App {
        let seed = std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .map_or(1, |d| d.as_nanos() as u64);
        let mut mover = Mover::new(seed);
        if let Some(only) = options.only {
            mover.set_only(only);
        }
        App {
            tray: Tray::new(windows.pet.hwnd, options.settings.character),
            windows,
            text: Text::default(),
            started: Instant::now(),
            last: 0.0,
            next_look: 0.0,
            desktop: Desktop::default(),
            mover,
            length: 0.0,
            settings: options.settings,
            path: options.path,
            inbox: Inbox::new(options.source.existing()),
            source: options.source,
            queue: Vec::new(),
            bubble: Bubble::default(),
            panel: None,
            before_panel: HWND::default(),
            wheel: 0,
            look: None,
            pictures: HashMap::new(),
            drawn: None,
            press: None,
            menu_open: false,
            hidden_until: options.hidden.then_some(f64::INFINITY),
        }
    }

    pub fn is_pet(&self, hwnd: HWND) -> bool {
        self.windows.pet.hwnd == hwnd
    }

    pub fn is_panel(&self, hwnd: HWND) -> bool {
        self.windows.panel.hwnd == hwnd
    }

    pub fn hidden(&self) -> bool {
        self.hidden_until.is_some()
    }

    fn now(&self) -> f64 {
        self.started.elapsed().as_secs_f64()
    }

    /// 지금 서 있는 모니터와 바닥
    fn stage(&self) -> Option<(Monitor, Floor)> {
        let monitor = self.desktop.monitor(self.settings.monitor.as_deref())?;
        let floor = floor_of(&monitor.area, self.desktop.bar(&monitor.name).as_ref());
        Some((monitor.clone(), floor))
    }

    /// 바탕 화면이 바뀌었다는 메시지를 받았다
    pub fn look_again(&mut self) {
        self.next_look = 0.0;
        self.tick();
    }

    pub fn tick(&mut self) {
        let now = self.now();
        let dt = (now - self.last) as f32;
        self.last = now;

        let fresh = self.source.arrived(now);
        for notice in &fresh {
            self.inbox.add(notice.clone());
        }
        let changed = !fresh.is_empty();
        self.queue.extend(fresh);

        if self.hidden_until.is_some_and(|until| now >= until) {
            self.hidden_until = None;
        }
        if !self.hidden() && now >= self.next_look {
            self.desktop.refresh();
            self.mover.set_calm(self.desktop.calm);
            let wait = if self.desktop.auto_hide {
                LOOK_AUTO_HIDE
            } else {
                LOOK
            };
            self.next_look = now + wait;
        }
        match self.stage() {
            Some((monitor, floor)) if !self.out_of_sight() => {
                self.live(now, dt, &monitor, &floor);
                if changed && self.panel.is_some() {
                    self.draw_panel();
                }
            }
            _ => self.vanish(),
        }
        self.schedule();
    }

    fn dragging(&self) -> bool {
        self.press.as_ref().is_some_and(|p| p.dragging)
    }

    fn out_of_sight(&self) -> bool {
        self.hidden() || (self.desktop.fullscreen && !self.dragging())
    }

    fn live(&mut self, now: f64, dt: f32, monitor: &Monitor, floor: &Floor) {
        let length = floor.length() as f32 / monitor.scale;
        if length != self.length {
            self.length = length;
            self.mover.put(self.settings.place * length);
        }
        self.mover.tick(dt, length);
        if !self.dragging() {
            self.settings.place = self.mover.pos() / length;
        }
        if self.bubble.until().is_some_and(|until| now >= until) {
            self.close_bubble();
        }
        if self.panel.is_some() {
            // 목록이 떠 있으면 거기에 바로 보인다
            self.queue.clear();
        }
        let talk = !self.queue.is_empty() && !self.menu_open && self.mover.on_floor();
        if talk {
            self.bubble.push(std::mem::take(&mut self.queue), now);
            if self.mover.mode() != Mode::Alert {
                self.mover.alert();
            }
        }
        self.paint(monitor, floor);
        if talk {
            self.draw_bubble(monitor, floor);
        }
    }

    /// 숨는다. 숨은 동안 온 알림은 말풍선 없이 숫자로만 남는다
    fn vanish(&mut self) {
        self.queue.clear();
        self.close_bubble();
        self.close_panel(false);
        self.windows.pet.hide();
        self.drawn = None;
    }

    fn schedule(&mut self) {
        let now = self.now();
        let mut at = f64::INFINITY;
        if self.windows.pet.shown() {
            if let Some(delay) = self.mover.next_delay() {
                at = at.min(self.last + f64::from(delay));
            }
        }
        if !self.hidden() {
            at = at.min(self.next_look);
        }
        for other in [
            self.bubble.until(),
            self.source.next_at(),
            self.hidden_until,
        ] {
            at = at.min(other.unwrap_or(f64::INFINITY));
        }
        // 기다릴 것이 없어도 한 시간에 한 번은 깬다
        let wait = (at - now).clamp(0.01, HOUR);
        unsafe { SetTimer(Some(self.windows.pet.hwnd), 1, (wait * 1000.0) as u32, None) };
    }

    fn paint(&mut self, monitor: &Monitor, floor: &Floor) {
        let scale = monitor.scale;
        let look = Look {
            character: self.settings.character,
            edge: floor.edge,
            scale,
            badge: badge(self.inbox.unread()),
        };
        if self.look.as_ref() != Some(&look) {
            self.pictures.clear();
            self.drawn = None;
            self.look = Some(look.clone());
        }
        let size = sprite_pixels(scale);
        let (x, y) = if self.dragging() {
            let rect = self.windows.pet.rect();
            (rect.left, rect.top)
        } else {
            let along = (self.mover.pos() * scale).round() as i32;
            let height = (self.mover.height() * scale).round() as i32;
            let rect = floor.sprite(along, height, size);
            (rect.left, rect.top)
        };
        let key = (self.mover.frame(), self.mover.facing() * floor.forward());
        if self.drawn == Some(key) {
            return self.windows.pet.move_to(x, y);
        }
        let text = &mut self.text;
        let picture = self.pictures.entry(key).or_insert_with(|| {
            let mut picture = sprite(look.character, key.0, key.1, look.edge, scale);
            if let Some(count) = &look.badge {
                draw_badge(&mut picture, text, count, look.edge, scale);
            }
            picture
        });
        self.windows.pet.present(picture, x, y);
        self.drawn = Some(key);
    }

    fn draw_bubble(&mut self, monitor: &Monitor, floor: &Floor) {
        let Some(words) = self.bubble.words() else {
            return;
        };
        let scale = monitor.scale;
        let content = BubbleText::new(&words, &mut self.text, scale);
        let popup = popup_beside(
            floor.edge,
            &self.windows.pet.rect(),
            content.window(floor.edge),
            &floor.free_area(&monitor.area),
            (-4.0 * scale) as i32,
            (TAIL_MARGIN * scale) as i32,
        );
        let theme = theme(self.desktop.dark);
        let picture = content.draw(&mut self.text, floor.edge, popup.tail, theme);
        self.windows
            .bubble
            .present(&picture, popup.rect.left, popup.rect.top);
    }

    fn close_bubble(&mut self) {
        self.bubble.close();
        self.windows.bubble.hide();
        self.mover.finish_alert();
    }

    fn open_panel(&mut self) {
        let Some((monitor, floor)) = self.stage() else {
            return;
        };
        self.close_bubble();
        let scale = monitor.scale;
        let free = floor.free_area(&monitor.area);
        let pet = self.windows.pet.rect();
        let gap = (4.0 * scale) as i32;
        let room = match floor.edge {
            Edge::Bottom => pet.top - free.top - gap,
            Edge::Top => free.bottom - pet.bottom - gap,
            Edge::Left | Edge::Right => free.height(),
        };
        let panel = Panel::new(self.inbox.items().len(), room as f32 / scale);
        let size = (
            (WIDTH * scale).round() as i32,
            (panel.height() * scale).round() as i32,
        );
        let popup = popup_beside(floor.edge, &pet, size, &free, gap, 0);
        self.panel = Some(panel);
        self.wheel = 0;
        self.mover.set_waiting(true);
        self.windows.panel.move_to(popup.rect.left, popup.rect.top);
        self.draw_panel();
        unsafe {
            self.before_panel = GetForegroundWindow();
            let _ = SetForegroundWindow(self.windows.panel.hwnd);
        }
    }

    fn draw_panel(&mut self) {
        let Some((monitor, _)) = self.stage() else {
            return;
        };
        let now = self.now();
        if let Some(panel) = &self.panel {
            let theme = theme(self.desktop.dark);
            let items = self.inbox.items();
            let picture = draw_panel(panel, items, now, &mut self.text, theme, monitor.scale);
            let at = self.windows.panel.rect();
            self.windows.panel.present(&picture, at.left, at.top);
        }
    }

    /// `give_back`이면 목록을 열기 전에 쓰던 창으로 포커스를 돌려준다
    pub fn close_panel(&mut self, give_back: bool) {
        if self.panel.take().is_none() {
            return;
        }
        if give_back && !self.before_panel.is_invalid() {
            let _ = unsafe { SetForegroundWindow(self.before_panel) };
        }
        self.windows.panel.hide();
        self.mover.set_waiting(self.menu_open);
    }

    fn toggle_panel(&mut self) {
        if self.panel.is_some() {
            self.close_panel(true);
        } else {
            self.open_panel();
        }
        self.tick();
    }

    /// 말풍선을 눌렀다
    pub fn show_list(&mut self) {
        if self.panel.is_none() {
            self.toggle_panel();
        }
    }

    fn spot(&self, x: i32, y: i32) -> Option<Spot> {
        let scale = self.stage()?.0.scale;
        let count = self.inbox.items().len();
        let (x, y) = (x as f32 / scale, y as f32 / scale);
        self.panel.as_ref()?.spot(x, y, count)
    }

    /// 목록 위의 마우스. 창 밖으로 나가면 `None`
    pub fn hover_panel(&mut self, at: Option<(i32, i32)>) {
        let spot = at.and_then(|(x, y)| self.spot(x, y));
        if let Some(panel) = self.panel.as_mut().filter(|p| p.hover != spot) {
            panel.hover = spot;
            self.draw_panel();
        }
    }

    pub fn click_panel(&mut self, x: i32, y: i32) {
        self.choose(self.spot(x, y));
    }

    /// 키보드가 가리키는 곳을 고른다
    pub fn enter_panel(&mut self) {
        self.choose(self.panel.as_ref().and_then(|p| p.cursor));
    }

    fn choose(&mut self, spot: Option<Spot>) {
        match spot {
            Some(Spot::ReadAll) => self.inbox.read_all(),
            Some(Spot::Row(i)) => self.inbox.read(i),
            None => return,
        }
        self.draw_panel();
        self.tick();
    }

    pub fn key_panel(&mut self, key: Key) {
        let count = self.inbox.items().len();
        if let Some(panel) = &mut self.panel {
            panel.press(key, count);
            self.draw_panel();
        }
    }

    pub fn wheel_panel(&mut self, delta: i32) {
        // 터치패드는 한 칸(120)을 잘게 나누어 보낸다
        self.wheel += delta;
        let rows = self.wheel / 120;
        self.wheel -= rows * 120;
        let count = self.inbox.items().len();
        if let Some(panel) = self.panel.as_mut().filter(|_| rows != 0) {
            panel.scroll(-rows, count);
            self.draw_panel();
        }
    }

    pub fn press(&mut self) {
        let rect = self.windows.pet.rect();
        self.press = Some(Press {
            cursor: cursor(),
            origin: (rect.left, rect.top),
            dragging: false,
        });
        unsafe { SetCapture(self.windows.pet.hwnd) };
    }

    pub fn drag(&mut self) {
        let Some(press) = &mut self.press else {
            return;
        };
        let (x, y) = cursor();
        let (dx, dy) = (x - press.cursor.0, y - press.cursor.1);
        let (left, top) = (press.origin.0 + dx, press.origin.1 + dy);
        if !press.dragging {
            let enough = unsafe { GetSystemMetrics(SM_CXDRAG) }.max(4);
            if dx.abs().max(dy.abs()) < enough {
                return;
            }
            press.dragging = true;
            self.close_bubble();
            self.close_panel(true);
            self.mover.grab();
            self.tick();
        }
        self.windows.pet.move_to(left, top);
    }

    /// 단추를 뗐다. `click`이 거짓이면 다른 창이 마우스를 가져간 것이라 누른 것으로 보지 않는다
    pub fn release(&mut self, click: bool) {
        let Some(press) = self.press.take() else {
            return;
        };
        let _ = unsafe { ReleaseCapture() };
        if press.dragging {
            self.put_down();
        } else if click {
            self.toggle_panel();
        }
    }

    /// 놓은 자리에서 가장 가까운 모니터의 바닥으로 떨어진다
    fn put_down(&mut self) {
        let (x, y) = self.windows.pet.rect().center();
        if let Some(i) = nearest((x, y), &self.desktop.monitors) {
            self.settings.monitor = Some(self.desktop.monitors[i].name.clone());
        }
        if let Some((monitor, floor)) = self.stage() {
            // 배율이 다른 모니터로 가면 그림 크기가 바뀐다. 가운데를 맞춘다
            let size = sprite_pixels(monitor.scale);
            let (left, top) = (x - size / 2, y - size / 2);
            let rect = Rect::new(left, top, left + size, top + size);
            let (along, height) = floor.locate(&rect);
            self.length = floor.length() as f32 / monitor.scale;
            let pos = along as f32 / monitor.scale;
            self.settings.place = (pos / self.length).clamp(0.0, 1.0);
            self.mover.drop_at(pos, height as f32 / monitor.scale);
        }
        self.save();
        self.tick();
    }

    /// 메뉴를 띄우기 직전. 이미 떠 있으면 `None`
    pub fn open_menu(&mut self) -> Option<(HWND, Vec<Item>)> {
        if self.menu_open {
            return None;
        }
        self.menu_open = true;
        self.mover.set_waiting(true);
        Some((self.windows.pet.hwnd, self.menu()))
    }

    pub fn close_menu(&mut self, picked: Option<Command>) {
        self.menu_open = false;
        self.mover.set_waiting(self.panel.is_some());
        if let Some(command) = picked {
            self.run(command);
        }
        self.tick();
    }

    fn menu(&self) -> Vec<Item> {
        let pick = |label: &str, command| Item::Pick(label.into(), false, command);
        let characters = Character::ALL.map(|c| {
            let chosen = c == self.settings.character;
            Item::Pick(c.label().into(), chosen, Command::Character(c))
        });
        let mut items = vec![
            Item::Group("캐릭터 바꾸기".into(), characters.into()),
            Item::Group(
                "가짜 알림 보내기".into(),
                vec![
                    pick("하나", Command::Fake(1)),
                    pick("다섯 개 한꺼번에", Command::Fake(5)),
                ],
            ),
        ];
        let monitors = &self.desktop.monitors;
        if monitors.len() > 1 {
            let here = self.desktop.monitor(self.settings.monitor.as_deref());
            let each = monitors.iter().enumerate().map(|(i, m)| {
                let (w, h) = (m.area.width(), m.area.height());
                let main = if m.primary { ", 주 모니터" } else { "" };
                let label = format!("모니터 {} ({w}×{h}{main})", i + 1);
                let chosen = here.is_some_and(|here| here.name == m.name);
                Item::Pick(label, chosen, Command::Monitor(m.name.clone()))
            });
            items.push(Item::Group("모니터 고르기".into(), each.collect()));
        }
        let pinned = self.mover.pinned();
        items.push(Item::Pick(
            "한자리에 두기".into(),
            pinned,
            Command::Pin(!pinned),
        ));
        items.push(if self.hidden() {
            pick("다시 부르기", Command::ComeBack)
        } else {
            pick("1시간 숨기기", Command::HideForAnHour)
        });
        items.push(Item::Line);
        items.push(pick("끝내기", Command::Quit));
        items
    }

    fn run(&mut self, command: Command) {
        match command {
            Command::Character(character) => {
                self.settings.character = character;
                self.tray.change(character);
                self.save();
            }
            Command::Monitor(name) => {
                self.settings.monitor = Some(name);
                // 길이를 잊어 새 모니터에서 같은 비율의 자리에 선다
                self.length = 0.0;
                self.save();
            }
            Command::Fake(count) => {
                let now = self.now();
                self.source.send_fake(now, count);
            }
            Command::Pin(pinned) => self.mover.set_pinned(pinned),
            Command::HideForAnHour => self.hidden_until = Some(self.now() + HOUR),
            Command::ComeBack => self.come_back(),
            Command::Quit => self.quit(),
        }
    }

    /// 창을 닫으라는 요청(Alt+F4, `taskkill`). 목록과 말풍선은 숨기고, 캐릭터면 앱을 끝낸다
    pub fn close(&mut self, hwnd: HWND) {
        if self.is_panel(hwnd) {
            self.close_panel(true);
        } else if self.is_pet(hwnd) {
            self.quit();
        } else {
            self.close_bubble();
        }
    }

    fn quit(&mut self) {
        self.save();
        self.tray.remove();
        unsafe { PostQuitMessage(0) };
    }

    /// 숨어 있으면 다시 나온다
    pub fn come_back(&mut self) {
        self.hidden_until = None;
        self.next_look = 0.0;
        self.tick();
    }

    pub fn tray_again(&self) {
        self.tray.add();
    }

    /// 적지 못해도 캐릭터는 계속 돈다. 다음에 켤 때 기본값으로 시작할 뿐이다
    pub fn save(&self) {
        if let Some(path) = &self.path {
            let _ = self.settings.save(path);
        }
    }
}

fn cursor() -> (i32, i32) {
    let mut at = POINT::default();
    let _ = unsafe { GetCursorPos(&mut at) };
    (at.x, at.y)
}
