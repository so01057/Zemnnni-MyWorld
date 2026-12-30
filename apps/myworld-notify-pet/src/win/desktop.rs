//! 바탕 화면의 지금 모습: 모니터, 작업 표시줄, 전체 화면, 사용자가 고른 Windows 설정.

use crate::geometry::{fullscreen, owner_of, Monitor, Rect, Seen};
use std::collections::HashMap;
use std::ffi::c_void;
use windows::core::{w, BOOL, PCWSTR};
use windows::Win32::Foundation::{HWND, LPARAM, RECT};
use windows::Win32::Graphics::Dwm::{DwmGetWindowAttribute, DWMWA_CLOAKED};
use windows::Win32::Graphics::Gdi::{
    EnumDisplayMonitors, GetMonitorInfoW, HDC, HMONITOR, MONITORINFOEXW,
};
use windows::Win32::System::Registry::{RegGetValueW, HKEY_CURRENT_USER, RRF_RT_REG_DWORD};
use windows::Win32::UI::HiDpi::{GetDpiForMonitor, MDT_EFFECTIVE_DPI};
use windows::Win32::UI::Shell::{
    SHAppBarMessage, SHQueryUserNotificationState, ABM_GETSTATE, ABS_AUTOHIDE, APPBARDATA,
    QUNS_PRESENTATION_MODE, QUNS_RUNNING_D3D_FULL_SCREEN,
};
use windows::Win32::UI::WindowsAndMessaging::{
    EnumWindows, FindWindowExW, GetClassNameW, GetWindowLongPtrW, GetWindowRect, IsIconic,
    IsWindowVisible, IsZoomed, SystemParametersInfoW, GWL_EXSTYLE, GWL_STYLE, MONITORINFOF_PRIMARY,
    SPI_GETCLIENTAREAANIMATION, SYSTEM_PARAMETERS_INFO_UPDATE_FLAGS, WS_CAPTION, WS_EX_NOACTIVATE,
    WS_EX_TOOLWINDOW, WS_EX_TRANSPARENT,
};

#[derive(Default)]
pub struct Desktop {
    pub monitors: Vec<Monitor>,
    /// 모니터 이름마다 작업 표시줄 창
    bars: HashMap<String, isize>,
    pub auto_hide: bool,
    pub fullscreen: bool,
    /// Windows의 "애니메이션 끄기"
    pub calm: bool,
    pub dark: bool,
}

impl Desktop {
    pub fn refresh(&mut self) {
        self.monitors = monitors();
        self.find_bars();
        let mut data = APPBARDATA {
            cbSize: size_of::<APPBARDATA>() as u32,
            ..Default::default()
        };
        let state = unsafe { SHAppBarMessage(ABM_GETSTATE, &mut data) };
        self.auto_hide = state as u32 & ABS_AUTOHIDE != 0;
        self.fullscreen = busy() || fullscreen(&windows_in_front(), &self.monitors);
        self.calm = !animations();
        self.dark = dark();
    }

    /// 이 모니터의 작업 표시줄이 지금 있는 자리
    pub fn bar(&self, monitor: &str) -> Option<Rect> {
        let bar = self.bars.get(monitor)?;
        rect_of(HWND(*bar as *mut c_void))
    }

    /// 이름의 모니터. 없으면(뽑았으면) 주 모니터
    pub fn monitor(&self, name: Option<&str>) -> Option<&Monitor> {
        self.monitors
            .iter()
            .find(|m| Some(m.name.as_str()) == name)
            .or_else(|| self.monitors.iter().find(|m| m.primary))
            .or_else(|| self.monitors.first())
    }

    fn find_bars(&mut self) {
        let before = std::mem::take(&mut self.bars);
        for class in [w!("Shell_TrayWnd"), w!("Shell_SecondaryTrayWnd")] {
            let mut last = None;
            while let Ok(bar) = unsafe { FindWindowExW(None, last, class, PCWSTR::null()) } {
                last = Some(bar);
                let id = bar.0 as isize;
                let known = before.iter().find(|(_, b)| **b == id);
                let known = known.map(|(monitor, _)| monitor.as_str());
                let visible = unsafe { IsWindowVisible(bar) }.as_bool();
                let owner = rect_of(bar)
                    .filter(|_| visible)
                    .and_then(|rect| owner_of(&rect, &self.monitors, known));
                if let Some(owner) = owner {
                    self.bars.insert(self.monitors[owner].name.clone(), id);
                }
            }
        }
    }
}

fn from(r: RECT) -> Rect {
    Rect::new(r.left, r.top, r.right, r.bottom)
}

fn rect_of(hwnd: HWND) -> Option<Rect> {
    let mut rect = RECT::default();
    unsafe { GetWindowRect(hwnd, &mut rect) }.ok()?;
    Some(from(rect))
}

fn monitors() -> Vec<Monitor> {
    unsafe extern "system" fn each(handle: HMONITOR, _: HDC, _: *mut RECT, out: LPARAM) -> BOOL {
        let out = &mut *(out.0 as *mut Vec<Monitor>);
        let mut info = MONITORINFOEXW::default();
        info.monitorInfo.cbSize = size_of::<MONITORINFOEXW>() as u32;
        if GetMonitorInfoW(handle, (&mut info as *mut MONITORINFOEXW).cast()).as_bool() {
            let (mut dpi, mut same) = (96, 96);
            let _ = GetDpiForMonitor(handle, MDT_EFFECTIVE_DPI, &mut dpi, &mut same);
            let end = info.szDevice.iter().position(|c| *c == 0).unwrap_or(32);
            out.push(Monitor {
                name: String::from_utf16_lossy(&info.szDevice[..end]),
                area: from(info.monitorInfo.rcMonitor),
                scale: dpi as f32 / 96.0,
                primary: info.monitorInfo.dwFlags & MONITORINFOF_PRIMARY != 0,
            });
        }
        true.into()
    }
    let mut out: Vec<Monitor> = Vec::new();
    let to = LPARAM(&mut out as *mut _ as isize);
    let _ = unsafe { EnumDisplayMonitors(None, None, Some(each), to) };
    out
}

/// 전용 전체 화면 게임이나 발표 중인가
fn busy() -> bool {
    matches!(
        unsafe { SHQueryUserNotificationState() },
        Ok(QUNS_RUNNING_D3D_FULL_SCREEN | QUNS_PRESENTATION_MODE)
    )
}

/// 보이는 창을 앞에서부터
fn windows_in_front() -> Vec<Seen> {
    unsafe extern "system" fn each(hwnd: HWND, out: LPARAM) -> BOOL {
        let out = &mut *(out.0 as *mut Vec<Seen>);
        out.extend(look(hwnd));
        true.into()
    }
    let mut out: Vec<Seen> = Vec::new();
    let to = LPARAM(&mut out as *mut _ as isize);
    let _ = unsafe { EnumWindows(Some(each), to) };
    out
}

/// 도구 창과 눌리지 않는 덮개는 화면을 가리는 창으로 보지 않는다
fn look(hwnd: HWND) -> Option<Seen> {
    unsafe {
        if !IsWindowVisible(hwnd).as_bool() || IsIconic(hwnd).as_bool() {
            return None;
        }
        let mut name = [0u16; 32];
        let length = GetClassNameW(hwnd, &mut name) as usize;
        let shell = matches!(
            String::from_utf16_lossy(&name[..length]).as_str(),
            "Progman" | "WorkerW" | "Shell_TrayWnd" | "Shell_SecondaryTrayWnd"
        );
        let extended = GetWindowLongPtrW(hwnd, GWL_EXSTYLE) as u32;
        let overlay = WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE | WS_EX_TRANSPARENT;
        if !shell && extended & overlay.0 != 0 {
            return None;
        }
        // 다른 가상 데스크톱의 창과 멈춰 둔 스토어 앱은 보인다고 답하지만 화면에 없다
        let mut cloaked = 0u32;
        let _ = DwmGetWindowAttribute(hwnd, DWMWA_CLOAKED, (&mut cloaked as *mut u32).cast(), 4);
        if cloaked != 0 {
            return None;
        }
        let caption = GetWindowLongPtrW(hwnd, GWL_STYLE) as u32 & WS_CAPTION.0 == WS_CAPTION.0;
        Some(Seen {
            rect: rect_of(hwnd)?,
            maximized: caption && IsZoomed(hwnd).as_bool(),
            shell,
        })
    }
}

fn animations() -> bool {
    let mut on = BOOL(1);
    let _ = unsafe {
        SystemParametersInfoW(
            SPI_GETCLIENTAREAANIMATION,
            0,
            Some((&mut on as *mut BOOL).cast()),
            SYSTEM_PARAMETERS_INFO_UPDATE_FLAGS(0),
        )
    };
    on.as_bool()
}

/// 앱 색이 어둡게인가. 레지스트리는 읽기만 한다
fn dark() -> bool {
    let (mut light, mut size) = (1u32, 4u32);
    let read = unsafe {
        RegGetValueW(
            HKEY_CURRENT_USER,
            w!("Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\Personalize"),
            w!("AppsUseLightTheme"),
            RRF_RT_REG_DWORD,
            None,
            Some((&mut light as *mut u32).cast()),
            Some(&mut size),
        )
    };
    read.is_ok() && light == 0
}
