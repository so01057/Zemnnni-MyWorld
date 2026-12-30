"""사진 글 읽기를 잰다: python ocr_run.py <엔진> <자료> <결과.json> [조각 번호/조각 수]

글자 엔진(ppocr, tesseract)은 줄마다 자리와 자신 있는 정도를 준다. 그림을 읽는 언어 모델은 글만 준다.
"""
import base64
import json
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import time
import urllib.request

import ocr_score
from benchlib import fetch, read_jsonl, self_peak_mb

WORK = pathlib.Path(tempfile.mkdtemp())
BIN = pathlib.Path(os.environ.get("BIN", "bin"))


def bigger(img, limit=1500):
    """긴 쪽이 limit 보다 짧은 사진은 두 배로 키운다. PaddleOCR-VL 의 설명서가 Spotting 에 시키는 것과 같다."""
    import cv2
    return cv2.resize(img, None, fx=2, fy=2, interpolation=cv2.INTER_LANCZOS4) if max(img.shape[:2]) < limit else img


def ppocr(det, grow=False):
    import cv2
    import yaml
    from rapidocr import EngineType, LangRec, ModelType, OCRVersion, RapidOCR
    d, r = fetch(det, WORK / "det"), fetch("pp-ko-rec", WORK / "rec")
    keys = WORK / "ko.txt"
    keys.write_text("\n".join(yaml.safe_load((r / "inference.yml").read_text(encoding="utf-8"))["PostProcess"]["character_dict"]) + "\n", encoding="utf-8")
    post = yaml.safe_load((d / "inference.yml").read_text(encoding="utf-8"))["PostProcess"]
    engine = RapidOCR(params={
        "Global.use_cls": False, "Global.text_score": 0.0, "EngineConfig.onnxruntime.intra_op_num_threads": 4,
        "Det.model_path": str(d / "inference.onnx"), "Det.mean": [0.485, 0.456, 0.406], "Det.std": [0.229, 0.224, 0.225],
        "Det.thresh": post["thresh"], "Det.box_thresh": post["box_thresh"], "Det.unclip_ratio": post["unclip_ratio"], "Det.use_dilation": False,
        "Rec.engine_type": EngineType.ONNXRUNTIME, "Rec.lang_type": LangRec.KOREAN, "Rec.model_type": ModelType.MOBILE, "Rec.ocr_version": OCRVersion.PPOCRV5,
        "Rec.model_path": str(r / "inference.onnx"), "Rec.rec_keys_path": str(keys)})

    def go(path):
        img = bigger(cv2.imread(str(path))) if grow else cv2.imread(str(path))
        h, w = img.shape[:2]
        got = engine(img)
        lines = []
        for box, text, conf in zip(got.boxes if got.boxes is not None else [], got.txts or [], got.scores or []):
            x0, y0, x1, y1 = box[:, 0].min(), box[:, 1].min(), box[:, 0].max(), box[:, 1].max()
            dx, dy = box[1] - box[0]
            lines.append({"text": text, "confidence": round(float(conf), 3), "slope": round(float(dy / h / (dx / w)), 4) if dx > 0 else 0.0, "box": [round(float(v), 4) for v in (x0 / w, y0 / h, (x1 - x0) / w, (y1 - y0) / h)]})
        return {"lines": lines}, self_peak_mb()
    return go


def tesseract():
    def go(path):
        from benchlib import run
        out, _, mem = run(["tesseract", path, "-", "-l", "kor+eng", "--psm", "11", "tsv"], stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
        rows = [line.split("\t") for line in out.decode("utf-8").splitlines()[1:]]
        w, h = next((int(r[8]), int(r[9])) for r in rows if r[0] == "1")
        lines = {}
        for r in rows:
            if r[0] == "5" and r[11].strip():
                lines.setdefault(tuple(r[1:5]), []).append((r[11], float(r[10]), *map(int, r[6:10])))
        out = []
        for ws in lines.values():
            x0, y0 = min(x[2] for x in ws), min(x[3] for x in ws)
            x1, y1 = max(x[2] + x[4] for x in ws), max(x[3] + x[5] for x in ws)
            out.append({"text": " ".join(x[0] for x in ws), "confidence": round(min(x[1] for x in ws) / 100, 3),
                        "box": [round(v, 4) for v in (x0 / w, y0 / h, (x1 - x0) / w, (y1 - y0) / h)]})
        return {"lines": out}, mem
    return go


ASK = "이 사진에 있는 글을 보이는 그대로 모두 옮겨 적어 줘. 표는 마크다운 표로 적고, 설명이나 없는 글은 덧붙이지 마."


def spots(text):
    """Spotting 의 답: 줄마다 글 뒤에 네 귀퉁이 (x, y) 가 0~1000 으로 붙는다. 자리가 없으면 글만 돌려준다."""
    lines = []
    for t, loc in re.findall(r"([^\n]*?)((?:<\|LOC_\d+\|>){8})", text):
        v = [int(n) / 1000 for n in re.findall(r"\d+", loc)]
        xs, ys = v[::2], v[1::2]
        lines.append({"text": re.sub(r"<[^>]*>", "", t).strip(), "slope": round((ys[1] - ys[0]) / (xs[1] - xs[0]), 4) if xs[1] > xs[0] else 0.0,
                      "box": [min(xs), min(ys), round(max(xs) - min(xs), 4), round(max(ys) - min(ys), 4)]})
    return {"lines": lines} if lines else {"text": re.sub(r"<\|[^>]*\|>|</s>", "", text)}


def vlm(pin, model, mmproj, prompt, extra=(), spotting=False):
    d = fetch(pin, WORK / "vlm")
    server = subprocess.Popen([str(BIN / "llama-server"), "-m", str(d / model), "--mmproj", str(d / mmproj), "-t", "4", "-c", "8192", "-np", "1",
                               "--port", "8091", "--temp", "0", "--jinja",
                               "--cache-ram", "0", "--ctx-checkpoints", "0", "--no-cache-prompt", *extra], stdout=subprocess.DEVNULL, stderr=open(WORK / "server.log", "w"))
    for _ in range(300):
        try:
            urllib.request.urlopen("http://127.0.0.1:8091/health", timeout=5)
            break
        except OSError:
            if server.poll() is not None:
                raise SystemExit((WORK / "server.log").read_text()[-3000:])
            time.sleep(1)

    def go(path):
        raw = path.read_bytes()
        if spotting:
            import cv2
            raw = cv2.imencode(".png", bigger(cv2.imread(str(path))))[1].tobytes()
        url = f"data:image/{'png' if spotting else 'jpeg'};base64," + base64.b64encode(raw).decode()
        body = {"temperature": 0, "max_tokens": 1500, "messages": [{"role": "user", "content": [
            {"type": "image_url", "image_url": {"url": url}}, {"type": "text", "text": prompt}]}]}
        req = urllib.request.Request("http://127.0.0.1:8091/v1/chat/completions", json.dumps(body).encode(), {"Content-Type": "application/json"})
        with urllib.request.urlopen(req, timeout=1500) as r:
            choice = json.load(r)["choices"][0]
        mem = int(re.search(r"VmHWM:\s+(\d+)", pathlib.Path(f"/proc/{server.pid}/status").read_text()).group(1)) / 1024
        text = choice["message"]["content"]
        return {**(spots(text) if spotting else {"text": text}), "cut": choice["finish_reason"] == "length"}, mem
    go.close = server.terminate
    return go


NOTHINK = ("--reasoning-budget", "0")
ENGINES = {
    "ppocrv5-mobile": lambda: ppocr("pp-det-v5m"),
    "ppocrv5-server": lambda: ppocr("pp-det-v5s"),
    "ppocrv6det-v5rec": lambda: ppocr("pp-det-v6m"),
    "ppocrv5-mobile-x2": lambda: ppocr("pp-det-v5m", grow=True),
    "ppocrv6det-v5rec-x2": lambda: ppocr("pp-det-v6m", grow=True),
    "tesseract-kor": tesseract,
    "paddleocr-vl-1.8": lambda: vlm("paddleocr-vl", "PaddleOCR-VL-1.8-GGUF.gguf", "PaddleOCR-VL-1.8-GGUF-mmproj.gguf", "OCR:"),
    "paddleocr-vl-1.8-spotting": lambda: vlm("paddleocr-vl", "PaddleOCR-VL-1.8-GGUF.gguf", "PaddleOCR-VL-1.8-GGUF-mmproj.gguf", "Spotting:",
                                             ("--special", "--image-max-tokens", "2048"), spotting=True),
    "glm-ocr-q8_0": lambda: vlm("glm-ocr", "GLM-OCR-Q8_0.gguf", "mmproj-GLM-OCR-Q8_0.gguf", "Text Recognition:"),
    "qwen3-vl-2b-q8_0": lambda: vlm("qwen3-vl-2b", "Qwen3VL-2B-Instruct-Q8_0.gguf", "mmproj-Qwen3VL-2B-Instruct-Q8_0.gguf", ASK),
    "qwen3-vl-4b-q4_k_m": lambda: vlm("qwen3-vl-4b", "Qwen3VL-4B-Instruct-Q4_K_M.gguf", "mmproj-Qwen3VL-4B-Instruct-Q8_0.gguf", ASK),
    "qwen3.5-4b-q4_k_m": lambda: vlm("qwen3.5-4b", "Qwen3.5-4B-Q4_K_M.gguf", "mmproj-Qwen3.5-4B-Q8_0.gguf", ASK, NOTHINK),
}


def main():
    name, data, dest = sys.argv[1], pathlib.Path(sys.argv[2]).resolve(), pathlib.Path(sys.argv[3])
    k, n = map(int, (sys.argv[4] if len(sys.argv) > 4 else "0/1").split("/"))
    # 종류가 5개씩 돌아가므로 5장 묶음으로 나눈다. 조각마다 종류가 고르게 든다
    items = [it for i, it in enumerate(read_jsonl(data / "ocr.jsonl")) if (i // 5) % n == k]
    go = ENGINES[name]()
    res = {"engine": name, "items": []}
    for it in items:
        t = time.time()
        out, mem = go(data / f"{it['id']}.jpg")
        s = ocr_score.score(it, out)
        res["items"].append({"id": it["id"], "wall_s": time.time() - t, "peak_mb": mem, "score": s, "out": out})
        print(f"{name} {it['id']}: 글자 {s['char_errors']}/{s['chars']} 날짜·시각 {'모두 맞음' if s['when_all_ok'] else '틀림'} {time.time() - t:.0f}초 {mem:.0f}MB", flush=True)
        dest.write_text(json.dumps(res, ensure_ascii=False), encoding="utf-8")
    getattr(go, "close", lambda: None)()


if __name__ == "__main__":
    main()
