//! 말풍선과 목록의 색. `apps/myworld-ui-common/src/themeTokens.css`의 값을 옮겨 적었다.

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Rgb(pub u8, pub u8, pub u8);

#[derive(Clone, Copy, Debug)]
pub struct Theme {
    pub surface: Rgb,
    pub raised: Rgb,
    pub border: Rgb,
    pub text: Rgb,
    pub text_secondary: Rgb,
    pub text_muted: Rgb,
    pub primary_text: Rgb,
}

pub const LIGHT: Theme = Theme {
    surface: Rgb(0xff, 0xff, 0xff),
    raised: Rgb(0xef, 0xf2, 0xf5),
    border: Rgb(0x81, 0x8b, 0x98),
    text: Rgb(0x1f, 0x23, 0x28),
    text_secondary: Rgb(0x42, 0x4a, 0x53),
    text_muted: Rgb(0x59, 0x63, 0x6e),
    primary_text: Rgb(0x09, 0x69, 0xda),
};

pub const DARK: Theme = Theme {
    surface: Rgb(0x16, 0x1b, 0x22),
    raised: Rgb(0x1c, 0x21, 0x28),
    border: Rgb(0x6e, 0x76, 0x81),
    text: Rgb(0xe6, 0xed, 0xf3),
    text_secondary: Rgb(0xad, 0xba, 0xc7),
    text_muted: Rgb(0x8b, 0x94, 0x9e),
    primary_text: Rgb(0x44, 0x93, 0xf8),
};

/// 안 읽은 수 배지. 바탕 화면이 무엇이든 보이게 밝기 설정을 따르지 않는다
pub const BADGE: Rgb = Rgb(0xcf, 0x22, 0x2e);
pub const ON_BADGE: Rgb = Rgb(0xff, 0xff, 0xff);

pub fn theme(dark: bool) -> &'static Theme {
    if dark {
        &DARK
    } else {
        &LIGHT
    }
}
