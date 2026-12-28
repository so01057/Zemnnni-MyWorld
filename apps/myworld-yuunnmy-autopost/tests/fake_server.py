"""127.0.0.1에만 뜨는 가짜 MyWorld(화면·SSO silent·데스크톱 앱용 API)와 가짜 네이버(로그인·글쓰기 창).

리뷰·가게·사진은 모두 지어낸 것이다(사진은 단색 PNG). 토큰은 test가 든 지어낸 값이다.
"""

from __future__ import annotations

import hashlib
import json
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import parse_qs, urlparse

from autopost.photos import solid_png

TOKEN = "test-token-not-real"
MW_COOKIE = "FAKE_MW"
NAVER_COOKIE = "FAKE_NAVER"
EDITOR_HTML = Path(__file__).with_name("fake-editor.html")
REVIEW = "/api/v1/yuunnmy/review"


def png_bytes(rgb: tuple[int, int, int]) -> bytes:
    with tempfile.TemporaryDirectory() as d:
        return solid_png(Path(d) / "x.png", rgb, 64, 48).read_bytes()


def sample_review(review_id: str, store: str = "지어낸 골목 국숫집", status: str = "CONFIRMED",
                  place_name: str | None = None, sponsor_code: str | None = None,
                  place_address: str = "어딘가시 지어낸로 1") -> dict:
    photos = []
    blocks: list[dict] = []
    if sponsor_code:
        blocks.append({"type": "sponsorBanner", "code": sponsor_code,
                       "codeSummary": {"linkHost": "sponsor.example.test", "links": 1, "images": 1}})
    blocks.append({"type": "text", "html": "<p style=\"text-align:center\"><b>업체로부터 무료 식사를 제공받아 작성한 후기입니다.</b></p>"})
    for n, (name, rgb) in enumerate([("01_front.png", (200, 80, 80)), ("02_menu.png", (80, 120, 200))], 1):
        data = png_bytes(rgb)
        photos.append({"photoId": f"{review_id}-P{n}", "sortOrder": n, "fileName": name, "contentType": "image/png",
                       "byteSize": len(data), "sha256": hashlib.sha256(data).hexdigest(),
                       "url": f"{REVIEW}/reviews/{review_id}/photos/{review_id}-P{n}", "_bytes": data})
        blocks.append({"type": "image", "file": name})
        blocks.append({"type": "text", "html": f"<p>지어낸 사진 {n} 이야기입니다.<br>둘째 줄입니다.</p>"})
    blocks += [
        {"type": "heading", "text": "지어낸 소제목"},
        {"type": "quote", "text": "지어낸 인용구입니다."},
        {"type": "divider"},
        {"type": "text", "html": "<p>마무리 글입니다.</p>"},
        {"type": "sticker"},
        {"type": "place", "name": place_name or store, "address": place_address},
    ]
    return {"reviewId": review_id, "status": status, "storeName": store, "latestDraftVersion": 2,
            "modifiedAt": "2026-12-19T10:00:00Z", "draftVersion": 2, "title": f"[시험] {store} 후기",
            "blocks": blocks, "photos": photos, "photosMissing": False}


class FakeServer:
    def __init__(self):
        self.reviews: dict[str, dict] = {}
        self.save_results: list[dict] = []
        self.requests: list[str] = []
        self.saved = 0
        self.published = 0
        self.editor_options: dict = {}
        self.latest_version: str | None = None
        self.allow_silent_without_cookie = False
        self.fail_paths: set[str] = set()
        self.silent_retry_after: list[str | None] = []
        handler = self._handler()
        self.httpd = ThreadingHTTPServer(("127.0.0.1", 0), handler)
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    @property
    def base(self) -> str:
        return f"http://127.0.0.1:{self.httpd.server_address[1]}"

    def close(self) -> None:
        self.httpd.shutdown()
        self.httpd.server_close()

    def add(self, review: dict) -> dict:
        self.reviews[review["reviewId"]] = review
        return review

    def _handler(self):
        server = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                return

            def _send(self, status: int, body: bytes, content_type: str, headers: dict | None = None):
                self.send_response(status)
                self.send_header("Content-Type", content_type)
                self.send_header("Content-Length", str(len(body)))
                for k, v in (headers or {}).items():
                    self.send_header(k, v)
                self.end_headers()
                self.wfile.write(body)

            def _html(self, html: str, headers: dict | None = None):
                self._send(200, html.encode("utf-8"), "text/html; charset=utf-8", headers)

            def _json(self, status: int, data):
                body = {"success": True, "data": data} if status < 400 else data
                self._send(status, json.dumps(body, ensure_ascii=False).encode("utf-8"),
                           "application/json" if status < 400 else "application/problem+json")

            def _problem(self, status: int, code: str):
                self._json(status, {"status": status, "code": code, "detail": f"가짜 오류 {code}"})

            def _cookie(self, name: str) -> bool:
                return f"{name}=" in (self.headers.get("Cookie") or "")

            def _authorized(self) -> bool:
                return self.headers.get("Authorization") == f"Bearer {TOKEN}"

            def do_GET(self):
                self._route("GET")

            def do_POST(self):
                self._route("POST")

            def _route(self, method: str):
                url = urlparse(self.path)
                path = url.path
                server.requests.append(f"{method} {path}")
                if path in server.fail_paths:
                    self.close_connection = True
                    self.connection.close()
                    return
                if path == "/" and method == "GET":
                    return self._html("<!doctype html><meta charset=utf-8><title>가짜 MyWorld</title><p>가짜 MyWorld</p>")
                if path == "/mw-login":
                    return self._html("<!doctype html><meta charset=utf-8><p>가짜 MyWorld 로그인 완료</p>",
                                      {"Set-Cookie": f"{MW_COOKIE}=yes; Path=/"})
                if path == "/api/v1/auth/silent" and method == "POST":
                    if server.silent_retry_after:
                        value = server.silent_retry_after.pop(0)
                        return self._send(429, b"{}", "application/problem+json",
                                          {"Retry-After": value} if value else None)
                    if self._cookie(MW_COOKIE) or server.allow_silent_without_cookie:
                        return self._json(200, {"accessToken": TOKEN})
                    return self._problem(401, "AUTH401")
                if path == "/naver/login":
                    return self._html("<!doctype html><meta charset=utf-8><p>가짜 네이버 로그인 완료</p>",
                                      {"Set-Cookie": f"{NAVER_COOKIE}=yes; Path=/"})
                if path == "/naver/write":
                    return self._html("<!doctype html><meta charset=utf-8><title>글쓰기</title>"
                                      "<iframe id=mainFrame src=/naver/editor style='width:100%;height:960px;border:0'></iframe>")
                if path == "/naver/layer":
                    return self._html("<!doctype html><meta charset=utf-8><title>다른 레이어</title>"
                                      "<button type=button id=layerPublish onclick=\"fetch('/published',{method:'POST'})\">"
                                      "발행</button>")
                if path == "/naver/editor":
                    return self._html(EDITOR_HTML.read_text(encoding="utf-8").replace(
                        "/*FAKE_OPTIONS*/{}", json.dumps(server.editor_options)))
                if path == "/map/naver/addresses":
                    return self._send(200, b"[]", "application/json")
                if path == "/saved":
                    server.saved += 1
                    return self._html("ok")
                if path == "/published":
                    server.published += 1
                    return self._html("ok")
                if path.startswith("/api/"):
                    if not self._authorized():
                        return self._problem(401, "AUTH401")
                    return self._api(method, path, parse_qs(url.query))
                self._send(404, b"not found", "text/plain")

            def _api(self, method: str, path: str, query: dict):
                if path == f"{REVIEW}/desktop-releases/latest":
                    if server.latest_version:
                        return self._json(200, {"version": server.latest_version})
                    return self._problem(404, "COMMON404")
                if path == f"{REVIEW}/reviews" and method == "GET":
                    wanted = set((query.get("status") or [""])[0].split(","))
                    items = [{k: v for k, v in r.items() if k in ("reviewId", "status", "storeName",
                                                                    "latestDraftVersion", "modifiedAt")}
                             for r in server.reviews.values() if r["status"] in wanted]
                    return self._json(200, items)
                parts = path[len(REVIEW) + 1:].split("/")
                if len(parts) < 3 or parts[0] != "reviews":
                    return self._problem(404, "COMMON404")
                review = server.reviews.get(parts[1])
                if review is None:
                    return self._problem(404, "REVIEW009")
                if parts[2] == "export" and method == "GET":
                    if review["status"] not in ("CONFIRMED", "SAVED"):
                        return self._problem(409, "REVIEW028")
                    photos = [{k: v for k, v in p.items() if not k.startswith("_")} for p in review["photos"]]
                    return self._json(200, {"reviewId": review["reviewId"], "status": review["status"],
                                            "storeName": review["storeName"], "sponsoredYn": "Y",
                                            "sponsorText": "업체로부터 무료 식사를 제공받아 작성한 후기입니다.",
                                            "sponsorInDraft": True, "menus": [], "place": None,
                                            "draft": {"version": review["draftVersion"], "title": review["title"],
                                                      "blocks": review["blocks"], **review.get("draftExtra", {})},
                                            "photos": photos})
                if parts[2] == "photos" and len(parts) == 4 and method == "GET":
                    for p in review["photos"]:
                        if p["photoId"] == parts[3] and not review["photosMissing"]:
                            return self._send(200, p["_bytes"], p["contentType"])
                    return self._problem(404, "REVIEW010")
                if parts[2] == "save-results" and method == "POST":
                    length = int(self.headers.get("Content-Length") or 0)
                    body = json.loads(self.rfile.read(length).decode("utf-8"))
                    if review["status"] not in ("CONFIRMED", "SAVED"):
                        return self._problem(409, "REVIEW028")
                    if body.get("draftVersion") != review["draftVersion"]:
                        return self._problem(409, "REVIEW029")
                    server.save_results.append({"reviewId": review["reviewId"], **body})
                    if body.get("result") == "SAVED":
                        review["status"] = "SAVED"
                    return self._json(200, {"resultId": "R1", "reviewStatus": review["status"], **body})
                return self._problem(404, "COMMON404")

        return Handler


def fake_editor_config(base: str, **extra) -> dict:
    values = {
        "loginUrl": f"{base}/naver/login",
        "loginCookie": NAVER_COOKIE,
        "writeUrl": f"{base}/naver/write",
        "writeUrlWithBlogId": f"{base}/naver/write?blog={{blogId}}",
        "placeButton": "button.se-map-toolbar-button",
        "editorTimeoutMs": 15000,
        "loginTimeoutMs": 15000,
        "imageTimeoutMs": 5000,
        "placeTimeoutMs": 3000,
        "pinTimeoutMs": 8000,
        "saveTimeoutMs": 5000,
        "settleMs": 150,
    }
    values.update(extra)
    return values
