//! 투명한 창 하나. 그림의 투명한 곳은 Windows가 누름을 뒤 창으로 넘긴다.

use super::text::dib;
use crate::geometry::Rect;
use tiny_skia::Pixmap;
use windows::core::PCWSTR;
use windows::Win32::Foundation::{COLORREF, HINSTANCE, HWND, POINT, SIZE};
use windows::Win32::Graphics::Gdi::{
    CreateCompatibleDC, DeleteDC, DeleteObject, SelectObject, AC_SRC_ALPHA, AC_SRC_OVER,
    BLENDFUNCTION, HBITMAP, HDC, HGDIOBJ,
};
use windows::Win32::UI::WindowsAndMessaging::{
    CreateWindowExW, SetWindowPos, ShowWindow, UpdateLayeredWindow, HWND_TOPMOST, SWP_NOACTIVATE,
    SWP_NOSIZE, SWP_NOZORDER, SW_HIDE, SW_SHOWNOACTIVATE, ULW_ALPHA, WS_EX_LAYERED,
    WS_EX_NOACTIVATE, WS_EX_TOOLWINDOW, WS_EX_TOPMOST, WS_POPUP,
};

pub struct Layer {
    pub hwnd: HWND,
    dc: HDC,
    canvas: Option<Canvas>,
    shown: bool,
    at: (i32, i32),
}

struct Canvas {
    bitmap: HBITMAP,
    before: HGDIOBJ,
    bits: *mut u8,
    size: (i32, i32),
}

impl Layer {
    /// `focusable`이 아니면 눌러도 포커스를 받지 않는다. 어느 쪽이든 Alt+Tab에는 나오지 않는다
    pub fn new(
        class: PCWSTR,
        title: PCWSTR,
        instance: HINSTANCE,
        focusable: bool,
    ) -> windows::core::Result<Layer> {
        let mut style = WS_EX_LAYERED | WS_EX_TOOLWINDOW | WS_EX_TOPMOST;
        if !focusable {
            style |= WS_EX_NOACTIVATE;
        }
        let instance = Some(instance);
        let hwnd = unsafe {
            CreateWindowExW(
                style, class, title, WS_POPUP, 0, 0, 1, 1, None, None, instance, None,
            )?
        };
        Ok(Layer {
            hwnd,
            dc: unsafe { CreateCompatibleDC(None) },
            canvas: None,
            shown: false,
            at: (0, 0),
        })
    }

    pub fn shown(&self) -> bool {
        self.shown
    }

    /// 그림을 바꾸고 자리를 옮긴다. 보이지 않던 창이면 보인다
    pub fn present(&mut self, picture: &Pixmap, x: i32, y: i32) {
        let size = (picture.width() as i32, picture.height() as i32);
        if self.canvas.as_ref().map(|c| c.size) != Some(size) {
            self.resize(size);
        }
        let Some(canvas) = &self.canvas else {
            return;
        };
        let count = (size.0 * size.1) as usize;
        let to = unsafe { std::slice::from_raw_parts_mut(canvas.bits.cast::<[u8; 4]>(), count) };
        for (to, from) in to.iter_mut().zip(picture.pixels()) {
            *to = [from.blue(), from.green(), from.red(), from.alpha()];
        }
        let blend = BLENDFUNCTION {
            BlendOp: AC_SRC_OVER as u8,
            BlendFlags: 0,
            SourceConstantAlpha: 255,
            AlphaFormat: AC_SRC_ALPHA as u8,
        };
        self.at = (x, y);
        unsafe {
            // 화면이 잠긴 때처럼 잠깐 실패하면 다음 그림에서 다시 그린다
            let _ = UpdateLayeredWindow(
                self.hwnd,
                None,
                Some(&POINT { x, y }),
                Some(&SIZE {
                    cx: size.0,
                    cy: size.1,
                }),
                Some(self.dc),
                Some(&POINT::default()),
                COLORREF(0),
                Some(&blend),
                ULW_ALPHA,
            );
            if !self.shown {
                self.shown = true;
                let _ = ShowWindow(self.hwnd, SW_SHOWNOACTIVATE);
                let flags = SWP_NOACTIVATE | SWP_NOSIZE;
                let _ = SetWindowPos(self.hwnd, Some(HWND_TOPMOST), x, y, 0, 0, flags);
            }
        }
    }

    /// 그림은 그대로 두고 자리만 옮긴다
    pub fn move_to(&mut self, x: i32, y: i32) {
        if self.at != (x, y) {
            self.at = (x, y);
            let flags = SWP_NOACTIVATE | SWP_NOSIZE | SWP_NOZORDER;
            let _ = unsafe { SetWindowPos(self.hwnd, None, x, y, 0, 0, flags) };
        }
    }

    pub fn rect(&self) -> Rect {
        let (w, h) = self.canvas.as_ref().map_or((0, 0), |c| c.size);
        Rect::new(self.at.0, self.at.1, self.at.0 + w, self.at.1 + h)
    }

    pub fn hide(&mut self) {
        if self.shown {
            self.shown = false;
            let _ = unsafe { ShowWindow(self.hwnd, SW_HIDE) };
        }
    }

    fn resize(&mut self, size: (i32, i32)) {
        self.release();
        if let Some((bitmap, bits)) = dib(size.0, size.1) {
            let before = unsafe { SelectObject(self.dc, bitmap.into()) };
            self.canvas = Some(Canvas {
                bitmap,
                before,
                bits,
                size,
            });
        }
    }

    fn release(&mut self) {
        if let Some(canvas) = self.canvas.take() {
            unsafe {
                SelectObject(self.dc, canvas.before);
                let _ = DeleteObject(canvas.bitmap.into());
            }
        }
    }
}

impl Drop for Layer {
    fn drop(&mut self) {
        self.release();
        let _ = unsafe { DeleteDC(self.dc) };
    }
}
