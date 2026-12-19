"""작은 화면 배치(창 크기·줄바꿈·칸 폭)와 배포 zip 경로."""

from __future__ import annotations

import queue
import zipfile

import pytest

from autopost import gui
from make_zip import make_zip


def test_window_fits_work_area_on_small_laptop():
    # 1366x768, 125%: 작업 표시줄 60px를 뺀 작업 영역 1366x708.
    w, h, x, y, min_w, min_h = gui.window_geometry((0, 0, 1366, 708), 1.25)
    frame_w, frame_h = (int(n * 1.25) for n in gui.WINDOW_FRAME)
    assert y + h + frame_h <= 708
    assert x + w + frame_w <= 1366
    assert (min_w, min_h) == (750, h)
    assert min_h <= h


def test_window_keeps_default_size_on_big_screen():
    w, h, x, y, min_w, min_h = gui.window_geometry((0, 0, 1920, 1032), 1.0)
    assert (w, h) == gui.WINDOW_SIZE
    assert (min_w, min_h) == gui.WINDOW_MIN
    assert x == (1920 - 900 - 16) // 2 and y == (1032 - 860 - 40) // 2


def test_window_respects_work_area_offset():
    # 작업 표시줄이 위에 있으면 작업 영역이 y=48에서 시작한다.
    _, h, _, y, _, min_h = gui.window_geometry((0, 48, 1024, 552), 1.0)
    assert y >= 48 and y + h + 40 <= 600
    assert min_h <= h


def test_flow_rows_wraps_when_narrow():
    assert gui.flow_rows([100, 100, 100], 400, 10) == [[0, 1, 2]]
    assert gui.flow_rows([100, 100, 100], 250, 10) == [[0, 1], [2]]
    assert gui.flow_rows([500, 100], 300, 10) == [[0], [1]]
    assert gui.flow_rows([], 300, 10) == []


def test_fit_columns_matches_width_and_keeps_minimums():
    widths, mins = [220, 90, 300, 150], [120, 80, 100, 110]
    for avail in (410, 540, 760, 1100):
        out = gui.fit_columns(widths, mins, avail)
        assert sum(out) == avail
        assert all(o >= m for o, m in zip(out, mins))
    assert gui.fit_columns(widths, mins, 760) == widths
    small = gui.fit_columns(widths, mins, 205)
    assert sum(small) == 205 and all(o > 0 for o in small)


def _gui(local_app_data):
    tk = pytest.importorskip("tkinter")
    try:
        root = tk.Tk()
    except tk.TclError:
        pytest.skip("화면이 없어 건너뜀")
    from autopost import app
    from autopost.paths import AppPaths
    from test_app import FakeWorker

    paths = AppPaths.from_environment()
    options = app.resolve_options(app.build_parser().parse_args([]), paths)
    return root, gui.App(root, options, paths, FakeWorker)


def test_gui_at_600_wide_nothing_clipped(local_app_data):
    root, ui = _gui(local_app_data)
    try:
        root.geometry("600x560")
        ui.thread.start()
        for _ in range(200):
            try:
                while True:
                    ui._on_event(ui.events.get(timeout=0.02))
            except queue.Empty:
                pass
            root.update()
            if ui.tree.get_children():
                break
        root.update()
        inner = root.winfo_width()
        for widget in (ui.myworld_status, ui.naver_status, ui.new_version, ui.start_button, ui.test_button):
            assert widget.winfo_rootx() + widget.winfo_width() <= root.winfo_rootx() + inner, widget
        for tree in (ui.tree, ui.results):
            total = sum(int(tree.column(c, "width")) for c in tree["columns"])
            assert total <= tree.winfo_width()
        assert ui.results.winfo_height() > 0
    finally:
        ui.thread.commands.put(("quit",))
        ui.thread.join(5)
        root.destroy()


def test_zip_uses_forward_slashes(tmp_path):
    src = tmp_path / "AutoPosting"
    (src / "_internal" / "autopost").mkdir(parents=True)
    (src / "AutoPosting.exe").write_bytes(b"exe")
    (src / "_internal" / "autopost" / "naver-editor.json").write_text("{}", encoding="utf-8")
    zip_path = tmp_path / "autopost-test-win64.zip"
    make_zip(src, zip_path)
    with zipfile.ZipFile(zip_path) as zf:
        names = zf.namelist()
        assert all("\\" not in n for n in names)
        assert "AutoPosting/AutoPosting.exe" in names
        assert "AutoPosting/_internal/autopost/naver-editor.json" in names
        assert all(n.startswith("AutoPosting/") for n in names)
        out = tmp_path / "out"
        zf.extractall(out)
    assert (out / "AutoPosting" / "_internal" / "autopost" / "naver-editor.json").read_text(encoding="utf-8") == "{}"
