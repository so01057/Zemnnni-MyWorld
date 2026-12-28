"""MyWorld yuunnmy 데스크톱 앱용 API(docs/reference/services/yuunnmy.md "데스크톱 앱용 API").

앱은 전용 Chrome 프로필로 MyWorld 화면에 사람이 로그인한 상태를 쓴다. 그 페이지 안에서 웹앱처럼
`POST /api/v1/auth/silent`(SSO 쿠키)로 access token을 받아 메모리에만 두고, API도 그 페이지 안에서 fetch로 부른다.
토큰·쿠키 값은 파일·로그·보고서에 남기지 않는다.
"""

from __future__ import annotations

import base64
import json
import time
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass
from typing import Any, Callable, Protocol

DEFAULT_BASE_URL = "https://yuunnmy.zemnnni.com"
DEFAULT_API_URL = "https://api.zemnnni.com"
REVIEW = "/api/v1/yuunnmy/review"
SILENT = "/api/v1/auth/silent"
LATEST_RELEASE = f"{REVIEW}/desktop-releases/latest"
REST_S = 30.0
REST_MAX_S = 300.0


def api_url_for(base_url: str) -> str:
    """운영 화면이면 운영 게이트웨이, 아니면(가짜 서버) 같은 주소."""
    if base_url.rstrip("/") == DEFAULT_BASE_URL:
        return DEFAULT_API_URL
    return base_url.rstrip("/")


class ApiError(Exception):
    def __init__(self, status: int, code: str | None, message: str):
        super().__init__(message)
        self.status = status
        self.code = code

    def short(self) -> str:
        """MyWorld에 FAILED로 보낼 짧은 이유."""
        if self.status == 0:
            return "MyWorld에 연결하지 못함"
        return f"MyWorld 오류 {self.code or self.status}"


@dataclass
class Response:
    status: int
    content_type: str
    body: bytes
    retry_after: str | None = None

    def json(self) -> Any:
        if not self.body:
            return None
        return json.loads(self.body.decode("utf-8"))


class Transport(Protocol):
    def request(self, method: str, url: str, token: str | None, body: str | None) -> Response: ...


PAGE_FETCH_JS = """
async ({url, method, token, body}) => {
  const headers = {};
  if (token) headers['Authorization'] = 'Bearer ' + token;
  if (body !== null) headers['Content-Type'] = 'application/json';
  const res = await fetch(url, {method, headers, body: body === null ? undefined : body, credentials: 'include'});
  const buf = new Uint8Array(await res.arrayBuffer());
  let bin = '';
  for (let i = 0; i < buf.length; i += 0x8000) bin += String.fromCharCode.apply(null, buf.subarray(i, i + 0x8000));
  return {status: res.status, contentType: res.headers.get('Content-Type') || '',
          retryAfter: res.headers.get('Retry-After'), body: btoa(bin)};
}
"""


class PageTransport:
    """MyWorld 화면을 연 탭 안에서 fetch한다(웹앱과 같은 출처·쿠키·CORS).

    page는 탭이나 탭을 돌려주는 함수다. 네이버 로그인으로 Chrome을 다시 띄우면 탭이 바뀌므로 부를 때마다 새로 받는다.
    """

    def __init__(self, page):
        self._page = page

    @property
    def page(self):
        return self._page() if callable(self._page) else self._page

    def request(self, method: str, url: str, token: str | None, body: str | None) -> Response:
        from playwright.sync_api import Error as PlaywrightError

        try:
            raw = self.page.evaluate(PAGE_FETCH_JS, {"url": url, "method": method, "token": token, "body": body})
        except PlaywrightError as e:
            raise ApiError(0, None, "MyWorld에 연결하지 못했습니다.") from e
        return Response(int(raw["status"]), str(raw["contentType"]), base64.b64decode(raw["body"]),
                        raw.get("retryAfter"))


class UrlTransport:
    """브라우저 없이 부른다(테스트용, 쿠키 없음)."""

    def __init__(self, timeout: float = 60):
        self.timeout = timeout

    def request(self, method: str, url: str, token: str | None, body: str | None) -> Response:
        req = urllib.request.Request(url, method=method, data=None if body is None else body.encode("utf-8"))
        if token:
            req.add_header("Authorization", "Bearer " + token)
        if body is not None:
            req.add_header("Content-Type", "application/json")
        try:
            with urllib.request.urlopen(req, timeout=self.timeout) as res:
                return Response(res.status, res.headers.get("Content-Type", ""), res.read())
        except urllib.error.HTTPError as e:
            return Response(e.code, e.headers.get("Content-Type", ""), e.read(), e.headers.get("Retry-After"))
        except (urllib.error.URLError, OSError) as e:
            raise ApiError(0, None, "MyWorld에 연결하지 못했습니다.") from e


def retry_after_s(value: str | None) -> float:
    """429의 Retry-After(초). 없거나 초가 아니면 REST_S이고, 길어도 REST_MAX_S까지만 따른다."""
    text = (value or "").strip()
    return min(float(text), REST_MAX_S) if text.isascii() and text.isdigit() else REST_S


class LoginPacer:
    """로그인을 기다리는 동안 silent를 부를 때를 정한다. 처음 SLOW_AFTER_S 동안 FAST_S마다, 그 뒤 SLOW_S마다 부르고,
    429를 받으면 서버가 말한 만큼 쉰다. 사람이 앱으로 돌아오면(hurry) 앞 확인에서 FAST_S가 지난 때로 당긴다. 쉬는 동안에는
    당기지 않는다."""

    FAST_S, SLOW_S, SLOW_AFTER_S = 5.0, 15.0, 120.0

    def __init__(self, clock: Callable[[], float] = time.monotonic):
        self.clock = clock
        self.reset()

    def reset(self) -> None:
        self._since: float | None = None
        self._next = self._last = self._rest_until = float("-inf")

    def due(self) -> bool:
        return self.clock() >= self._next

    def hurry(self) -> None:
        self._next = min(self._next, max(self._rest_until, self._last + self.FAST_S))

    def failed(self, rest_s: float = 0) -> None:
        now = self._last = self.clock()
        if self._since is None:
            self._since = now
        interval = self.FAST_S if now - self._since < self.SLOW_AFTER_S else self.SLOW_S
        self._rest_until = now + rest_s if rest_s else float("-inf")
        self._next = now + max(interval, rest_s)


class MyWorldApi:
    def __init__(self, transport: Transport, api_url: str, token: str | None = None,
                 pacer: LoginPacer | None = None):
        self.pacer = pacer or LoginPacer()
        self.transport = transport
        self.api_url = api_url.rstrip("/")
        self._token = token

    @property
    def logged_in(self) -> bool:
        return bool(self._token)

    def check_login(self, eager: bool = False) -> bool:
        """로그인됐는지. 아직이면 부를 때가 됐을 때만 silent를 부른다. eager면 앞 확인에서 5초만 지났으면 부른다(429로 쉬는 때는 빼고)."""
        if self.logged_in:
            return True
        if eager:
            self.pacer.hurry()
        return self.pacer.due() and self.refresh_login()

    def refresh_login(self) -> bool:
        """SSO 쿠키로 access token을 다시 받는다. 토큰은 이 객체 메모리에만 둔다."""
        try:
            res = self.transport.request("POST", self.api_url + SILENT, None, None)
        except ApiError:
            self.pacer.failed()
            return False
        token = None
        if res.status == 200:
            try:
                data = res.json() or {}
                token = (data.get("data") or {}).get("accessToken")
            except (ValueError, AttributeError):
                token = None
        self._token = token or None
        if self._token is None:
            self.pacer.failed(retry_after_s(res.retry_after) if res.status == 429 else 0)
            return False
        self.pacer.reset()
        return True

    def _call(self, method: str, path: str, body: Any = None, *, retry: bool = True) -> Response:
        url = path if path.startswith("http") else self.api_url + path
        payload = None if body is None else json.dumps(body, ensure_ascii=False)
        res = self.transport.request(method, url, self._token, payload)
        if res.status == 401 and retry and self.refresh_login():
            return self._call(method, path, body, retry=False)
        return res

    def _data(self, res: Response) -> Any:
        if 200 <= res.status < 300:
            body = res.json()
            return body.get("data") if isinstance(body, dict) and "data" in body else body
        raise self._error(res)

    @staticmethod
    def _error(res: Response) -> ApiError:
        code, detail = None, None
        try:
            body = res.json()
            if isinstance(body, dict):
                code, detail = body.get("code"), body.get("detail")
        except (ValueError, UnicodeDecodeError):
            pass
        return ApiError(res.status, code, detail or f"MyWorld 요청이 실패했습니다. ({res.status})")

    def list_reviews(self, include_saved: bool) -> list[dict]:
        status = "CONFIRMED,SAVED" if include_saved else "CONFIRMED"
        data = self._data(self._call("GET", f"{REVIEW}/reviews?status={urllib.parse.quote(status, safe=',')}"))
        return list(data or [])

    def export(self, review_id: str) -> dict:
        return self._data(self._call("GET", f"{REVIEW}/reviews/{urllib.parse.quote(review_id, safe='')}/export"))

    def photo_bytes(self, url: str) -> bytes:
        res = self._call("GET", url)
        if res.status != 200:
            raise self._error(res)
        return res.body

    def save_result(self, review_id: str, draft_version: int, result: str, error: str | None, app_version: str) -> dict:
        body: dict[str, Any] = {"draftVersion": draft_version, "result": result, "appVersion": app_version}
        if result == "FAILED" and error:
            body["error"] = error[:500]
        path = f"{REVIEW}/reviews/{urllib.parse.quote(review_id, safe='')}/save-results"
        return self._data(self._call("POST", path, body))

    def latest_release(self) -> str | None:
        """새 버전 알림(T-40ad). 없거나(404) 오류면 None."""
        try:
            res = self._call("GET", LATEST_RELEASE)
        except ApiError:
            return None
        if res.status != 200:
            return None
        try:
            data = self._data(res)
        except (ApiError, ValueError):
            return None
        version = data.get("version") if isinstance(data, dict) else None
        return str(version) if version else None


def parse_version(text: str) -> tuple[int, ...]:
    parts = []
    for piece in str(text).strip().lstrip("vV").split("."):
        digits = ""
        for ch in piece:
            if not ch.isdigit():
                break
            digits += ch
        parts.append(int(digits or 0))
    return tuple(parts)


def is_newer(latest: str | None, current: str) -> bool:
    if not latest:
        return False
    a, b = parse_version(latest), parse_version(current)
    width = max(len(a), len(b))
    return a + (0,) * (width - len(a)) > b + (0,) * (width - len(b))
