"""사진 임시 폴더 정리: 정상·오류 종료, atexit, 다음 시작 때 남은 폴더 지우기(살아 있는 앱의 폴더와 다른 파일은 남김)."""

from __future__ import annotations

import os
import subprocess
import sys
import time

import pytest

from autopost import app, photos
from autopost.flow import Job, run_reviews, run_test_draft
from autopost.photos import clean_left_temp_dirs, make_temp_dir, pid_alive, remove_open_dirs
from autopost.report import ReportWriter
from fake_server import sample_review
from test_flow import FakeDriver, api_for


def autopost_dirs(root):
    return sorted(p.name for p in root.iterdir() if p.name.startswith("autopost-"))


@pytest.fixture
def live_pid():
    proc = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(60)"])
    yield proc.pid
    proc.kill()
    proc.wait()


@pytest.fixture
def dead_pid():
    proc = subprocess.Popen([sys.executable, "-c", "pass"])
    proc.wait()
    assert not pid_alive(proc.pid)
    return proc.pid


def left_dir(root, name, files=("01_a.jpg",)):
    path = root / name
    path.mkdir()
    for f in files:
        (path / f).write_bytes(b"fake")
    return path


def test_temp_dir_name_has_pid(temp_root):
    path = make_temp_dir()
    try:
        assert path.parent == temp_root
        assert path.name.startswith(f"autopost-{os.getpid()}-")
    finally:
        photos.remove_dir(path)
    assert not path.exists()


def test_no_dir_left_after_test_draft(temp_root, tmp_path):
    driver = FakeDriver()
    run_test_draft(driver, "0.1.4", ReportWriter(tmp_path / "reports"))
    assert driver.seen_files
    assert autopost_dirs(temp_root) == []


def test_no_dir_left_after_review_and_failure(server, temp_root, tmp_path):
    server.add(sample_review("R1"))
    run_reviews(api_for(server), FakeDriver(), [Job("R1"), Job("R2", version_hint=1)], "0.1.4",
                ReportWriter(tmp_path / "reports"))
    assert autopost_dirs(temp_root) == []


def test_no_dir_left_when_driver_raises(temp_root, tmp_path):
    class Boom(FakeDriver):
        def post(self, draft, files, rr):
            raise RuntimeError("갑자기 끝남")

    with pytest.raises(RuntimeError):
        run_test_draft(Boom(), "0.1.4", ReportWriter(tmp_path / "reports"))
    assert autopost_dirs(temp_root) == []


def test_atexit_removes_dirs_of_unfinished_work(temp_root):
    path = make_temp_dir()
    (path / "01_a.jpg").write_bytes(b"fake")
    remove_open_dirs()
    assert not path.exists()
    assert autopost_dirs(temp_root) == []


def test_start_removes_dir_of_dead_app(temp_root, dead_pid):
    left = left_dir(temp_root, f"autopost-{dead_pid}-abc_1234")
    assert clean_left_temp_dirs() == [left]
    assert not left.exists()


def test_start_keeps_dir_of_running_app(temp_root, live_pid):
    running = left_dir(temp_root, f"autopost-{live_pid}-abc_1234")
    mine = make_temp_dir()
    try:
        assert clean_left_temp_dirs() == []
        assert running.exists() and mine.exists()
    finally:
        photos.remove_dir(mine)


def test_start_removes_old_pidless_dir_only_when_old_and_flat(temp_root):
    old = left_dir(temp_root, "autopost-oldabc12")
    fresh = left_dir(temp_root, "autopost-newabc12")
    nested = left_dir(temp_root, "autopost-nest1234")
    (nested / "sub").mkdir()
    long_ago = time.time() - photos.OLD_DIR_MIN_AGE_SECONDS - 60
    for path in (old, nested):
        os.utime(path, (long_ago, long_ago))
    assert clean_left_temp_dirs() == [old]
    assert fresh.exists() and nested.exists()


def test_start_leaves_other_names_and_files(temp_root, dead_pid):
    others = [left_dir(temp_root, name) for name in (
        "autopost", "autopost-notes", f"autopost-{dead_pid}-x", f"my-autopost-{dead_pid}-abc_1234",
        f"autopost-{dead_pid}-ABCDEFGH")]
    plain_file = temp_root / f"autopost-{dead_pid}-abc_1234"
    plain_file.write_bytes(b"user file")
    long_ago = time.time() - photos.OLD_DIR_MIN_AGE_SECONDS - 60
    for path in others:
        os.utime(path, (long_ago, long_ago))
    assert clean_left_temp_dirs() == []
    assert all(p.exists() for p in others) and plain_file.read_bytes() == b"user file"


def test_start_does_not_follow_links(temp_root, tmp_path, dead_pid):
    target = tmp_path / "user-folder"
    target.mkdir()
    (target / "keep.txt").write_text("keep", encoding="utf-8")
    link = temp_root / f"autopost-{dead_pid}-abc_1234"
    try:
        if sys.platform == "win32":
            subprocess.run(["cmd", "/c", "mklink", "/J", str(link), str(target)], check=True,
                           capture_output=True)
        else:
            link.symlink_to(target, target_is_directory=True)
    except (OSError, subprocess.CalledProcessError):
        pytest.skip("링크를 만들 수 없음")
    assert clean_left_temp_dirs() == []
    assert (target / "keep.txt").read_text(encoding="utf-8") == "keep"


def test_app_start_cleans_left_dirs(temp_root, dead_pid, local_app_data, monkeypatch):
    left = left_dir(temp_root, f"autopost-{dead_pid}-abc_1234")
    monkeypatch.setattr(app, "run_console", lambda args, options, paths: app.EXIT_OK)
    assert app.main(["--test-draft"]) == app.EXIT_OK
    assert not left.exists()
