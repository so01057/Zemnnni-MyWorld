"""리뷰 여럿을 차례로 임시저장하고 MyWorld에 알린다. 시험 모드도 여기서 돈다.

흐름(리뷰마다): export → 사진 받아 byteSize·sha256 확인 → 글쓰기 창에 넣고 임시저장 → save-results → 임시 사진 지우기.
REVIEW010·028·029와 네트워크 오류는 그 리뷰만 FAILED로 알리고 다음 리뷰로 간다. 발행 안전장치에 걸리면 그 리뷰를
FAILED("안전장치로 멈춤")로 알리고 나머지는 하지 않는다.
"""

from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime
from pathlib import Path
from typing import Callable, Protocol

from playwright.sync_api import Error as PlaywrightError

from autopost.blocks import Draft, cover_file_of, tags_of
from autopost.clipboard import Backend, kept_clipboard
from autopost.editor import EditorError
from autopost.guard import PublishRefused
from autopost.myworld import ApiError, MyWorldApi
from autopost.photos import PhotoError, download_photos, make_temp_dir, remove_dir
from autopost.report import ReportWriter, ReviewReport, RunReport, clean
from autopost.testdraft import sample_draft, write_photos

GUARD_STOPPED = "안전장치로 멈춤"


class Driver(Protocol):
    def post(self, draft: Draft, photos: dict[str, Path], rr: ReviewReport) -> None: ...

    def secrets(self) -> tuple[str, ...]: ...


@dataclass
class Job:
    """display는 화면에만 보이는 이름(가게 이름). 보고서에는 리뷰 ID만 남긴다."""

    review_id: str
    display: str = ""
    version_hint: int | None = None

    @property
    def label(self) -> str:
        return f"리뷰 {self.review_id}"


class Progress:
    """화면·콘솔이 받는 진행 알림. 기본은 아무것도 하지 않는다."""

    def message(self, text: str) -> None: ...

    def review(self, index: int, total: int, label: str) -> None: ...

    def block(self, index: int, total: int) -> None: ...

    def result(self, rr: ReviewReport) -> None: ...


def _post_safely(driver: Driver, draft: Draft, photos: dict[str, Path], rr: ReviewReport) -> bool:
    """True면 안전장치로 멈춰서 더 하지 않는다."""
    try:
        driver.post(draft, photos, rr)
    except PublishRefused as e:
        rr.result, rr.reason = "FAILED", GUARD_STOPPED
        report_note = clean(str(e), driver.secrets())
        rr.guard_detail = report_note
        return True
    except EditorError as e:
        rr.result, rr.reason = "FAILED", clean(str(e), driver.secrets())
    except PlaywrightError as e:
        rr.result, rr.reason = "FAILED", "에디터 동작 실패: " + (clean(str(e), driver.secrets()) or "")
    return False


def run_reviews(api: MyWorldApi, driver: Driver, jobs: list[Job], app_version: str,
                writer: ReportWriter, progress: Progress | None = None) -> RunReport:
    progress = progress or Progress()
    report = RunReport(app_version=app_version, mode="리뷰 임시저장")
    stopped = False
    for i, job in enumerate(jobs, 1):
        if stopped:
            report.notes.append(f"안전장치로 멈춰 하지 않은 리뷰: {job.label}")
            continue
        progress.review(i, len(jobs), job.display or job.label)
        rr = ReviewReport(review_id=job.review_id, label=job.label)
        report.reviews.append(rr)
        tmp = None
        try:
            export = api.export(job.review_id)
            draft_info = export.get("draft") or {}
            rr.draft_version = int(draft_info.get("version"))
            draft = Draft(job.review_id, rr.draft_version, str(draft_info.get("title") or ""),
                          list(draft_info.get("blocks") or []), cover_file_of(draft_info), tags_of(draft_info))
            tmp = make_temp_dir()
            photos = download_photos(api, export, tmp)
            rr.photos = list(photos)
            stopped = _post_safely(driver, draft, photos, rr)
        except ApiError as e:
            rr.result, rr.reason = "FAILED", e.short()
        except PhotoError as e:
            rr.result, rr.reason = "FAILED", str(e)
        except (TypeError, ValueError, KeyError) as e:
            rr.result, rr.reason = "FAILED", f"내보내기 모양이 예상과 다름({e.__class__.__name__})"
        finally:
            remove_dir(tmp)
        _report_result(api, rr, job, app_version)
        writer.write(report)
        progress.result(rr)
    report.finished_at = _now()
    writer.write(report)
    return report


def _report_result(api: MyWorldApi, rr: ReviewReport, job: Job, app_version: str) -> None:
    version = rr.draft_version if rr.draft_version is not None else job.version_hint
    if version is None:
        rr.reported = "알리지 못함(초안 버전을 모름)"
        return
    try:
        api.save_result(rr.review_id, version, rr.result, rr.reason, app_version)
        rr.reported = f"보냄({rr.result})"
    except ApiError as e:
        rr.reported = f"알리지 못함({e.code or e.status or '연결 실패'})"


def run_test_draft(driver: Driver, app_version: str, writer: ReportWriter,
                   progress: Progress | None = None) -> RunReport:
    """지어낸 초안을 넣고 임시저장한다. MyWorld API는 부르지 않는다."""
    progress = progress or Progress()
    report = RunReport(app_version=app_version, mode="시험 글 넣기")
    draft = sample_draft()
    rr = ReviewReport(review_id=draft.review_id, label="시험 글", draft_version=draft.version)
    report.reviews.append(rr)
    progress.review(1, 1, rr.label)
    tmp = make_temp_dir()
    try:
        photos = write_photos(draft, tmp)
        rr.photos = list(photos)
        _post_safely(driver, draft, photos, rr)
    finally:
        remove_dir(tmp)
    rr.reported = "시험 모드라 알리지 않음"
    report.finished_at = _now()
    writer.write(report)
    progress.result(rr)
    return report


def _now() -> datetime:
    return datetime.now()


class EditorDriver:
    """NaverDriver로 글쓰기 창을 열고 Poster로 넣는다."""

    def __init__(self, naver, poster_factory: Callable[[], object], clipboard: Backend | None = None):
        self.naver = naver
        self.poster_factory = poster_factory
        self.clipboard = clipboard

    def secrets(self) -> tuple[str, ...]:
        return self.naver.secrets()

    def post(self, draft: Draft, photos: dict[str, Path], rr: ReviewReport) -> None:
        """넣는 동안 덮어쓴 클립보드는 리뷰가 끝나면(실패·안전장치로 멈춰도) 사용자의 원래 내용으로 되돌린다."""
        with kept_clipboard(self.clipboard):
            editor = self.naver.prepare()
            self.poster_factory().post(editor, draft, photos, rr)
