"""진입점·화면 테스트. 기본 Chrome 프로필은 브라우저를 열기 전에 거절한다."""

from __future__ import annotations

import queue

import pytest

from autopost import app
from autopost.flow import Progress
from autopost.report import ReviewReport, RunReport


def test_default_profile_refused_before_browser(local_app_data, monkeypatch, capsys):
    def boom(*args, **kwargs):
        raise AssertionError("브라우저를 열면 안 된다")

    monkeypatch.setattr("autopost.worker.Worker", boom)
    default = local_app_data / "Google" / "Chrome" / "User Data" / "Default"
    assert app.main(["--test-draft", "--profile-dir", str(default)]) == app.EXIT_USAGE
    assert "기본 Chrome 프로필" in capsys.readouterr().err


def test_usage_and_version(capsys):
    assert app.main(["--version"]) == app.EXIT_OK
    assert app.main(["--nope"]) == app.EXIT_USAGE


def test_bad_editor_config_is_usage_error(local_app_data, tmp_path, capsys):
    bad = tmp_path / "bad.json"
    bad.write_text('{"unknownKey": 1}', encoding="utf-8")
    assert app.main(["--test-draft", "--editor-config", str(bad)]) == app.EXIT_USAGE
    assert "unknownKey" in capsys.readouterr().err


def test_exit_codes():
    saved = ReviewReport("R1", "r", result="SAVED")
    failed = ReviewReport("R2", "r", result="FAILED", reason="임시저장을 확인하지 못함")
    guard = ReviewReport("R3", "r", result="FAILED", reason="안전장치로 멈춤")
    assert app.exit_code(RunReport("0", "m", reviews=[saved])) == app.EXIT_OK
    assert app.exit_code(RunReport("0", "m", reviews=[saved, failed])) == app.EXIT_FAILED
    assert app.exit_code(RunReport("0", "m", reviews=[saved, guard])) == app.EXIT_GUARD
    assert app.exit_code(RunReport("0", "m", reviews=[])) == app.EXIT_FAILED


class FakeWorker:
    """화면 테스트용: 브라우저 없이 정해진 목록·결과를 준다."""

    def __init__(self, options, paths, progress: Progress, ask_blog_id):
        self.progress = progress

    def start(self):
        pass

    def naver_logged_in(self):
        return False

    def myworld_logged_in(self, eager=False):
        return True

    def newer_version(self):
        return "0.9.0"

    def list_reviews(self, include_saved):
        items = [{"reviewId": "R1", "storeName": "지어낸 골목 국숫집", "status": "CONFIRMED",
                  "modifiedAt": "2026-12-19T10:00:00Z", "latestDraftVersion": 2}]
        if include_saved:
            items.append({"reviewId": "R2", "storeName": "지어낸 국숫집 2호점", "status": "SAVED",
                          "modifiedAt": "2026-12-18T10:00:00Z", "latestDraftVersion": 1})
        return items

    def run(self, jobs):
        report = RunReport("0.1.0", "리뷰 임시저장")
        for i, job in enumerate(jobs, 1):
            self.progress.review(i, len(jobs), job.display)
            self.progress.block(3, 12)
            rr = ReviewReport(job.review_id, job.label, result="SAVED", reported="보냄(SAVED)")
            self.progress.result(rr)
        return report

    def close(self):
        pass


class WaitingWorker(FakeWorker):
    """아직 로그인하지 않은 worker. 바로 확인하라고 부른 횟수를 센다."""

    eager_checks = 0

    def myworld_logged_in(self, eager=False):
        self.eager_checks += eager
        return False


def test_gui_checks_login_once_when_user_comes_back(local_app_data):
    tk = pytest.importorskip("tkinter")
    try:
        root = tk.Tk()
    except tk.TclError:
        pytest.skip("화면이 없어 건너뜀")
    from autopost import gui
    from autopost.paths import AppPaths

    paths = AppPaths.from_environment()
    options = app.resolve_options(app.build_parser().parse_args([]), paths)
    ui = gui.App(root, options, paths, WaitingWorker)
    commands = ui.thread.commands
    ui.away = False
    ui._came_back()
    assert commands.empty()
    ui._note_away()
    ui._came_back()
    ui._came_back()
    assert commands.get_nowait() == ("check_login",) and commands.empty()
    ui.thread.worker = WaitingWorker(options, paths, Progress(), None)
    ui.thread._handle(("check_login",))
    ui.thread._poll_login()
    assert ui.thread.worker.eager_checks == 1
    ui.thread.myworld_ok = True
    ui._note_away()
    ui._came_back()
    assert commands.empty()
    root.destroy()


def test_gui_shows_status_reviews_and_results(local_app_data, monkeypatch):
    tk = pytest.importorskip("tkinter")
    try:
        root = tk.Tk()
    except tk.TclError:
        pytest.skip("화면이 없어 건너뜀")
    from autopost import gui
    from autopost.paths import AppPaths

    paths = AppPaths.from_environment()
    options = app.resolve_options(app.build_parser().parse_args([]), paths)
    ui = gui.App(root, options, paths, FakeWorker)
    monkeypatch.setattr(gui.messagebox, "askokcancel", lambda *a, **k: True)
    ui.thread.start()

    def pump(until, limit=200):
        for _ in range(limit):
            try:
                while True:
                    ui._on_event(ui.events.get(timeout=0.05))
            except queue.Empty:
                pass
            root.update()
            if until():
                return
        raise AssertionError("화면이 기대한 상태가 되지 않음")

    pump(lambda: ui.tree.get_children())
    assert ui.myworld_status.cget("text") == "MyWorld: 로그인됨"
    assert "네이버: 로그인 전" in ui.naver_status.cget("text")
    assert "새 버전 0.9.0" in ui.new_version.cget("text")
    assert ui.tree.item("R1")["values"][0] == "지어낸 골목 국숫집"
    assert str(ui.start_button.cget("state")) == "normal"
    ui.tree.selection_set("R1")
    ui.start()
    pump(lambda: ui.results.get_children() and not ui.busy)
    row = ui.results.item(ui.results.get_children()[0])["values"]
    assert row[:2] == ["지어낸 골목 국숫집", "임시저장함"]
    assert ui.block_text.cget("text") == "블록 3/12"
    ui.thread.commands.put(("quit",))
    ui.thread.join(5)
    root.destroy()
