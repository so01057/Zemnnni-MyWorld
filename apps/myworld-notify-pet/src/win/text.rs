//! 글자. GDI로 흑백 글자를 그려 그 밝기를 덮는 정도로 쓴다.

use crate::theme::Rgb;
use std::collections::HashMap;
use tiny_skia::{Pixmap, PremultipliedColorU8};
use windows::core::w;
use windows::Win32::Foundation::{COLORREF, SIZE};
use windows::Win32::Graphics::Gdi::{
    CreateCompatibleDC, CreateDIBSection, CreateFontIndirectW, DeleteDC, DeleteObject, GdiFlush,
    GetTextExtentPoint32W, SelectObject, SetBkMode, SetTextColor, TextOutW, ANTIALIASED_QUALITY,
    BITMAPINFO, BITMAPINFOHEADER, DEFAULT_CHARSET, DIB_RGB_COLORS, FW_BOLD, FW_NORMAL, HBITMAP,
    HDC, HFONT, LOGFONTW, TRANSPARENT,
};

/// 글꼴 크기(픽셀)와 굵기
#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub struct Font {
    pub px: i32,
    pub bold: bool,
}

pub struct Text {
    dc: HDC,
    fonts: HashMap<Font, HFONT>,
}

impl Default for Text {
    fn default() -> Text {
        let dc = unsafe { CreateCompatibleDC(None) };
        unsafe {
            SetBkMode(dc, TRANSPARENT);
            SetTextColor(dc, COLORREF(0x00ff_ffff));
        }
        Text {
            dc,
            fonts: HashMap::new(),
        }
    }
}

impl Text {
    fn select(&mut self, font: Font) {
        let handle = *self.fonts.entry(font).or_insert_with(|| {
            let weight = if font.bold { FW_BOLD } else { FW_NORMAL };
            let mut log = LOGFONTW {
                lfHeight: -font.px,
                lfWeight: weight.0 as i32,
                lfCharSet: DEFAULT_CHARSET,
                lfQuality: ANTIALIASED_QUALITY,
                ..Default::default()
            };
            let face = w!("Malgun Gothic");
            let face = unsafe { face.as_wide() };
            log.lfFaceName[..face.len()].copy_from_slice(face);
            unsafe { CreateFontIndirectW(&log) }
        });
        unsafe { SelectObject(self.dc, handle.into()) };
    }

    pub fn size(&mut self, text: &str, font: Font) -> (i32, i32) {
        self.select(font);
        let wide: Vec<u16> = text.encode_utf16().collect();
        let mut size = SIZE::default();
        let _ = unsafe { GetTextExtentPoint32W(self.dc, &wide, &mut size) };
        (size.cx, size.cy)
    }

    pub fn width(&mut self, text: &str, font: Font) -> i32 {
        self.size(text, font).0
    }

    /// `at`은 글자 상자의 왼쪽 위
    pub fn draw(&mut self, to: &mut Pixmap, at: (i32, i32), text: &str, font: Font, color: Rgb) {
        let (w, h) = self.size(text, font);
        if w <= 0 || h <= 0 {
            return;
        }
        let wide: Vec<u16> = text.encode_utf16().collect();
        let Some((bitmap, bits)) = dib(w, h) else {
            return;
        };
        unsafe {
            let before = SelectObject(self.dc, bitmap.into());
            let _ = TextOutW(self.dc, 0, 0, &wide);
            let _ = GdiFlush();
            let cover = std::slice::from_raw_parts(bits.cast::<[u8; 4]>(), (w * h) as usize);
            blend(to, at, w, cover, color);
            SelectObject(self.dc, before);
            let _ = DeleteObject(bitmap.into());
        }
    }
}

impl Drop for Text {
    fn drop(&mut self) {
        unsafe {
            let _ = DeleteDC(self.dc);
            for font in self.fonts.values() {
                let _ = DeleteObject((*font).into());
            }
        }
    }
}

fn blend(to: &mut Pixmap, at: (i32, i32), w: i32, cover: &[[u8; 4]], color: Rgb) {
    let (width, height) = (to.width() as i32, to.height() as i32);
    let pixels = to.pixels_mut();
    for (i, cover) in cover.iter().enumerate() {
        let (x, y) = (at.0 + i as i32 % w, at.1 + i as i32 / w);
        let a = u32::from(cover[1]);
        if a == 0 || x < 0 || y < 0 || x >= width || y >= height {
            continue;
        }
        let pixel = &mut pixels[(y * width + x) as usize];
        let mix =
            |new: u8, old: u8| ((u32::from(new) * a + u32::from(old) * (255 - a)) / 255) as u8;
        let alpha = mix(255, pixel.alpha());
        let mixed = PremultipliedColorU8::from_rgba(
            mix(color.0, pixel.red()).min(alpha),
            mix(color.1, pixel.green()).min(alpha),
            mix(color.2, pixel.blue()).min(alpha),
            alpha,
        );
        *pixel = mixed.unwrap_or(*pixel);
    }
}

/// 위에서 아래로 놓인 32비트 그림. 처음에는 모두 0이다
pub fn dib(w: i32, h: i32) -> Option<(HBITMAP, *mut u8)> {
    let info = BITMAPINFO {
        bmiHeader: BITMAPINFOHEADER {
            biSize: size_of::<BITMAPINFOHEADER>() as u32,
            biWidth: w,
            biHeight: -h,
            biPlanes: 1,
            biBitCount: 32,
            ..Default::default()
        },
        ..Default::default()
    };
    let mut bits = std::ptr::null_mut();
    let bitmap =
        unsafe { CreateDIBSection(None, &info, DIB_RGB_COLORS, &mut bits, None, 0) }.ok()?;
    (!bits.is_null()).then_some((bitmap, bits.cast()))
}
