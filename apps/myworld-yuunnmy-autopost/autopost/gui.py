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
from autopost.myworld import ApiError
from autopost.paths import AppPaths
from autopost.report import ReviewReport
from autopost.version import VERSION

STATUS_LABELS = {"CONFIRMED": "확정", "SAVED": "임시저장함"}
RESULT_LABELS = {"SAVED": "임시저장함", "FAILED": "실패"}
WARNING = ("동작하는 동안 마우스·키보드를 건드리지 마세요(클립보드를 덮어씁니다). "
           "발행은 누르지 않고 임시저장만 합니다.")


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
        self.events.put(("result", rr.result, rr.reason, rr.reported))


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
                    command = self.commands.get(timeout=2)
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

    def _poll_login(self) -> None:
        if self.myworld_ok:
            return
        try:
            self.myworld_ok = self.worker.myworld_logged_in()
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
                    self._poll_login()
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

    def _build(self) -> None:
        root = self.root
        root.title(f"오토 포스팅 {VERSION}")
        scale = max(1.0, root.winfo_fpixels("1i") / 96)
        px = lambda n: int(n * scale)
        width = min(px(900), root.winfo_screenwidth() - px(40))
        height = min(px(860), root.winfo_screenheight() - px(80))
        root.geometry(f"{width}x{height}")
        root.minsize(min(px(600), width), min(px(560), height))
        style = ttk.Style(root)
        for name in ("TkDefaultFont", "TkTextFont", "TkHeadingFont", "TkMenuFont"):
            tkfont.nametofont(name).configure(family="Malgun Gothic", size=10)
        style.configure("Title.TLabel", font=("Malgun Gothic", 15, "bold"))
        style.configure("Warn.TLabel", foreground="#9a3412")
        style.configure("New.TLabel", foreground="#1d4ed8")
        style.configure("Treeview", rowheight=px(26))
        style.configure("Primary.TButton", font=("Malgun Gothic", 11, "bold"), padding=(14, 6))

        frame = ttk.Frame(root, padding=10)
        frame.pack(fill="both", expand=True)
        frame.columnconfigure(0, weight=1)
        row = iter(range(100))

        def place(widget, pady=(6, 0), weight=0, sticky="ew"):
            r = next(row)
            widget.grid(row=r, column=0, sticky=sticky, pady=pady)
            frame.rowconfigure(r, weight=weight)

        head = ttk.Frame(frame)
        place(head, pady=0)
        ttk.Label(head, text="오토 포스팅", style="Title.TLabel").pack(side="left")
        ttk.Label(head, text=f"버전 {VERSION}").pack(side="left", padx=(10, 0), pady=(6, 0))
        self.new_version = ttk.Label(head, text="", style="New.TLabel")
        self.new_version.pack(side="right", pady=(6, 0))

        status = ttk.LabelFrame(frame, text="로그인 상태", padding=(8, 4))
        place(status)
        self.myworld_status = ttk.Label(status, text="MyWorld: Chrome을 여는 중…")
        self.myworld_status.pack(side="left")
        self.naver_status = ttk.Label(status, text="네이버: 확인 전")
        self.naver_status.pack(side="left", padx=(24, 0))

        lists = ttk.LabelFrame(frame, text="임시저장할 리뷰 (여럿 고를 수 있음)", padding=8)
        place(lists, weight=1, sticky="nsew")
        bar = ttk.Frame(lists)
        bar.pack(fill="x")
        self.include_saved = tk.BooleanVar(value=False)
        ttk.Checkbutton(bar, text="임시저장한 리뷰도 보기(다시 저장)", variable=self.include_saved,
                        command=self.refresh).pack(side="left")
        self.refresh_button = ttk.Button(bar, text="목록 새로고침", command=self.refresh)
        self.refresh_button.pack(side="right")
        self.tree = ttk.Treeview(lists, columns=("store", "date", "status"), show="headings", height=5,
                                 selectmode="extended")
        for col, text, width in (("store", "가게 이름", 380), ("date", "날짜", 140), ("status", "상태", 120)):
            self.tree.heading(col, text=text)
            self.tree.column(col, width=px(width), anchor="w")
        self.empty_hint = ttk.Label(lists, text="MyWorld에 로그인하면 확정한 리뷰가 여기에 보입니다.")
        self.empty_hint.pack(side="bottom", anchor="w", pady=(4, 0))
        self.tree.pack(fill="both", expand=True, pady=(6, 0))

        actions = ttk.Frame(frame)
        place(actions)
        self.start_button = ttk.Button(actions, text="임시저장 시작", style="Primary.TButton", command=self.start)
        self.start_button.pack(side="left")
        self.test_button = ttk.Button(actions, text="시험 글 넣기", command=self.test)
        self.test_button.pack(side="left", padx=(8, 0))
        ttk.Button(actions, text="보고서 열기", command=self.open_report).pack(side="right")
        warning = ttk.Label(frame, text=WARNING, style="Warn.TLabel", wraplength=px(800))
        place(warning)

        progress = ttk.LabelFrame(frame, text="진행", padding=(8, 4))
        place(progress)
        self.review_text = ttk.Label(progress, text="리뷰 -/-")
        self.review_text.grid(row=0, column=0, sticky="w")
        self.review_bar = ttk.Progressbar(progress, length=px(300), maximum=1)
        self.review_bar.grid(row=0, column=1, sticky="ew", padx=(10, 0))
        self.block_text = ttk.Label(progress, text="블록 -/-")
        self.block_text.grid(row=1, column=0, sticky="w", pady=(4, 0))
        self.block_bar = ttk.Progressbar(progress, length=px(300), maximum=1)
        self.block_bar.grid(row=1, column=1, sticky="ew", padx=(10, 0), pady=(4, 0))
        progress.columnconfigure(1, weight=1)
        self.message = ttk.Label(progress, text="", wraplength=px(800))
        self.message.grid(row=2, column=0, columnspan=2, sticky="w", pady=(6, 0))

        results = ttk.LabelFrame(frame, text="결과 (행을 두 번 누르면 이유 전체를 봅니다)", padding=8)
        place(results, weight=1, sticky="nsew")
        self.results = ttk.Treeview(results, columns=("name", "result", "reason", "reported"), show="headings", height=5)
        for col, text, width in (("name", "리뷰", 220), ("result", "결과", 90), ("reason", "이유", 300),
                                 ("reported", "MyWorld 알림", 150)):
            self.results.heading(col, text=text)
            self.results.column(col, width=px(width), anchor="w")
        self.results.pack(fill="both", expand=True)
        self.results.bind("<Double-1>", self.show_result)

        def rewrap(event):
            wrap = max(px(200), event.width - px(30))
            warning.configure(wraplength=wrap)
            self.message.configure(wraplength=wrap)

        frame.bind("<Configure>", rewrap)
        self.current_name = ""
        self.started = False
        self._set_busy(True)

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
        self.root.after(5000, self.root.destroy)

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
                                        "네이버: 로그인 전 — 임시저장을 시작하면 로그인 창을 엽니다(처음 한 번)")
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
            self.results.insert("", "end", values=(self.current_name, RESULT_LABELS.get(result, result),
                                                   reason or "", reported or ""))
            self.review_bar.configure(value=float(self.review_bar.cget("value")) + 1)
        elif kind == "done":
            self.last_report = event[1]
            self.message.configure(text="끝났습니다. 네이버 글쓰기의 임시저장 글을 확인하고 직접 마무리·발행하세요."
                                   if event[1] else self.message.cget("text"))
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
        self.empty_hint.configure(text="" if items else "임시저장할 확정 리뷰가 없습니다.")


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
    root.mainloop()
    return 0
