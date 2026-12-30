#![windows_subsystem = "windows"]

#[cfg(windows)]
fn main() {
    notify_pet::win::run(std::env::args().skip(1).collect());
}

#[cfg(not(windows))]
fn main() {
    eprintln!("Windows에서만 돈다");
}
