//! 트레이 아이콘과 오른쪽 단추 메뉴.

use crate::art::{icon, Character};
use std::ffi::c_void;
use tiny_skia::Pixmap;
use windows::core::{HSTRING, PCWSTR};
use windows::Win32::Foundation::{HWND, LPARAM, POINT, WPARAM};
use windows::Win32::Graphics::Gdi::{CreateBitmap, DeleteObject};
use windows::Win32::UI::Shell::{
    Shell_NotifyIconW, NIF_ICON, NIF_MESSAGE, NIF_TIP, NIM_ADD, NIM_DELETE, NIM_MODIFY,
    NOTIFYICONDATAW,
};
use windows::Win32::UI::WindowsAndMessaging::{
    AppendMenuW, CreateIconIndirect, CreatePopupMenu, DestroyIcon, DestroyMenu, GetCursorPos,
    GetForegroundWindow, GetSystemMetrics, PostMessageW, SetForegroundWindow, TrackPopupMenu,
    HICON, HMENU, ICONINFO, MF_CHECKED, MF_POPUP, MF_SEPARATOR, MF_STRING, SM_CXSMICON,
    TPM_NONOTIFY, TPM_RETURNCMD, TPM_RIGHTBUTTON, WM_APP, WM_NULL,
};

/// 트레이 아이콘을 누르면 오는 메시지
pub const TRAY_MESSAGE: u32 = WM_APP + 1;

pub struct Tray {
    hwnd: HWND,
    icon: HICON,
}

impl Tray {
    pub fn new(hwnd: HWND, character: Character) -> Tray {
        let tray = Tray {
            hwnd,
            icon: make_icon(character),
        };
        tray.add();
        tray
    }

    /// 탐색기가 다시 켜지면 아이콘이 사라지므로 그때도 부른다
    pub fn add(&self) {
        let _ = unsafe { Shell_NotifyIconW(NIM_ADD, &self.data()) };
    }

    pub fn change(&mut self, character: Character) {
        let old = std::mem::replace(&mut self.icon, make_icon(character));
        unsafe {
            let _ = Shell_NotifyIconW(NIM_MODIFY, &self.data());
            let _ = DestroyIcon(old);
        }
    }

    pub fn remove(&self) {
        let _ = unsafe { Shell_NotifyIconW(NIM_DELETE, &self.data()) };
    }

    fn data(&self) -> NOTIFYICONDATAW {
        let mut data = NOTIFYICONDATAW {
            cbSize: size_of::<NOTIFYICONDATAW>() as u32,
            hWnd: self.hwnd,
            uID: 1,
            uFlags: NIF_ICON | NIF_MESSAGE | NIF_TIP,
            uCallbackMessage: TRAY_MESSAGE,
            hIcon: self.icon,
            ..Default::default()
        };
        let tip = "알림 캐릭터 시제품".encode_utf16();
        data.szTip.iter_mut().zip(tip).for_each(|(to, c)| *to = c);
        data
    }
}

fn make_icon(character: Character) -> HICON {
    let side = unsafe { GetSystemMetrics(SM_CXSMICON) }.max(16);
    to_icon(&icon(character, side as u32)).unwrap_or_default()
}

fn to_icon(picture: &Pixmap) -> windows::core::Result<HICON> {
    let side = picture.width() as i32;
    let color: Vec<u8> = picture
        .pixels()
        .iter()
        .map(|p| p.demultiply())
        .flat_map(|p| [p.blue(), p.green(), p.red(), p.alpha()])
        .collect();
    // 1비트 가리개의 한 줄은 2바이트 단위다. 투명도는 색 그림의 알파가 정한다
    let mask = vec![0u8; ((side + 15) / 16 * 2 * side) as usize];
    unsafe {
        let color = CreateBitmap(side, side, 1, 32, Some(color.as_ptr().cast::<c_void>()));
        let mask = CreateBitmap(side, side, 1, 1, Some(mask.as_ptr().cast::<c_void>()));
        let made = CreateIconIndirect(&ICONINFO {
            fIcon: true.into(),
            hbmMask: mask,
            hbmColor: color,
            ..Default::default()
        });
        let _ = DeleteObject(color.into());
        let _ = DeleteObject(mask.into());
        made
    }
}

#[derive(Clone, Debug, PartialEq)]
pub enum Command {
    Character(Character),
    Monitor(String),
    Fake(usize),
    Pin(bool),
    HideForAnHour,
    ComeBack,
    Quit,
}

pub enum Item {
    Pick(String, bool, Command),
    Group(String, Vec<Item>),
    Line,
}

/// 마우스 자리에 메뉴를 띄우고 고른 것을 돌려준다. 메뉴가 떠 있는 동안에도 창 메시지는 돈다
pub fn ask(hwnd: HWND, items: &[Item]) -> Option<Command> {
    let mut commands = Vec::new();
    let menu = build(items, &mut commands).ok()?;
    let mut at = POINT::default();
    let picked = unsafe {
        let _ = GetCursorPos(&mut at);
        // 앞 창이어야 바깥을 눌렀을 때 메뉴가 닫힌다. 닫히면 쓰던 창으로 돌려준다
        let before = GetForegroundWindow();
        let _ = SetForegroundWindow(hwnd);
        let flags = TPM_RETURNCMD | TPM_NONOTIFY | TPM_RIGHTBUTTON;
        let picked = TrackPopupMenu(menu, flags, at.x, at.y, None, hwnd, None).0;
        let _ = PostMessageW(Some(hwnd), WM_NULL, WPARAM(0), LPARAM(0));
        if GetForegroundWindow() == hwnd && before != hwnd {
            let _ = SetForegroundWindow(before);
        }
        let _ = DestroyMenu(menu);
        picked
    };
    let index = usize::try_from(picked).ok()?.checked_sub(1)?;
    commands.into_iter().nth(index)
}

fn build(items: &[Item], commands: &mut Vec<Command>) -> windows::core::Result<HMENU> {
    let menu = unsafe { CreatePopupMenu()? };
    for item in items {
        match item {
            Item::Pick(label, checked, command) => {
                commands.push(command.clone());
                let flags = if *checked { MF_CHECKED } else { MF_STRING };
                unsafe { AppendMenuW(menu, flags, commands.len(), &HSTRING::from(label))? };
            }
            Item::Group(label, items) => {
                let inner = build(items, commands)?;
                let label = HSTRING::from(label);
                unsafe { AppendMenuW(menu, MF_POPUP, inner.0 as usize, &label)? };
            }
            Item::Line => unsafe { AppendMenuW(menu, MF_SEPARATOR, 0, PCWSTR::null())? },
        }
    }
    Ok(menu)
}
