"""오토 포스팅 화면(tkinter). 브라우저 일은 작업 스레드 하나가 하고, 화면은 큐로 알림을 받는다."""

from __future__ import annotations

import os
import queue
import threading
import tkinter as tk
import tkinter.font as tkfont
from pathlib import Path
from tkinter import messagebox, simpledialog, ttk

from autopost.flow import Job, Progress
from autopost.monitors import selected_area
from autopost.myworld import ApiError
from autopost.paths import AppPaths
from autopost.report import ReviewReport
from autopost.version import VERSION

STATUS_LABELS = {"CONFIRMED": "확정", "SAVED": "임시저장함"}
RESULT_LABELS = {"SAVED": "임시저장함", "SAVED_CHECK": "임시저장함(확인 필요)", "FAILED": "실패"}
WARNING = ("동작하는 동안 마우스·키보드를 건드리지 마세요(클립보드를 덮어씁니다). "
           "발행은 누르지 않고 임시저장만 합니다.")


WINDOW_SIZE = (900, 860)
CLOSE_FALLBACK_MS = 25_000  # 작업 스레드가 quit을 받고(최대 1초) Chrome 정상 종료를 기다리는 시간(browser.CLOSE_WAIT_S)보다 길게
WINDOW_MIN = (600, 560)
WINDOW_FRAME = (16, 40)


def work_area(root: tk.Misc, monitor: str | None = None) -> tuple[int, int, int, int]:
    """작업 표시줄을 뺀 화면 영역 (x, y, 폭, 높이). monitor를 주면 그 모니터, 없으면 주 모니터.
    Windows가 아니거나 못 읽으면 화면 전체."""
    chosen = selected_area(monitor)
    if chosen:
        return chosen
    if os.name == "nt":
        try:
            import ctypes
            from ctypes import wintypes

            rect = wintypes.RECT()
            if ctypes.windll.user32.SystemParametersInfoW(0x30, 0, ctypes.byref(rect), 0):
                return rect.left, rect.top, rect.right - rect.left, rect.bottom - rect.top
        except (AttributeError, OSError):
            pass
    return 0, 0, root.winfo_screenwidth(), root.winfo_screenheight()


def window_geometry(area: tuple[int, int, int, int], scale: float) -> tuple[int, int, int, int, int, int]:
    """창 안쪽 크기·위치와 최소 크기. 제목 줄과 테두리(WINDOW_FRAME)까지 작업 영역 안에 들어가게 한다."""
    ax, ay, aw, ah = area
    fw, fh = (int(n * scale) for n in WINDOW_FRAME)
    width = max(1, min(int(WINDOW_SIZE[0] * scale), aw - fw))
    height = max(1, min(int(WINDOW_SIZE[1] * scale), ah - fh))
    x = ax + max(0, (aw - width - fw) // 2)
    y = ay + max(0, (ah - height - fh) // 2)
    return width, height, x, y, min(int(WINDOW_MIN[0] * scale), width), min(int(WINDOW_MIN[1] * scale), height)


def flow_rows(widths: list[int], avail: int, gap: int) -> list[list[int]]:
    """폭 목록을 왼쪽부터 늘어놓아 줄마다 들어갈 번호를 나눈다. 한 줄에 하나는 꼭 들어간다."""
    rows: list[list[int]] = []
    used = 0
    for i, w in enumerate(widths):
        if rows and rows[-1] and used + gap + w <= avail:
            rows[-1].append(i)
            used += gap + w
        else:
            rows.append([i])
            used = w
    return rows


def fit_columns(widths: list[int], mins: list[int], avail: int) -> list[int]:
    """표 칸 폭을 avail에 꼭 맞춘다(가로로 잘리는 칸이 없게). 칸마다 최소 폭을 먼저 주고 남는 폭을
    (기본 폭 - 최소 폭) 비율로 나눈다. avail이 최소 폭 합보다 작으면 최소 폭 비율로 줄인다."""
    floor = sum(mins)
    if avail < floor:
        out = [max(1, m * avail // floor) for m in mins]
    else:
        spare = [max(0, w - m) for w, m in zip(widths, mins)]
        share = sum(spare) or 1
        out = [m + (avail - floor) * s // share for m, s in zip(mins, spare)]
    out[-1] = max(1, avail - sum(out[:-1]))
    return out


class Flow(ttk.Frame):
    """자식을 왼쪽부터 늘어놓고 폭이 모자라면 다음 줄로 넘긴다. wrap=True인 글은 폭에 맞춰 줄바꿈한다."""

    def __init__(self, master, gap: int = 8, **kw):
        super().__init__(master, **kw)
        self.gap = gap
        self.items: list[tuple[tk.Widget, bool]] = []
        self.rows: list[list[int]] | None = None
        self.bind("<Configure>", lambda e: self.relayout(e.width))

    def add(self, widget, wrap: bool = False):
        self.items.append((widget, wrap))
        self.relayout()
        return widget

    def relayout(self, width: int | None = None) -> None:
        avail = width or self.winfo_width()
        if avail <= 1:
            avail = 10 ** 6
        for widget, wrap in self.items:
            if wrap:
                widget.configure(wraplength=avail)
        rows = flow_rows([w.winfo_reqwidth() for w, _ in self.items], avail, self.gap)
        if rows == self.rows:
            return
        self.rows = rows
        for widget, _ in self.items:
            widget.grid_forget()
        for r, line in enumerate(rows):
            for c, i in enumerate(line):
                self.items[i][0].grid(row=r, column=c, sticky="w", padx=(0 if c == 0 else self.gap, 0),
                                      pady=(0 if r == 0 else 4, 0))


def _table(master, columns, px, **kw) -> tuple[ttk.Frame, ttk.Treeview]:
    """세로 스크롤 막대가 붙은 표. columns는 (이름, 머리 글, 기본 폭, 최소 폭). 칸 폭은 표 폭에 맞춰 바뀐다."""
    box = ttk.Frame(master)
    tree = ttk.Treeview(box, columns=[c[0] for c in columns], show="headings", **kw)
    widths = [px(c[2]) for c in columns]
    mins = [px(c[3]) for c in columns]
    for (col, text, *_), width in zip(columns, widths):
        tree.heading(col, text=text)
        tree.column(col, width=width, minwidth=px(40), stretch=False, anchor="w")
    scroll = ttk.Scrollbar(box, orient="vertical", command=tree.yview)
    tree.configure(yscrollcommand=scroll.set)
    tree.grid(row=0, column=0, sticky="nsew")
    scroll.grid(row=0, column=1, sticky="ns")
    box.columnconfigure(0, weight=1)
    box.rowconfigure(0, weight=1)

    def fit(event):
        for (col, *_), width in zip(columns, fit_columns(widths, mins, max(len(columns), event.width - 4))):
            tree.column(col, width=width)

    tree.bind("<Configure>", fit)
    return box, tree


class QueueProgress(Progress):
    def __init__(self, events: queue.Queue):
        self.events = events

    def message(self, text: str) -> None:
        self.events.put(("message", text))

    def review(self, index: int, total: int, label: str) -> None:
        self.events.put(("review", index, total, label))

    def block(self, index: int, total: int) -> None:
        self.events.put(("block", index, total))

    def result(self, rr: ReviewReport) -> None:
        result = "SAVED_CHECK" if rr.result == "SAVED" and rr.warnings else rr.result
        self.events.put(("result", result, rr.shown_reason(), rr.reported))


class BrowserThread(threading.Thread):
    """Playwright를 만든 스레드. 명령을 차례로 처리하고, 쉬는 동안 MyWorld 로그인을 확인한다."""

    def __init__(self, options, paths: AppPaths, events: queue.Queue, answers: queue.Queue, worker_factory=None):
        super().__init__(daemon=True)
        self.options = options
        self.paths = paths
        self.events = events
        self.answers = answers
        self.commands: queue.Queue = queue.Queue()
        self.worker_factory = worker_factory
        self.worker = None
        self.myworld_ok = False

    def ask_blog_id(self) -> str | None:
        self.events.put(("ask_blog_id",))
        return self.answers.get()

    def run(self) -> None:
        from autopost.worker import Worker

        factory = self.worker_factory or Worker
        try:
            self.worker = factory(self.options, self.paths, QueueProgress(self.events), self.ask_blog_id)
            self.worker.start()
        except Exception as e:
            self.events.put(("fatal", f"Chrome을 열지 못했습니다: {e.__class__.__name__}. Chrome이 설치되어 있는지 확인하세요."))
            return
        self.events.put(("naver", self.worker.naver_logged_in()))
        try:
            while True:
                try:
                    command = self.commands.get(timeout=1)
                except queue.Empty:
                    command = None
                if command is None:
                    self._poll_login()
                    continue
                if command[0] == "quit":
                    break
                self._handle(command)
        finally:
            try:
                self.worker.close()
            finally:
                self.events.put(("closed",))

    def kill_browser(self) -> None:
        """작업 스레드가 아직 일하는 중에 창을 닫았을 때 화면 스레드에서 부른다. 앱이 띄운 Chrome만 끝낸다."""
        worker = self.worker
        if worker is not None:
            worker.session.kill()

    def _poll_login(self, eager: bool = False) -> None:
        """로그인 전이면 확인한다. 1초마다 불려도 실제 요청 간격은 worker가 정하고, eager면 지금 한 번 확인한다."""
        if self.myworld_ok:
            return
        try:
            self.myworld_ok = self.worker.myworld_logged_in(eager)
        except Exception:
            self.myworld_ok = False
        if self.myworld_ok:
            self.events.put(("myworld", True))
            newer = self.worker.newer_version()
            if newer:
                self.events.put(("new_version", newer))
            self._load(False)

    def _load(self, include_saved: bool) -> None:
        try:
            self.events.put(("reviews", self.worker.list_reviews(include_saved)))
        except ApiError as e:
            self.events.put(("message", f"리뷰 목록을 받지 못했습니다: {e.short()}"))
            if e.status == 401:
                self.myworld_ok = False
                self.events.put(("myworld", False))

    def _handle(self, command) -> None:
        kind = command[0]
        try:
            if kind == "refresh":
                if self.myworld_ok:
                    self._load(command[1])
                else:
                    self._poll_login(eager=True)
            elif kind == "check_login":
                self._poll_login(eager=True)
            elif kind == "run":
                report = self.worker.run(command[1])
                self.events.put(("done", str(report.path)))
            elif kind == "test":
                report = self.worker.run_test()
                self.events.put(("done", str(report.path)))
        except Exception as e:
            self.events.put(("message", f"멈췄습니다: {e.__class__.__name__}"))
            self.events.put(("done", None))
        finally:
            if kind in ("run", "test"):
                self.events.put(("naver", self.worker.naver_logged_in()))
                if kind == "run" and self.myworld_ok:
                    self._load(command[2])


class App:
    def __init__(self, root: tk.Tk, options, paths: AppPaths, worker_factory=None):
        self.root = root
        self.options = options
        self.paths = paths
        self.events: queue.Queue = queue.Queue()
        self.answers: queue.Queue = queue.Queue()
        self.busy = False
        self.reviews: dict[str, dict] = {}
        self.last_report: str | None = None
        self.thread = BrowserThread(options, paths, self.events, self.answers, worker_factory)
        self._build()
        self.root.protocol("WM_DELETE_WINDOW", self.close)
        self.away = False
        self.root.bind("<FocusOut>", lambda _e: self.root.after_idle(self._note_away), add="+")
        self.root.bind("<FocusIn>", lambda _e: self._came_back(), add="+")

    def _build(self) -> None:
        root = self.root
        root.title(f"오토 포스팅 {VERSION}")
        scale = max(1.0, root.winfo_fpixels("1i") / 96)
        px = lambda n: int(n * scale)
        width, height, x, y, min_width, min_height = window_geometry(work_area(root, self.options.monitor), scale)
        root.geometry(f"{width}x{height}+{x}+{y}")
        root.minsize(min_width, min_height)
        style = ttk.Style(root)
        for name in ("TkDefaultFont", "TkTextFont", "TkHeadingFont", "TkMenuFont"):
            tkfont.nametofont(name).configure(family="Malgun Gothic", size=10)
        style.configure("Title.TLabel", font=("Malgun Gothic", 13, "bold"))
        style.configure("Warn.TLabel", foreground="#9a3412")
        style.configure("New.TLabel", foreground="#1d4ed8")
        style.configure("Treeview", rowheight=px(24))
        style.configure("Primary.TButton", font=("Malgun Gothic", 11, "bold"), padding=(12, 4))

        frame = ttk.Frame(root, padding=(10, 6, 10, 10))
        frame.pack(fill="both", expand=True)
        frame.columnconfigure(0, weight=1)
        row = iter(range(100))

        def place(widget, pady=(6, 0), weight=0, sticky="ew"):
            r = next(row)
            widget.grid(row=r, column=0, sticky=sticky, pady=pady)
            frame.rowconfigure(r, weight=weight)

        head = Flow(frame, gap=px(10))
        place(head, pady=0)
        head.add(ttk.Label(head, text="오토 포스팅", style="Title.TLabel"))
        head.add(ttk.Label(head, text=f"버전 {VERSION}"))
        self.new_version = head.add(ttk.Label(head, text="", style="New.TLabel"), wrap=True)
        self.head = head

        status = Flow(frame, gap=px(24))
        place(status, pady=(2, 0))
        self.myworld_status = status.add(ttk.Label(status, text="MyWorld: Chrome을 여는 중…"), wrap=True)
        self.naver_status = status.add(ttk.Label(status, text="네이버: 확인 전"), wrap=True)
        self.status = status

        lists = ttk.LabelFrame(frame, text="임시저장할 리뷰 (여럿 고를 수 있음)", padding=(8, 4, 8, 8))
        place(lists, weight=1, sticky="nsew")
        bar = Flow(lists, gap=px(12))
        bar.pack(fill="x")
        self.include_saved = tk.BooleanVar(value=False)
        bar.add(ttk.Checkbutton(bar, text="임시저장한 리뷰도 보기(다시 저장)", variable=self.include_saved,
                                command=self.refresh))
        self.refresh_button = bar.add(ttk.Button(bar, text="목록 새로고침", command=self.refresh))
        self.empty_hint = ttk.Label(lists, text="MyWorld에 로그인하면 확정한 리뷰가 여기에 보입니다.")
        self.empty_hint.pack(side="bottom", anchor="w", pady=(4, 0))
        self.tree_box, self.tree = _table(lists, (("store", "가게 이름", 380, 120), ("date", "날짜", 140, 90),
                                                  ("status", "상태", 120, 80)), px, height=2,
                                          selectmode="extended")
        self.tree_box.pack(fill="both", expand=True, pady=(4, 0))

        actions = Flow(frame, gap=px(8))
        place(actions)
        self.start_button = actions.add(ttk.Button(actions, text="임시저장 시작", style="Primary.TButton",
                                                   command=self.start))
        self.test_button = actions.add(ttk.Button(actions, text="시험 글 넣기", command=self.test))
        actions.add(ttk.Button(actions, text="보고서 열기", command=self.open_report))
        warning = ttk.Label(frame, text=WARNING, style="Warn.TLabel", wraplength=px(800))
        place(warning, pady=(4, 0))

        progress = ttk.LabelFrame(frame, text="진행", padding=(8, 2, 8, 4))
        place(progress)
        self.review_text = ttk.Label(progress, text="리뷰 -/-")
        self.review_text.grid(row=0, column=0, sticky="w")
        self.review_bar = ttk.Progressbar(progress, length=px(120), maximum=1)
        self.review_bar.grid(row=0, column=1, sticky="ew", padx=(10, 0))
        self.block_text = ttk.Label(progress, text="블록 -/-")
        self.block_text.grid(row=1, column=0, sticky="w", pady=(2, 0))
        self.block_bar = ttk.Progressbar(progress, length=px(120), maximum=1)
        self.block_bar.grid(row=1, column=1, sticky="ew", padx=(10, 0), pady=(2, 0))
        progress.columnconfigure(1, weight=1)
        self.message = ttk.Label(progress, text="", wraplength=px(800))
        self.message.grid(row=2, column=0, columnspan=2, sticky="w", pady=(2, 0))

        results = ttk.LabelFrame(frame, text="결과 (행을 두 번 누르면 이유 전체를 봅니다)", padding=(8, 4, 8, 8))
        place(results, weight=3, sticky="nsew")
        box, self.results = _table(results, (("name", "리뷰", 220, 120), ("result", "결과", 90, 80),
                                             ("reason", "이유", 300, 100), ("reported", "MyWorld 알림", 150, 110)),
                                   px, height=3)
        box.pack(fill="both", expand=True)
        self.results.bind("<Double-1>", self.show_result)
        self.results.tag_configure("check", background="#fff3b0", foreground="#5c3d00")

        def rewrap(event):
            wrap = max(px(200), event.width - px(30))
            warning.configure(wraplength=wrap)
            self.message.configure(wraplength=wrap)

        frame.bind("<Configure>", rewrap, add="+")
        self.current_name = ""
        self.need_check = False
        self.started = False
        self._set_busy(True)

    def _note_away(self) -> None:
        """창 안에서 칸을 옮긴 것이 아니라 다른 창(Chrome 로그인 탭)으로 갔는지. 앱에 포커스가 없으면 간 것이다."""
        if not str(self.root.tk.call("focus")):
            self.away = True

    def _came_back(self) -> None:
        """다른 창에 갔다 돌아왔는데 아직 로그인 전이면 다음 차례를 기다리지 않고 바로 한 번 확인한다."""
        if self.away and not self.thread.myworld_ok:
            self.thread.commands.put(("check_login",))
        self.away = False

    def start_thread(self) -> None:
        self.thread.start()
        self.root.after(100, self._drain)

    def _set_busy(self, busy: bool) -> None:
        self.busy = busy
        state = "disabled" if busy else "normal"
        for button in (self.start_button, self.test_button, self.refresh_button):
            button.configure(state=state)

    def refresh(self) -> None:
        if not self.busy:
            self.thread.commands.put(("refresh", self.include_saved.get()))

    def start(self) -> None:
        selected = [self.reviews[i] for i in self.tree.selection() if i in self.reviews]
        if not selected:
            messagebox.showinfo("오토 포스팅", "임시저장할 리뷰를 목록에서 고르세요.")
            return
        if not messagebox.askokcancel("오토 포스팅", f"리뷰 {len(selected)}개를 네이버에 임시저장합니다.\n\n{WARNING}"):
            return
        jobs = [Job(review_id=r["reviewId"], display=str(r.get("storeName") or r["reviewId"]),
                    version_hint=r.get("latestDraftVersion")) for r in selected]
        self._begin()
        self.thread.commands.put(("run", jobs, self.include_saved.get()))

    def test(self) -> None:
        if not messagebox.askokcancel("오토 포스팅", "지어낸 시험 글을 네이버에 임시저장합니다(MyWorld에는 알리지 않음).\n\n" + WARNING):
            return
        self._begin()
        self.thread.commands.put(("test",))

    def _begin(self) -> None:
        self._set_busy(True)
        self.need_check = False
        for item in self.results.get_children():
            self.results.delete(item)
        self.review_bar.configure(value=0)
        self.block_bar.configure(value=0)

    def show_result(self, _event=None) -> None:
        item = self.results.focus()
        if not item:
            return
        name, result, reason, reported = (list(self.results.item(item, "values")) + [""] * 4)[:4]
        lines = [f"리뷰: {name}", f"결과: {result}", f"MyWorld 알림: {reported}"]
        if reason:
            lines.append(f"이유: {reason}")
        lines.append("")
        lines.append("블록별 결과는 \"보고서 열기\"에서 봅니다.")
        messagebox.showinfo("결과 자세히", "\n".join(lines))

    def open_report(self) -> None:
        """이번 실행의 보고서, 없으면 보고서 폴더를 연다."""
        if self.last_report and Path(self.last_report).is_file():
            os.startfile(self.last_report)
            return
        folder = Path(self.options.reports_dir)
        folder.mkdir(parents=True, exist_ok=True)
        os.startfile(str(folder))

    def close(self) -> None:
        if self.busy and self.thread.is_alive() and not messagebox.askokcancel(
                "오토 포스팅", "아직 하는 중입니다. 닫으면 Chrome도 닫힙니다. 닫을까요?"):
            return
        self.thread.commands.put(("quit",))
        self.message.configure(text="Chrome을 닫는 중입니다…")
        self.root.after(CLOSE_FALLBACK_MS, self.root.destroy)

    def _drain(self) -> None:
        try:
            while True:
                self._on_event(self.events.get_nowait())
        except queue.Empty:
            pass
        self.root.after(100, self._drain)

    def _on_event(self, event) -> None:
        kind = event[0]
        if kind == "myworld":
            self.myworld_status.configure(text="MyWorld: 로그인됨" if event[1] else
                                          "MyWorld: 로그인 필요 — 열린 Chrome의 MyWorld 탭에서 로그인하세요")
        elif kind == "naver":
            self.naver_status.configure(text="네이버: 로그인됨" if event[1] else
                                        "네이버: 로그인 전 — 임시저장을 시작하면 로그인 창을 엽니다(처음 한 번). "
                                        "'로그인 상태 유지'를 켜면 다음에도 이어집니다")
            if not self.started:
                self.started = True
                if not self.thread.myworld_ok:
                    self.myworld_status.configure(text="MyWorld: 로그인 필요 — 열린 Chrome의 MyWorld 탭에서 로그인하세요")
                self._set_busy(False)
        elif kind == "new_version":
            self.new_version.configure(text=f"새 버전 {event[1]}이 있습니다. yuunnmy 화면에서 내려받으세요.")
        elif kind == "reviews":
            self._show_reviews(event[1])
            self._set_busy(False)
        elif kind == "message":
            self.message.configure(text=event[1])
        elif kind == "review":
            _, index, total, name = event
            self.current_name = name
            self.review_text.configure(text=f"리뷰 {index}/{total}: {name}")
            self.review_bar.configure(maximum=total, value=index - 1)
            self.block_text.configure(text="블록 -/-")
            self.block_bar.configure(value=0)
        elif kind == "block":
            _, index, total = event
            self.block_text.configure(text=f"블록 {index}/{total}")
            self.block_bar.configure(maximum=total, value=index)
        elif kind == "result":
            _, result, reason, reported = event
            check = result == "SAVED_CHECK"
            self.results.insert("", "end", values=(self.current_name, RESULT_LABELS.get(result, result),
                                                   reason or "", reported or ""), tags=("check",) if check else ())
            if check:
                self.need_check = True
            self.review_bar.configure(value=float(self.review_bar.cget("value")) + 1)
        elif kind == "done":
            self.last_report = event[1]
            done = "끝났습니다. 네이버 글쓰기의 임시저장 글을 확인하고 직접 마무리·발행하세요."
            if self.need_check:
                done = "끝났습니다. 결과의 노란 줄(확인 필요)을 보고 네이버에서 직접 고쳐 주세요. " + done[len("끝났습니다. "):]
            self.message.configure(text=done if event[1] else self.message.cget("text"))
            self._set_busy(False)
        elif kind == "ask_blog_id":
            answer = simpledialog.askstring(
                "블로그 아이디", "글쓰기 창을 바로 열지 못했습니다.\n블로그 아이디를 적어 주세요(이번 실행에서만 쓰고 저장하지 않음).",
                parent=self.root)
            self.answers.put(answer)
        elif kind == "fatal":
            self.myworld_status.configure(text=event[1])
            messagebox.showerror("오토 포스팅", event[1])
        elif kind == "closed":
            self.root.destroy()
        if kind in ("myworld", "naver", "new_version", "fatal"):
            self.head.relayout()
            self.status.relayout()

    def _show_reviews(self, items: list[dict]) -> None:
        for item in self.tree.get_children():
            self.tree.delete(item)
        self.reviews = {}
        for r in items:
            rid = str(r.get("reviewId"))
            self.reviews[rid] = r
            date = str(r.get("modifiedAt") or "")[:10]
            self.tree.insert("", "end", iid=rid, values=(r.get("storeName") or "", date,
                                                         STATUS_LABELS.get(r.get("status"), r.get("status"))))
        if items:
            self.empty_hint.pack_forget()
        else:
            self.empty_hint.configure(text="임시저장할 확정 리뷰가 없습니다.")
            self.empty_hint.pack(side="bottom", anchor="w", pady=(4, 0), before=self.tree_box)


def _enable_dpi_awareness() -> None:
    """Windows 125~150% 배율에서 창이 비트맵으로 늘어나 한글이 흐려지지 않게 한다. 안 되면 그대로 둔다."""
    if os.name != "nt":
        return
    try:
        import ctypes

        ctypes.windll.shcore.SetProcessDpiAwareness(1)
    except (AttributeError, OSError):
        return


def run_gui(options, paths: AppPaths, worker_factory=None) -> int:
    _enable_dpi_awareness()
    root = tk.Tk()
    app = App(root, options, paths, worker_factory)
    app.start_thread()
    try:
        root.mainloop()
    finally:
        if app.thread.is_alive():
            app.thread.kill_browser()
    return 0
