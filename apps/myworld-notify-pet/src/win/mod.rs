//! Windows에 닿는 부분: 창을 만들고 메시지를 앱에 넘긴다.

mod app;
mod desktop;
pub mod draw;
mod layer;
pub mod text;
mod tray;

use crate::art::Character;
use crate::motion::Mode;
use crate::notice::FakeSource;
use crate::panel::Key;
use crate::settings::{default_path, Settings};
use app::{App, Options, Windows};
use layer::Layer;
use std::cell::{Cell, RefCell};
use tray::TRAY_MESSAGE;
use windows::core::{w, PCWSTR};
use windows::Win32::Foundation::{
    GetLastError, ERROR_ALREADY_EXISTS, HINSTANCE, HWND, LPARAM, LRESULT, WPARAM,
};
use windows::Win32::System::LibraryLoader::GetModuleHandleW;
use windows::Win32::System::Threading::CreateMutexW;
use windows::Win32::UI::HiDpi::{
    SetProcessDpiAwarenessContext, DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2,
};
use windows::Win32::UI::Input::KeyboardAndMouse::{
    TrackMouseEvent, TME_LEAVE, TRACKMOUSEEVENT, VIRTUAL_KEY, VK_DOWN, VK_END, VK_ESCAPE, VK_HOME,
    VK_RETURN, VK_SPACE, VK_TAB, VK_UP,
};
use windows::Win32::UI::WindowsAndMessaging::{
    DefWindowProcW, DispatchMessageW, FindWindowW, GetMessageW, LoadCursorW, PostMessageW,
    RegisterClassExW, RegisterWindowMessageW, TranslateMessage, IDC_ARROW, IDC_HAND, MA_NOACTIVATE,
    MSG, WA_INACTIVE, WM_ACTIVATE, WM_APP, WM_CAPTURECHANGED, WM_CLOSE, WM_DISPLAYCHANGE,
    WM_DPICHANGED, WM_ENDSESSION, WM_KEYDOWN, WM_LBUTTONDOWN, WM_LBUTTONUP, WM_MOUSEACTIVATE,
    WM_MOUSEMOVE, WM_MOUSEWHEEL, WM_RBUTTONUP, WM_SETTINGCHANGE, WM_TIMER, WNDCLASSEXW,
};

const PET_CLASS: PCWSTR = w!("MyworldNotifyPet");
const PANEL_CLASS: PCWSTR = w!("MyworldNotifyPetPanel");
/// 두 번째로 켠 앱이 먼저 켠 앱을 부른다
const COME_BACK: u32 = WM_APP + 2;
const WM_MOUSELEAVE: u32 = 0x02a3;
/// 켜고 나서 첫 가짜 알림까지(초)
const FIRST_NOTICE: f64 = 15.0;

thread_local! {
    static APP: RefCell<Option<App>> = const { RefCell::new(None) };
    static TASKBAR_CREATED: Cell<u32> = const { Cell::new(0) };
}

/// 앱을 고친다. Windows가 앱이 부른 함수 안에서 보낸 메시지(이미 고치는 중)면 `None`
fn with_app<T>(change: impl FnOnce(&mut App) -> T) -> Option<T> {
    APP.with(|app| app.try_borrow_mut().ok()?.as_mut().map(change))
}

pub fn run(args: Vec<String>) {
    unsafe {
        let _ = SetProcessDpiAwarenessContext(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2);
        // 끝날 때까지 쥐고 있는다. 이미 있으면 먼저 켠 앱을 부르고 끝난다
        let only_one = CreateMutexW(None, false, w!("Local\\myworld-notify-pet"));
        if only_one.is_ok() && GetLastError() == ERROR_ALREADY_EXISTS {
            if let Ok(pet) = FindWindowW(PET_CLASS, PCWSTR::null()) {
                let _ = PostMessageW(Some(pet), COME_BACK, WPARAM(0), LPARAM(0));
            }
            return;
        }
        TASKBAR_CREATED.set(RegisterWindowMessageW(w!("TaskbarCreated")));
    }
    let Ok(windows) = windows() else {
        return;
    };
    let app = App::new(windows, options(&args));
    APP.with(|slot| *slot.borrow_mut() = Some(app));
    with_app(App::tick);
    let mut message = MSG::default();
    unsafe {
        while GetMessageW(&mut message, None, 0, 0).0 > 0 {
            let _ = TranslateMessage(&message);
            DispatchMessageW(&message);
        }
    }
    APP.with(|slot| slot.borrow_mut().take());
}

fn windows() -> windows::core::Result<Windows> {
    let instance: HINSTANCE = unsafe { GetModuleHandleW(None)? }.into();
    for (class, cursor) in [(PET_CLASS, IDC_HAND), (PANEL_CLASS, IDC_ARROW)] {
        let class = WNDCLASSEXW {
            cbSize: size_of::<WNDCLASSEXW>() as u32,
            lpfnWndProc: Some(procedure),
            hInstance: instance,
            hCursor: unsafe { LoadCursorW(None, cursor)? },
            lpszClassName: class,
            ..Default::default()
        };
        unsafe { RegisterClassExW(&class) };
    }
    let bubble = w!("MyworldNotifyPetBubble");
    Ok(Windows {
        pet: Layer::new(PET_CLASS, w!("알림 캐릭터"), instance, false)?,
        bubble: Layer::new(PET_CLASS, bubble, instance, false)?,
        panel: Layer::new(PANEL_CLASS, w!("알림"), instance, true)?,
    })
}

/// 시험할 때 쓰는 인자. 하나라도 주면 고른 것을 파일에서 읽지도 적지도 않는다.
///
/// `--monitor DISPLAY1`, `--character robot|bell|bird`, `--place 0.5`,
/// `--only walk|doze|hidden`, `--first-notice 초`
fn options(args: &[String]) -> Options {
    let value = |name: &str| {
        let at = args.iter().position(|a| a == name)?;
        args.get(at + 1).map(String::as_str)
    };
    let path = default_path().filter(|_| args.is_empty());
    let mut settings = path.as_deref().map(Settings::load).unwrap_or_default();
    if let Some(character) = value("--character").and_then(Character::from_key) {
        settings.character = character;
    }
    if let Some(name) = value("--monitor") {
        settings.monitor = Some(format!(r"\\.\{name}"));
    }
    if let Some(place) = value("--place").and_then(|v| v.parse::<f32>().ok()) {
        settings.place = place.clamp(0.0, 1.0);
    }
    let first = value("--first-notice").and_then(|v| v.parse().ok());
    let only = value("--only");
    Options {
        settings,
        path,
        source: Box::new(FakeSource::new(match only {
            Some(_) => first,
            None => first.or(Some(FIRST_NOTICE)),
        })),
        only: match only {
            Some("walk") => Some(Mode::Walk),
            Some("doze") => Some(Mode::Doze),
            _ => None,
        },
        hidden: only == Some("hidden"),
    }
}

unsafe extern "system" fn procedure(hwnd: HWND, message: u32, w: WPARAM, l: LPARAM) -> LRESULT {
    match handle(hwnd, message, w, l) {
        Some(answer) => LRESULT(answer),
        None => DefWindowProcW(hwnd, message, w, l),
    }
}

/// 다룬 메시지면 답을, 아니면 `None`을 돌려준다
fn handle(hwnd: HWND, message: u32, w: WPARAM, l: LPARAM) -> Option<isize> {
    match message {
        WM_TIMER => with_app(App::tick)?,
        WM_DISPLAYCHANGE | WM_SETTINGCHANGE | WM_DPICHANGED => with_app(App::look_again)?,
        WM_ENDSESSION => with_app(|app| app.save())?,
        COME_BACK => with_app(App::come_back)?,
        // 넘기면 Windows가 창을 없앤다. 앱을 고치는 중이면 다음 차례에 다시 받는다
        WM_CLOSE => {
            if with_app(|app| app.close(hwnd)).is_none() {
                let _ = unsafe { PostMessageW(Some(hwnd), WM_CLOSE, w, l) };
            }
        }
        TRAY_MESSAGE => match l.0 as u32 & 0xffff {
            WM_LBUTTONUP if with_app(|app| app.hidden())? => with_app(App::come_back)?,
            WM_LBUTTONUP | WM_RBUTTONUP => menu(),
            _ => {}
        },
        _ if message != 0 && message == TASKBAR_CREATED.get() => {
            with_app(|app| {
                app.tray_again();
                app.look_again();
            })?;
        }
        _ if with_app(|app| app.is_panel(hwnd))? => return panel_message(hwnd, message, w, l),
        WM_MOUSEACTIVATE => return Some(MA_NOACTIVATE as isize),
        WM_RBUTTONUP => menu(),
        // 말풍선을 누르면 목록이 열린다
        WM_LBUTTONUP if !with_app(|app| app.is_pet(hwnd))? => with_app(App::show_list)?,
        WM_LBUTTONDOWN if with_app(|app| app.is_pet(hwnd))? => with_app(App::press)?,
        WM_MOUSEMOVE => with_app(App::drag)?,
        WM_LBUTTONUP => with_app(|app| app.release(true))?,
        WM_CAPTURECHANGED => with_app(|app| app.release(false))?,
        _ => return None,
    }
    Some(0)
}

fn panel_message(hwnd: HWND, message: u32, w: WPARAM, l: LPARAM) -> Option<isize> {
    let at = (l.0 as i16 as i32, (l.0 >> 16) as i16 as i32);
    match message {
        WM_ACTIVATE if w.0 as u32 & 0xffff == WA_INACTIVE => {
            with_app(|app| app.close_panel(false))?;
        }
        WM_MOUSEMOVE => {
            let mut leave = TRACKMOUSEEVENT {
                cbSize: size_of::<TRACKMOUSEEVENT>() as u32,
                dwFlags: TME_LEAVE,
                hwndTrack: hwnd,
                dwHoverTime: 0,
            };
            let _ = unsafe { TrackMouseEvent(&mut leave) };
            with_app(|app| app.hover_panel(Some(at)))?;
        }
        WM_MOUSELEAVE => with_app(|app| app.hover_panel(None))?,
        WM_LBUTTONUP => with_app(|app| app.click_panel(at.0, at.1))?,
        WM_MOUSEWHEEL => with_app(|app| app.wheel_panel((w.0 >> 16) as i16 as i32))?,
        WM_KEYDOWN => {
            let key = match VIRTUAL_KEY(w.0 as u16) {
                VK_ESCAPE => {
                    with_app(|app| app.close_panel(true))?;
                    return Some(0);
                }
                VK_RETURN | VK_SPACE => {
                    with_app(App::enter_panel)?;
                    return Some(0);
                }
                VK_UP => Key::Up,
                VK_DOWN => Key::Down,
                VK_HOME => Key::Home,
                VK_END => Key::End,
                VK_TAB => Key::Tab,
                _ => return None,
            };
            with_app(|app| app.key_panel(key))?;
        }
        _ => return None,
    }
    Some(0)
}

/// 메뉴는 닫힐 때까지 메시지를 돌리므로 앱을 쥐지 않은 채로 띄운다
fn menu() {
    if let Some((hwnd, items)) = with_app(App::open_menu).flatten() {
        let picked = tray::ask(hwnd, &items);
        with_app(|app| app.close_menu(picked));
    }
}
