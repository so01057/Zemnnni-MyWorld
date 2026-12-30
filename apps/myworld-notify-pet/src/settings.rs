//! 고른 캐릭터와 자리. `%APPDATA%\myworld-notify-pet\settings.txt`에 `이름=값` 줄로 둔다.

use crate::art::Character;
use std::path::{Path, PathBuf};
use std::{fs, io};

#[derive(Clone, Debug, PartialEq)]
pub struct Settings {
    pub character: Character,
    /// 모니터 이름 (`\\.\DISPLAY1`). 없으면 주 모니터
    pub monitor: Option<String>,
    /// 바닥에서의 자리. 왼쪽(위) 끝이 0, 오른쪽(아래) 끝이 1
    pub place: f32,
}

impl Default for Settings {
    fn default() -> Self {
        Settings {
            character: Character::Robot,
            monitor: None,
            place: 0.5,
        }
    }
}

impl Settings {
    /// 읽을 수 없는 줄은 건너뛰고 기본값을 쓴다
    pub fn parse(text: &str) -> Settings {
        let mut out = Settings::default();
        for (key, value) in text.lines().filter_map(|l| l.split_once('=')) {
            let value = value.trim();
            match key.trim() {
                "character" => out.character = Character::from_key(value).unwrap_or(out.character),
                "monitor" if !value.is_empty() => out.monitor = Some(value.to_string()),
                "place" => {
                    if let Some(place) = value.parse::<f32>().ok().filter(|p| p.is_finite()) {
                        out.place = place.clamp(0.0, 1.0);
                    }
                }
                _ => {}
            }
        }
        out
    }

    pub fn format(&self) -> String {
        format!(
            "character={}\nmonitor={}\nplace={:.4}\n",
            self.character.key(),
            self.monitor.as_deref().unwrap_or(""),
            self.place
        )
    }

    pub fn load(path: &Path) -> Settings {
        fs::read_to_string(path)
            .map(|text| Settings::parse(&text))
            .unwrap_or_default()
    }

    /// 쓰다 끊겨도 앞의 것이 남게 옆에 쓰고 바꾼다
    pub fn save(&self, path: &Path) -> io::Result<()> {
        if let Some(dir) = path.parent() {
            fs::create_dir_all(dir)?;
        }
        let next = path.with_extension("tmp");
        fs::write(&next, self.format())?;
        fs::rename(&next, path)
    }
}

pub fn default_path() -> Option<PathBuf> {
    let base = std::env::var_os("APPDATA").filter(|v| !v.is_empty())?;
    let folder = PathBuf::from(base).join("myworld-notify-pet");
    Some(folder.join("settings.txt"))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn what_is_saved_is_read_back() {
        let settings = Settings {
            character: Character::Bird,
            monitor: Some(r"\\.\DISPLAY2".into()),
            place: 0.25,
        };
        assert_eq!(Settings::parse(&settings.format()), settings);
        let default = Settings::default();
        assert_eq!(Settings::parse(&default.format()), default);
    }

    #[test]
    fn broken_values_fall_back() {
        let read = Settings::parse("character=dragon\nplace=NaN\nmonitor=\nwhat\nother=1");
        assert_eq!(read, Settings::default());
        assert_eq!(Settings::parse("place=9").place, 1.0);
    }

    #[test]
    fn saving_twice_keeps_the_last() {
        let dir = std::env::temp_dir().join(format!("notify-pet-test-{}", std::process::id()));
        let path = dir.join("settings.txt");
        let mut settings = Settings::default();
        settings.save(&path).unwrap();
        settings.character = Character::Bell;
        settings.save(&path).unwrap();
        assert_eq!(Settings::load(&path), settings);
        fs::remove_file(&path).unwrap();
        fs::remove_dir(&dir).unwrap();
        assert_eq!(Settings::load(&path), Settings::default());
    }
}
