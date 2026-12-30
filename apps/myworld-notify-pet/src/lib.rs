//! 작업 표시줄 위를 돌아다니는 알림 캐릭터.
//!
//! `win` 밖의 모듈은 Windows API를 부르지 않아 단위 시험으로 확인한다.

pub mod art;
pub mod geometry;
pub mod layout;
pub mod motion;
pub mod notice;
pub mod panel;
pub mod settings;
pub mod theme;

#[cfg(windows)]
pub mod win;
