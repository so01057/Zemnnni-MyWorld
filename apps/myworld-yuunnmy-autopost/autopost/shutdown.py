"""앱이 띄운 Chrome을 정상 종료한다. 강제로 끝내면 다음에 켤 때 "Chrome이 제대로 종료되지 않았습니다" 풍선이 뜨고,
아직 디스크에 안 쓴 쿠키(로그인 유지)를 잃을 수 있다.

- close_via_devtools: 프로필 폴더의 DevToolsActivePort(1줄 포트, 2줄 /devtools/browser/<id>)로 127.0.0.1에 웹소켓을
  열어 CDP Browser.close 하나만 보낸다. Playwright를 거치지 않아 작업 스레드가 멈춰 있을 때 다른 스레드에서도 쓸 수 있다.
  Browser.close는 beforeunload("나가시겠습니까?")를 묻지 않고 닫는다.
- exit_type: 종료 뒤 프로필 Default/Preferences의 profile.exit_type. Chrome은 정상 종료면 "Normal"을 쓴다.
- mark_clean_exit: 정상 종료를 못 해 강제로 끝냈을 때만 부른다. exit_type을 Normal로 고쳐 다음 실행의 복구 풍선을 막는다.
  Chrome이 닫힌 뒤에만 부른다(열려 있으면 Chrome이 덮어쓴다). 쿠키·로그인 값은 건드리지 않는다.
- recover_exit_type: Chrome을 띄우기 전에 부른다. 한 번 강제로 끝난 프로필은 사람이 복구 풍선을 닫기 전까지 정상 종료해도
  exit_type이 Crashed로 남아(Chrome이 사용자의 확인을 기다린다) 켤 때마다 풍선이 뜬다. 그 프로필을 쓰는 Chrome이 없을 때만 고친다.
"""

from __future__ import annotations

import base64
import json
import os
import socket
import struct
from pathlib import Path

PORT_FILE = "DevToolsActivePort"
NORMAL = "Normal"


def devtools_endpoint(profile_dir: Path) -> tuple[int, str] | None:
    try:
        lines = (Path(profile_dir) / PORT_FILE).read_text(encoding="utf-8").splitlines()
    except OSError:
        return None
    if len(lines) < 2 or not lines[0].strip().isdigit() or not lines[1].startswith("/devtools/browser/"):
        return None
    return int(lines[0].strip()), lines[1].strip()


def _frame(payload: bytes) -> bytes:
    """클라이언트가 보내는 마스크 씌운 텍스트 프레임 하나(RFC 6455)."""
    head = bytearray([0x81])
    n = len(payload)
    if n < 126:
        head.append(0x80 | n)
    else:
        head.append(0x80 | 126)
        head += struct.pack(">H", n)
    mask = os.urandom(4)
    return bytes(head) + mask + bytes(b ^ mask[i % 4] for i, b in enumerate(payload))


def close_via_devtools(profile_dir: Path, timeout_s: float = 3.0) -> bool:
    """Browser.close를 보냈으면 True. 포트 파일이 없거나 연결이 안 되면 False(Chrome이 이미 닫혔을 수 있다)."""
    endpoint = devtools_endpoint(profile_dir)
    if endpoint is None:
        return False
    port, path = endpoint
    key = base64.b64encode(os.urandom(16)).decode("ascii")
    request = (f"GET {path} HTTP/1.1\r\nHost: 127.0.0.1:{port}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
               f"Sec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\n\r\n").encode("ascii")
    try:
        with socket.create_connection(("127.0.0.1", port), timeout=timeout_s) as sock:
            sock.sendall(request)
            response = b""
            while b"\r\n\r\n" not in response:
                chunk = sock.recv(1024)
                if not chunk:
                    return False
                response += chunk
            if b" 101 " not in response.split(b"\r\n", 1)[0]:
                return False
            sock.sendall(_frame(json.dumps({"id": 1, "method": "Browser.close"}).encode("utf-8")))
            try:
                sock.recv(1024)
            except OSError:
                pass
            return True
    except OSError:
        return False


def _preferences(profile_dir: Path) -> Path:
    return Path(profile_dir) / "Default" / "Preferences"


def exit_type(profile_dir: Path) -> str | None:
    """프로필 Preferences의 profile.exit_type. 파일이 없거나 읽지 못하면 None."""
    try:
        data = json.loads(_preferences(profile_dir).read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None
    profile = data.get("profile") if isinstance(data, dict) else None
    value = profile.get("exit_type") if isinstance(profile, dict) else None
    return value if isinstance(value, str) else None


def mark_clean_exit(profile_dir: Path) -> bool:
    """exit_type을 Normal로 고친다. 고쳤으면 True. 다른 값은 그대로 두고, 임시 파일에 쓴 뒤 바꿔 끼운다."""
    path = _preferences(profile_dir)
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return False
    if not isinstance(data, dict) or not isinstance(data.setdefault("profile", {}), dict):
        return False
    data["profile"]["exit_type"] = NORMAL
    tmp = path.with_name(path.name + ".autopost-tmp")
    try:
        tmp.write_text(json.dumps(data, ensure_ascii=False, separators=(",", ":")), encoding="utf-8")
        os.replace(tmp, path)
    except OSError:
        tmp.unlink(missing_ok=True)
        return False
    return True


def in_use(profile_dir: Path) -> bool:
    """그 프로필을 쓰는 Chrome이 떠 있는지. Windows Chrome은 프로필 폴더의 lockfile을 혼자 열어 둔다."""
    lock = Path(profile_dir) / "lockfile"
    if not lock.exists():
        return False
    try:
        with open(lock, "rb"):
            return False
    except PermissionError:
        return True
    except OSError:
        return False


def recover_exit_type(profile_dir: Path) -> bool:
    """지난번에 비정상 종료로 남은 exit_type을 Normal로 고친다. 고쳤으면 True."""
    if exit_type(profile_dir) in (None, NORMAL) or in_use(profile_dir):
        return False
    return mark_clean_exit(profile_dir)
