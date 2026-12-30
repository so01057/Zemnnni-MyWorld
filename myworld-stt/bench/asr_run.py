"""받아쓰기를 잰다.
  python asr_run.py convert <모델> <나갈 폴더>              원본을 엔진 형식으로 바꾼다(바꿀 것이 없는 모델은 받기만)
  python asr_run.py run <모델> <묶음> <자료> <모델 폴더> <결과.json>
엔진은 $BIN 폴더의 whisper-cli, transcribe-cli, transcribe-quantize 다. 스레드는 4개.
"""
import hashlib
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile

from benchlib import PINS, fetch, read_jsonl, run
from ko_text import edit_distance, entities, normalize

W, T = "whisper.cpp", "transcribe.cpp"
# 이름: (엔진, pins 이름, 파일 또는 변환법, 양자화, 엔진에 더 주는 인자)
MODELS = {
    # 지금 운영과 같은 모델과 설정(whisper-server 기본값은 greedy, best-of 2)
    "small-q5_1": (W, "whispercpp", "ggml-small-q5_1.bin", None, ["-bs", "1", "-bo", "2"]),
    "medium-q5_0": (W, "whispercpp", "ggml-medium-q5_0.bin", None, ["-bs", "5"]),
    "large-v3-turbo-q5_0": (W, "whispercpp", "ggml-large-v3-turbo-q5_0.bin", None, ["-bs", "5"]),
    "large-v3-turbo-q8_0": (W, "whispercpp", "ggml-large-v3-turbo-q8_0.bin", None, ["-bs", "5"]),
    "large-v3-q5_0": (W, "whispercpp", "ggml-large-v3-q5_0.bin", None, ["-bs", "5"]),
    "large-v3-f16": (W, "whispercpp", "ggml-large-v3.bin", None, ["-bs", "5"]),
    "buzzasr-ko-q8_0": (W, "buzz", "h5", "q8_0", ["-bs", "5"]),
    "batisay-turbo-q8_0": (W, "batisay-turbo", "ggml-batisay-ko-turbo-q8_0.bin", None, ["-bs", "5"]),
    "batisay-nano-q8_0": (T, "batisay-nano", "batisay-ko-nano-Q8_0.gguf", None, []),
    "cohere-2.0-bf16": (T, "cohere-2b", "same-as-original", None, []),
    "cohere-2.0-q8_0": (T, "cohere-2b", "same-as-original", "Q8_0", []),
    "cohere-2.0-q5_k_m": (T, "cohere-2b", "same-as-original", "Q5_K_M", []),
    "cohere-nano-q8_0": (T, "cohere-nano", "same-as-original", "Q8_0", []),
    "qwen3-asr-1.7b-q8_0": (T, "qwen3-asr-1.7b", "convert-qwen3_asr.py", "Q8_0", []),
    "qwen3-asr-0.6b-q8_0": (T, "qwen3-asr-0.6b", "convert-qwen3_asr.py", "Q8_0", []),
    "voxtral-rt-4b-q8_0": (T, "voxtral-rt", "convert-voxtral_realtime.py", "Q8_0", []),
    "funasr-mlt-q8_0": (T, "funasr-mlt", "convert-funasr_nano.py", "Q8_0", []),
}
# whisper large 계열은 문장 하나에 1분쯤 걸린다. job 하나가 6시간을 넘지 않게 자료마다 나눈다
PARTS = {**{s: [s] for s in ("fleurs", "zeroth", "far", "phone", "dates", "dates_phone", "silence")}, "long10": ["long10"], "long60": ["long60"]}
BIN = pathlib.Path(os.environ.get("BIN", "bin"))


def same_tensors(original, gguf_file):
    """GGUF 의 모든 텐서가 원본 safetensors 에 같은 값으로 있는지 본다. 다르면 실패한다."""
    import numpy as np
    import torch
    from gguf import GGMLQuantizationType as Q
    from gguf import GGUFReader
    from safetensors import safe_open

    def digest(a):
        return hashlib.sha256(np.ascontiguousarray(a).astype(np.float32, copy=False).tobytes()).digest()
    with safe_open(original, "pt") as f:
        left = {}
        for k in f.keys():
            v = f.get_tensor(k)
            if v.is_floating_point():
                left.setdefault(digest(v.to(torch.float32).numpy()), []).append(k)
    used, extra = set(), []
    for t in GGUFReader(gguf_file).tensors:
        raw = np.ascontiguousarray(t.data)
        if t.tensor_type == Q.BF16:
            raw = (np.frombuffer(raw.tobytes(), np.uint16).astype(np.uint32) << 16).view(np.float32)
        elif t.tensor_type != Q.F32:
            raise SystemExit(f"무손실이 아닌 텐서: {t.name} {t.tensor_type}")
        h = digest(raw)
        used.add(h) if h in left else extra.append(t.name)
    unused = [k for h, ks in left.items() if h not in used for k in ks]
    print(f"원본과 값이 같은 텐서 {len(used)}개, 원본에 없는 것 {extra}, GGUF 에 없는 원본 {unused}", flush=True)
    if any("frontend" not in n for n in extra):
        raise SystemExit("GGUF 가 원본과 다르다")


def convert(name, out):
    engine, pin, how, quant, _ = MODELS[name]
    out.mkdir(parents=True, exist_ok=True)
    if how.endswith((".bin", ".gguf")):
        fetch(pin, out, only=[how])
        (out / how).rename(out / "model.bin")
        return
    src = pathlib.Path(tempfile.mkdtemp(dir=out.parent)) / PINS[pin]["repo"].split("/")[1]
    fetch(pin, src)
    repo = pathlib.Path(os.environ["SRC"]).resolve() / engine
    full = src.parent / "full.gguf"
    if how == "same-as-original":
        # 엔진의 변환기는 공개되지 않은 Transformers 판에 기대고 있어 돌릴 수 없다. 엔진 제작자가 낸 BF16 을 받고, 값이 원본과 같은지 직접 본다
        got = fetch(f"{pin}-gguf", src.parent)
        full = next(got.glob("*.gguf"))
        same_tensors(src / "model.safetensors", full)
        shutil.rmtree(src)
        quantize = [BIN / "transcribe-quantize", full, out / "model.bin", "--quant", quant]
    elif how == "h5":
        subprocess.run([sys.executable, repo / "models/convert-h5-to-ggml.py", src, repo.parent / "whisper", src.parent], check=True)
        full = src.parent / "ggml-model.bin"
        quantize = [BIN / "whisper-quantize", full, out / "model.bin", quant]
    else:
        subprocess.run([sys.executable, repo / "scripts" / how, src, full, "--repo-id", PINS[pin]["repo"]], check=True, cwd=repo)
        quantize = [BIN / "transcribe-quantize", full, out / "model.bin", "--quant", quant]
    if quant:
        subprocess.run([str(c) for c in quantize], check=True)
        full.unlink()
    else:
        full.rename(out / "model.bin")


def transcribe(name, model, wavs):
    """[(글, 오류)], 걸린 초, 최고 메모리."""
    engine, *_, extra = MODELS[name]
    if engine == W:
        cmd = [BIN / "whisper-cli", "-m", model, "-l", "ko", "-t", "4", "-np", "-oj", *extra]
        for w in wavs:
            cmd += ["-f", w]
        _, sec, mem = run(cmd, stdout=subprocess.DEVNULL)
        out = []
        for w in wavs:
            j = json.loads(pathlib.Path(f"{w}.json").read_text(encoding="utf-8", errors="replace"))
            out.append((" ".join(s["text"].strip() for s in j["transcription"]), None))
        return out, sec, mem
    with tempfile.NamedTemporaryFile("w", suffix=".txt", delete=False) as f:
        f.write("\n".join(map(str, wavs)) + "\n")
    raw, sec, mem = run([BIN / "transcribe-cli", "-m", model, "-l", "ko", "--threads", "4", "--backend", "cpu", "--batch", f.name, "--batch-jsonl", *extra],
                        stdout=subprocess.PIPE)
    got = {}
    for line in raw.decode("utf-8", "replace").splitlines():
        if line.startswith("{"):
            j = json.loads(line)
            if "file" in j:
                got[j["file"]] = (j["text"], j.get("error") or j.get("status"))
    return [got[str(w)] for w in wavs], sec, mem


def measure(name, part, data, model, dest):
    sets = PARTS[part]
    rows = [r for r in read_jsonl(data / ("long.jsonl" if part.startswith("long") else "asr.jsonl")) if r["set"] in sets]
    res = {"model": name, "part": part, "bytes": model.stat().st_size, "sets": {}, "items": []}
    for s in sets:
        sub = [r for r in rows if r["set"] == s]
        hyps, sec, mem = transcribe(name, model, [data / r["wav"] for r in sub])
        audio = sum(r["seconds"] for r in sub)
        if s.startswith("long"):  # 조각을 이어 하나로 견준다
            sub, hyps = [{**sub[0], "id": s}], [(" ".join(h for h, _ in hyps), None)]
        res["sets"][s] = {"n": len(sub), "audio_s": audio, "wall_s": sec, "peak_mb": mem}
        for r, (hyp, err) in zip(sub, hyps):
            item = {"id": r["id"], "set": s, "ref": r["ref"], "hyp": hyp, "error": err, "vad_speech": r.get("vad_speech")}
            for key, spaces in (("cer", False), ("cer_sp", True)):
                a, b = normalize(r["ref"], spaces), normalize(hyp, spaces)
                item[key] = [edit_distance(a, b), len(a)]
            if s.startswith("dates"):
                want, got = entities(r["ref"]), entities(hyp)
                item["want"], item["missed"] = sorted(want), sorted(want - got)
            if s == "silence":
                item["made_up"] = len(normalize(hyp, False))
            res["items"].append(item)
        errs = [i["cer"] for i in res["items"] if i["set"] == s]
        how = f"없는 말을 지어낸 것 {sum(i['made_up'] > 0 for i in res['items'])}/{len(sub)}" if s == "silence" else f"CER {100 * sum(e for e, _ in errs) / max(1, sum(n for _, n in errs)):.2f}%"
        print(f"{name} {s}: {how} 실시간 대비 {sec / max(1, audio):.2f}배 {mem:.0f}MB", flush=True)
    dest.write_text(json.dumps(res, ensure_ascii=False), encoding="utf-8")


if __name__ == "__main__":
    if sys.argv[1] == "convert":
        convert(sys.argv[2], pathlib.Path(sys.argv[3]).resolve())
    elif sys.argv[1] == "names":
        print(json.dumps(list(MODELS)))
    else:
        _, _, model_name, part_name, data_dir, model_dir, dest_file = sys.argv
        measure(model_name, part_name, pathlib.Path(data_dir).resolve(), pathlib.Path(model_dir).resolve() / "model.bin", pathlib.Path(dest_file))
