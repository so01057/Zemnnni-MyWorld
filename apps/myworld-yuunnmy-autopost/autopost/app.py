"""오토 포스팅 진입점. 인자가 없으면 화면(tkinter)을 열고, --test-draft·--review면 화면 없이 한 번 돌고 끝난다.

종료 코드: 0 모두 임시저장, 1 실패가 있음, 2 발행 안전장치로 멈춤, 64 잘못된 인자 또는 기본 Chrome 프로필.
"""

from __future__ import annotations

import argparse
import os
import sys
from pathlib import Path

from autopost.browser import BrowserError
from autopost.config import ConfigError
from autopost.flow import GUARD_STOPPED, Job, Progress
from autopost.myworld import DEFAULT_BASE_URL, api_url_for
from autopost.paths import AppPaths, DefaultProfileError
from autopost.photos import clean_left_temp_dirs
from autopost.report import ReviewReport, RunReport
from autopost.version import VERSION

EXIT_OK, EXIT_FAILED, EXIT_GUARD, EXIT_USAGE = 0, 1, 2, 64


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="AutoPosting", description="오토 포스팅: 확정한 리뷰를 네이버 블로그에 임시저장합니다.")
    p.add_argument("--base-url", default=DEFAULT_BASE_URL, help="MyWorld 화면 주소(기본 운영)")
    p.add_argument("--api-url", help="MyWorld API 주소(기본: 운영이면 운영 게이트웨이, 아니면 --base-url)")
    p.add_argument("--profile-dir", type=Path, help="전용 Chrome 프로필 폴더")
    p.add_argument("--reports-dir", type=Path, help="보고서 폴더")
    p.add_argument("--editor-config", type=Path, help="선택자 덮어쓰기 파일(기본 %%LOCALAPPDATA%%\\myworld-autopost\\naver-editor.json)")
    p.add_argument("--channel", default="chrome", help="설치된 브라우저(chrome 또는 msedge, 기본 chrome)")
    p.add_argument("--headless", action="store_true", help="창 없이(로그인이 남은 전용 프로필에서만)")
    p.add_argument("--test-draft", action="store_true", help="화면 없이 시험 글을 넣고 임시저장(MyWorld API를 부르지 않음)")
    p.add_argument("--review", action="append", default=[], metavar="ID", help="화면 없이 이 리뷰를 임시저장(여러 번 줄 수 있음)")
    p.add_argument("--diagnose", action="store_true",
                   help="블록을 넣을 때마다 에디터 상태(컴포넌트 종류·선택·글자 수)를 보고서에 남김")
    p.add_argument("--monitor", default=os.environ.get("MYWORLD_AUTOPOST_MONITOR"), metavar="NAME",
                   help="창을 띄울 모니터(예: \\\\.\\DISPLAY1 또는 1, 기본은 환경 변수 MYWORLD_AUTOPOST_MONITOR, 없으면 주 모니터)")
    p.add_argument("--login-wait", type=int, default=600, help="화면 없이 돌 때 MyWorld 로그인을 기다리는 초(기본 600)")
    p.add_argument("--version", action="version", version=f"오토 포스팅 {VERSION}")
    return p


def resolve_options(args, paths: AppPaths):
    from autopost.worker import Options

    base = args.base_url.rstrip("/")
    return Options(
        base_url=base,
        api_url=(args.api_url or api_url_for(base)).rstrip("/"),
        profile_dir=args.profile_dir or paths.profile_dir,
        reports_dir=args.reports_dir or paths.reports_dir,
        editor_config=args.editor_config or paths.editor_override,
        channel=args.channel,
        headless=args.headless,
        diagnose=args.diagnose,
        monitor=args.monitor,
    )


class ConsoleProgress(Progress):
    def message(self, text: str) -> None:
        print(text, flush=True)

    def review(self, index: int, total: int, label: str) -> None:
        print(f"리뷰 {index}/{total}: {label}", flush=True)

    def block(self, index: int, total: int) -> None:
        print(f"  블록 {index}/{total}", flush=True)

    def result(self, rr: ReviewReport) -> None:
        print(f"  결과: {rr.result}" + (f" ({rr.reason})" if rr.reason else ""), flush=True)
        for w in rr.warnings:
            print(f"  !!! 확인 필요: {w}", flush=True)
        for n in rr.notices:
            print(f"  알림: {n}", flush=True)


def exit_code(report: RunReport) -> int:
    if any(r.reason == GUARD_STOPPED for r in report.reviews):
        return EXIT_GUARD
    if report.reviews and all(r.result == "SAVED" for r in report.reviews) and not report.notes:
        return EXIT_OK
    return EXIT_FAILED


def run_console(args, options, paths: AppPaths) -> int:
    from autopost.worker import Worker

    progress = ConsoleProgress()

    def ask_blog_id() -> str | None:
        if not sys.stdin or not sys.stdin.isatty():
            return None
        return input("블로그 아이디(이번 실행에서만 씀, 저장하지 않음): ")

    worker = Worker(options, paths, progress, ask_blog_id)
    try:
        worker.start()
        if args.test_draft:
            report = worker.run_test()
        else:
            print("MyWorld 탭에서 로그인하세요. 로그인되면 저절로 이어집니다.", flush=True)
            if not worker.wait_myworld_login(args.login_wait):
                print("MyWorld 로그인을 확인하지 못했습니다.", flush=True)
                return EXIT_FAILED
            jobs = [Job(review_id=r) for r in args.review]
            report = worker.run(jobs)
        print(f"보고서: {report.path}", flush=True)
        return exit_code(report)
    finally:
        worker.close()


def _attach_console() -> None:
    """창 앱(--windowed)으로 빌드한 exe를 터미널에서 돌릴 때 출력이 보이게 부모 콘솔에 붙는다."""
    if sys.stdout is not None or os.name != "nt":
        return
    import ctypes

    if ctypes.windll.kernel32.AttachConsole(-1):
        sys.stdout = open("CONOUT$", "w", encoding="utf-8", errors="replace")
        sys.stderr = sys.stdout
    else:
        sys.stdout = open(os.devnull, "w", encoding="utf-8")
        sys.stderr = sys.stdout


def main(argv: list[str] | None = None) -> int:
    argv = sys.argv[1:] if argv is None else argv
    console = bool(set(argv) & {"--test-draft", "--review", "--help", "-h", "--version"}) or any(
        a.startswith("--review=") for a in argv)
    if console:
        _attach_console()
    try:
        args = build_parser().parse_args(argv)
    except SystemExit as e:
        return EXIT_OK if e.code == 0 else EXIT_USAGE
    paths = AppPaths.from_environment()
    options = resolve_options(args, paths)
    try:
        paths.require_dedicated_profile(options.profile_dir)
    except DefaultProfileError as e:
        _fail(str(e), console)
        return EXIT_USAGE
    clean_left_temp_dirs()
    try:
        if args.test_draft or args.review:
            return run_console(args, options, paths)
        from autopost.gui import run_gui

        return run_gui(options, paths)
    except ConfigError as e:
        _fail(str(e), console)
        return EXIT_USAGE
    except BrowserError as e:
        _fail(str(e), console)
        return EXIT_FAILED


def _fail(message: str, console: bool) -> None:
    if console:
        print(message, file=sys.stderr, flush=True)
        return
    try:
        import tkinter
        from tkinter import messagebox

        root = tkinter.Tk()
        root.withdraw()
        messagebox.showerror("오토 포스팅", message)
        root.destroy()
    except Exception:
        print(message, file=sys.stderr)
