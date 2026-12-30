"""재기에 함께 쓰는 것: 고정한 파일 받기, WAV, 걸린 시간과 최고 메모리."""
import hashlib
import json
import os
import pathlib
import subprocess
import time
import urllib.request

HERE = pathlib.Path(__file__).resolve().parent
PINS = json.loads((HERE / "pins.json").read_text(encoding="utf-8"))
RATE = 16000


def download(url, dest, sha256):
    """받은 파일의 sha256 이 다르면 실패한다."""
    dest = pathlib.Path(dest)
    dest.parent.mkdir(parents=True, exist_ok=True)
    for attempt in range(4):
        try:
            h = hashlib.sha256()
            req = urllib.request.Request(url, headers={"User-Agent": "stt-bench/1"})
            with urllib.request.urlopen(req, timeout=120) as r, open(dest, "wb") as f:
                while chunk := r.read(1 << 20):
                    h.update(chunk)
                    f.write(chunk)
            break
        except OSError as e:
            if attempt == 3:
                raise
            print(f"다시 받는다({e}): {url}", flush=True)
            time.sleep(10 * (attempt + 1))
    if h.hexdigest() != sha256:
        dest.unlink()
        raise SystemExit(f"sha256 이 고정한 값과 다르다: {url}")
    return dest


def fetch(name, dest, only=None):
    """pins.json 에 고정한 파일을 받아 그 폴더(주소 하나짜리는 그 파일)를 돌려준다."""
    pin = PINS[name]
    dest = pathlib.Path(dest)
    if "url" in pin:
        return download(pin["url"], dest / pin["url"].rsplit("/", 1)[1], pin["sha256"])
    for path, meta in pin["files"].items():
        if only and path not in only:
            continue
        download(f"https://huggingface.co/{pin['repo']}/resolve/{pin['revision']}/{path}", dest / path, meta["sha256"])
    return dest


def run(cmd, **kw):
    """명령을 돌리고 (결과, 걸린 초, 최고 메모리 MB)를 돌려준다. 메모리는 그 프로세스의 최고 RSS 다."""
    t = time.time()
    p = subprocess.Popen([str(c) for c in cmd], **kw)
    out = p.stdout.read() if p.stdout else None
    _, status, usage = os.wait4(p.pid, 0)
    p.returncode = os.waitstatus_to_exitcode(status)
    if p.returncode:
        raise SystemExit(f"실패({p.returncode}): {' '.join(map(str, cmd))[:300]}")
    return out, time.time() - t, usage.ru_maxrss / 1024


def self_peak_mb():
    import resource
    return resource.getrusage(resource.RUSAGE_SELF).ru_maxrss / 1024


def read_wav(path):
    import soundfile as sf
    x, sr = sf.read(path, dtype="float32")
    assert sr == RATE and x.ndim == 1, path
    return x


def write_wav(path, x):
    import soundfile as sf
    pathlib.Path(path).parent.mkdir(parents=True, exist_ok=True)
    sf.write(path, x, RATE, subtype="PCM_16")


def read_jsonl(path):
    return [json.loads(line) for line in open(path, encoding="utf-8")]


def write_jsonl(path, rows):
    with open(path, "w", encoding="utf-8", newline="\n") as f:
        for r in rows:
            f.write(json.dumps(r, ensure_ascii=False) + "\n")
