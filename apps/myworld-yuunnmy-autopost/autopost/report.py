"""보고서. %LOCALAPPDATA%\\myworld-autopost\\reports\\<시각>.txt

리뷰마다 블록별 넣기 방법·결과, 건너뛴 블록, 임시저장 확인 여부를 남긴다. 블로그 아이디·토큰·글 본문은 남기지 않는다
(블록 종류·글자 수·사진 파일 이름까지만). 오류 문구는 첫 줄만 남기고 주소·이메일·아이디를 가린다.
"""

from __future__ import annotations

import re
from dataclasses import dataclass, field
from datetime import datetime
from pathlib import Path

MAX_LENGTH = 300
_URL = re.compile(r"(?i)\b[a-z][a-z0-9+.-]*://\S+|\bwww\.\S+|\b[a-z0-9-]+(\.[a-z0-9-]+)*\.(com|net|kr|io|org)(/\S*)?")
_WIN_PATH = re.compile(r"\b[A-Za-z]:\\[^'\"\n]*")
_EMAIL = re.compile(r"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}")
_BEARER = re.compile(r"(?i)bearer\s+\S+")
_CONTROL = re.compile(r"[\x00-\x1f\x7f]")


def clean(message: str | None, secrets: tuple[str, ...] = ()) -> str | None:
    """보고서·MyWorld에 보낼 짧은 이유. Playwright 오류의 call log(요소 HTML이 들어 글이 샌다)는 버린다."""
    if message is None or not str(message).strip():
        return None
    text = str(message).strip().split("\n", 1)[0]
    text = _EMAIL.sub("[이메일]", text)
    text = _URL.sub("[주소]", text)
    text = _WIN_PATH.sub("[경로]", text)
    text = _BEARER.sub("Bearer [가림]", text)
    for secret in secrets:
        if secret and secret.strip():
            text = re.sub(re.escape(secret), "[가림]", text, flags=re.IGNORECASE)
    text = _CONTROL.sub(" ", text).strip()
    return text[:MAX_LENGTH]


@dataclass
class Attempt:
    method: str
    label: str
    inserted: bool = False
    success: bool = False
    checks: dict[str, bool] = field(default_factory=dict)
    error: str | None = None
    millis: int = 0
    caret_start: str | None = None
    caret_move: str | None = None
    caret_ready: str | None = None
    caret_after: str | None = None
    diagnosis: list[str] = field(default_factory=list)

    def caret_line(self) -> str | None:
        """넣기 전후 캐럿이 있던 컴포넌트 종류. 글은 남기지 않는다."""
        if self.caret_start is None:
            return None
        parts = [f"처음 {self.caret_start}"]
        if self.caret_move:
            parts.append(f"옮김({self.caret_move}) {self.caret_ready or '-'}")
        parts.append(f"넣은 뒤 {self.caret_after or '-'}")
        return "커서: " + " → ".join(parts)


@dataclass
class BlockResult:
    """detail은 보고서에만 남기는 설명(장소를 지도로 못 넣은 까닭), notice는 화면 결과 줄에도 보이는 알림이다.
    warning은 사람이 네이버에서 고쳐야 하는 일(노란 줄)이다.
    placed_as는 블록 종류와 다른 컴포넌트로 넣었을 때의 종류(지도 대신 글이면 ["text"])."""

    index: int
    type: str
    chars: int = 0
    files: list[str] = field(default_factory=list)
    attempts: list[Attempt] = field(default_factory=list)
    skipped: str | None = None
    inserted: bool = False
    stopped: str | None = None
    detail: str | None = None
    notice: str | None = None
    warning: str | None = None
    placed_as: list[str] | None = None

    @property
    def status(self) -> str:
        """stopped는 리뷰를 멈추게 한 블록과 그 뒤 블록이다. 에디터에 무엇이 들어갔든 "멈춤"으로 보인다."""
        if self.stopped:
            return "멈춤"
        if self.skipped:
            return "건너뜀"
        if not self.inserted:
            return "못 넣음"
        if any(a.success for a in self.attempts):
            return "넣음"
        return "넣음(확인 안 됨)"


@dataclass
class ReviewReport:
    review_id: str
    label: str
    draft_version: int | None = None
    title_ok: bool | None = None
    order_kept: bool | None = None
    blocks: list[BlockResult] = field(default_factory=list)
    saved: bool = False
    result: str = "FAILED"
    reason: str | None = None
    reported: str | None = None
    photos: list[str] = field(default_factory=list)
    guard_detail: str | None = None
    cover: str | None = None
    warnings: list[str] = field(default_factory=list)
    notices: list[str] = field(default_factory=list)

    def shown_reason(self) -> str | None:
        """화면 결과 칸의 이유. 실패 이유, 사람이 고칠 것(warnings, 노란 줄), 알려만 주는 것(notices) 순서로 잇는다."""
        return " / ".join([*([self.reason] if self.reason else []), *self.warnings, *self.notices]) or None


@dataclass
class RunReport:
    app_version: str
    mode: str
    started_at: datetime = field(default_factory=datetime.now)
    finished_at: datetime | None = None
    reviews: list[ReviewReport] = field(default_factory=list)
    notes: list[str] = field(default_factory=list)
    path: Path | None = None

    def render(self) -> str:
        out = [
            "오토 포스팅 보고서",
            f"앱 버전: {self.app_version}",
            f"모드: {self.mode}",
            f"시작: {self.started_at:%Y-%m-%d %H:%M:%S}",
            f"끝: {self.finished_at:%Y-%m-%d %H:%M:%S}" if self.finished_at else "끝: (진행 중)",
            "",
        ]
        for note in self.notes:
            out.append(f"알림: {note}")
        if self.notes:
            out.append("")
        for i, r in enumerate(self.reviews, 1):
            out.append(f"== 리뷰 {i}: {r.label} ==")
            if r.draft_version is not None:
                out.append(f"초안 버전: {r.draft_version}")
            if r.photos:
                out.append("사진: " + ", ".join(r.photos))
            out.append(f"제목 확인: {_yes_no(r.title_ok)}")
            for b in r.blocks:
                detail = [f"{b.index:>3}. {b.type:<10} {b.status}"]
                if b.chars:
                    detail.append(f"글자 {b.chars}")
                if b.files:
                    detail.append("파일 " + ", ".join(b.files))
                if b.stopped or b.skipped:
                    detail.append(f"이유: {b.stopped or b.skipped}")
                if b.detail:
                    detail.append(f"설명: {b.detail}")
                out.append("  ".join(detail))
                for a in b.attempts:
                    checks = " ".join(f"{k}={'O' if v else 'X'}" for k, v in a.checks.items())
                    line = f"       - {a.label}: {'넣음' if a.inserted else '안 들어감'}, {a.millis}ms"
                    if checks:
                        line += f" [{checks}]"
                    if a.error:
                        line += f" 오류: {a.error}"
                    out.append(line)
                    caret = a.caret_line()
                    if caret:
                        out.append(f"         {caret}")
                    for d in a.diagnosis:
                        out.append(f"         진단 {d}")
            skipped = [b for b in r.blocks if b.skipped and not b.stopped]
            if skipped:
                out.append("건너뛴 블록: " + ", ".join(f"{b.index}({b.type})" for b in skipped))
            stopped = [b for b in r.blocks if b.stopped]
            if stopped:
                out.append("멈춘 블록: " + ", ".join(f"{b.index}({b.type})" for b in stopped))
            out.append(f"순서 확인: {_yes_no(r.order_kept)}")
            if r.cover:
                out.append(f"대표사진: {r.cover}")
            out.append(f"임시저장 확인: {'됨' if r.saved else '안 됨'}")
            out.append(f"결과: {r.result}" + (f" ({r.reason})" if r.reason else ""))
            for w in r.warnings:
                out.append(f"!!! 확인 필요: {w}")
            for n in r.notices:
                out.append(f"알림: {n}")
            if r.guard_detail:
                out.append(f"멈춘 이유: {r.guard_detail}")
            if r.reported:
                out.append(f"MyWorld 보고: {r.reported}")
            out.append("")
        return "\n".join(out) + "\n"


def _yes_no(value: bool | None) -> str:
    return "-" if value is None else ("O" if value else "X")


class ReportWriter:
    def __init__(self, reports_dir: Path):
        self.reports_dir = Path(reports_dir)

    def write(self, report: RunReport) -> Path:
        """처음에는 새 파일, 같은 실행에서 다시 부르면 그 파일을 덮어쓴다."""
        if report.path is not None:
            report.path.write_text(report.render(), encoding="utf-8")
            return report.path
        self.reports_dir.mkdir(parents=True, exist_ok=True)
        stamp = report.started_at.strftime("%Y%m%d-%H%M%S")
        path = self.reports_dir / f"{stamp}.txt"
        n = 2
        while path.exists():
            path = self.reports_dir / f"{stamp}-{n}.txt"
            n += 1
        path.write_text(report.render(), encoding="utf-8")
        report.path = path
        return path
