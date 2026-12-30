"""음성 자료를 만든다: python speech_data.py <나갈 폴더>

공개 자료(FLEURS ko, Zeroth-Korean)와 합성 음성만 쓴다. 씨앗이 고정돼 있어 다시 돌려도 같은 자료가 나온다.
  asr.jsonl    짧은 문장 {id, set, wav, ref, seconds}
  diar.jsonl   여러 사람이 말하는 자료 {id, split, cond, speakers, wav, segments, seconds}
  long.jsonl   10분·60분 음성을 말하는 곳에서 자른 조각 {id, set, wav, ...}
"""
import io
import pathlib
import subprocess
import sys
import tarfile

import numpy as np
from scipy.signal import butter, fftconvolve, resample_poly, sosfilt

import sentences
from benchlib import RATE, fetch, write_jsonl, write_wav


def fleurs(work, n, rng):
    root = fetch("fleurs", work / "fleurs")
    refs = {}
    for line in open(root / "data/ko_kr/test.tsv", encoding="utf-8"):
        c = line.rstrip("\n").split("\t")
        refs.setdefault(c[0], (c[1], c[2]))  # 같은 문장을 여러 사람이 읽었다. 문장마다 하나만 쓴다
    keys = sorted(refs, key=int)
    want = {refs[k][0]: (k, refs[k][1]) for k in rng.permutation(keys)[:n]}
    out = []
    with tarfile.open(root / "data/ko_kr/audio/test.tar.gz") as t:
        for m in t:
            name = m.name.rsplit("/", 1)[-1]
            if name in want:
                out.append((f"fleurs-{want[name][0]}", decode(t.extractfile(m).read()), want[name][1]))
    return sorted(out)


def decode(raw):
    import soundfile as sf
    x, sr = sf.read(io.BytesIO(raw), dtype="float32")
    assert sr == RATE
    return x


def zeroth(work, part):
    import pyarrow.parquet as pq
    path = f"data/{part}.parquet"
    fetch("zeroth", work / "zeroth", only=[path])
    rows = pq.read_table(work / "zeroth" / path, columns=["id", "speaker_id", "audio", "text"]).to_pylist()
    return sorted(((r["speaker_id"], r["id"], r["audio"]["bytes"], r["text"]) for r in rows), key=lambda r: r[:2])


def tts(work):
    import sherpa_onnx as so
    tar = fetch("supertonic", work)
    with tarfile.open(tar) as t:
        t.extractall(work, filter="data")
    d = work / "sherpa-onnx-supertonic-3-tts-int8-2026-05-11"
    names = {k: str(d / f"{k}.int8.onnx") for k in ("duration_predictor", "text_encoder", "vector_estimator", "vocoder")}
    model = so.OfflineTts(so.OfflineTtsConfig(model=so.OfflineTtsModelConfig(num_threads=4, provider="cpu", supertonic=so.OfflineTtsSupertonicModelConfig(
        **names, tts_json=str(d / "tts.json"), unicode_indexer=str(d / "unicode_indexer.bin"), voice_style=str(d / "voice.bin")))))

    def say(text, voice):
        cfg = so.GenerationConfig()
        cfg.sid, cfg.num_steps, cfg.speed = voice, 8, 1.05
        cfg.extra["lang"] = "ko"
        a = model.generate(text, cfg)
        x = np.asarray(a.samples, dtype=np.float32)
        assert len(x), "합성 음성이 비었다"
        g = np.gcd(a.sample_rate, RATE)
        return resample_poly(x, RATE // g, a.sample_rate // g).astype(np.float32)
    return say


def level(x, db=-23.0):
    return x * (10 ** (db / 20) / (np.sqrt(np.mean(x**2)) + 1e-9))


def noise(rng, n, tilt):
    """tilt 0 은 흰 소음, 1 은 분홍, 2 는 갈색."""
    f = np.fft.rfft(rng.standard_normal(n))
    f[1:] /= np.arange(1, len(f)) ** (tilt / 2)
    f[0] = 0
    x = np.fft.irfft(f, n)
    return (x / (np.std(x) + 1e-12)).astype(np.float32)


def room(rng, rt60):
    n = int(rt60 * RATE)
    h = rng.standard_normal(n) * 10 ** (-3 * np.arange(n) / n) * 0.12
    h[0] = 1.0
    return h.astype(np.float32)


def far(rng, x, snr=(8, 15)):
    """방 울림과 소음."""
    y = fftconvolve(x, room(rng, rng.uniform(0.3, 0.7)))[: len(x)]
    y = level(y)
    return y + noise(rng, len(y), 1) * np.std(y) * 10 ** (-rng.uniform(*snr) / 20)


def phone(rng, x):
    """휴대폰 녹음처럼: 가벼운 울림, 300~3400Hz, 8kHz, opus 8kbps 로 눌렀다가 되돌린다."""
    y = far(rng, x, snr=(14, 20))
    y = sosfilt(butter(4, [300, 3400], "bandpass", fs=RATE, output="sos"), y).astype(np.float32)
    raw = np.clip(y, -1, 1)
    enc = subprocess.run(["ffmpeg", "-v", "error", "-f", "f32le", "-ar", str(RATE), "-ac", "1", "-i", "-", "-ar", "8000", "-c:a", "libopus",
                          "-b:a", "8k", "-f", "ogg", "-"], input=raw.tobytes(), capture_output=True, check=True).stdout
    dec = subprocess.run(["ffmpeg", "-v", "error", "-i", "-", "-ar", str(RATE), "-ac", "1", "-f", "f32le", "-"], input=enc, capture_output=True, check=True).stdout
    out = np.frombuffer(dec, np.float32)
    return np.pad(out, (0, max(0, len(x) - len(out))))[: len(x)]


def active(x):
    """소리의 크기로 말하는 곳을 찾는다. 0.3초보다 짧은 쉼은 말로 친다. [(시작, 끝)] 초."""
    hop, win = RATE // 100, RATE // 40
    e = np.array([np.sqrt(np.mean(x[i:i + win] ** 2)) for i in range(0, max(1, len(x) - win), hop)]) + 1e-9
    on = 20 * np.log10(e) > max(20 * np.log10(np.percentile(e, 95)) - 30, -55)
    segs = []
    for i in np.flatnonzero(on):
        if segs and i - segs[-1][1] <= 30:
            segs[-1][1] = i + 1
        else:
            segs.append([i, i + 1])
    return [(a / 100, b / 100) for a, b in segs if b - a >= 10]


def silence(rng):
    """말이 없는 20초짜리 40개."""
    n, t = 20 * RATE, np.arange(20 * RATE) / RATE
    out = []
    for i in range(40):
        kind = ["zero", "hiss", "room", "rumble", "hum", "clicks", "fan", "melody"][i % 8]
        x = np.zeros(n, np.float32)
        if kind in ("hiss", "room", "rumble"):
            x = noise(rng, n, {"hiss": 0, "room": 1, "rumble": 2}[kind])
        elif kind == "hum":
            x = sum(np.sin(2 * np.pi * 60 * k * t) / k for k in range(1, 6)) + 0.2 * noise(rng, n, 1)
        elif kind == "clicks":
            for p in rng.integers(0, n - 800, 70):
                x[p:p + 800] += rng.standard_normal(800) * np.exp(-np.arange(800) / 90)
        elif kind == "fan":
            x = sosfilt(butter(2, [150, 900], "bandpass", fs=RATE, output="sos"), noise(rng, n, 0)) * (1 + 0.2 * np.sin(2 * np.pi * 3 * t))
        elif kind == "melody":
            for j in range(40):
                f, a = rng.choice([262, 294, 330, 392, 440, 523]), j * RATE // 2
                x[a:a + RATE // 2] += np.sin(2 * np.pi * f * t[: RATE // 2]) * np.exp(-4 * t[: RATE // 2])
        out.append((f"silence-{i:02d}-{kind}", x if kind == "zero" else level(np.asarray(x, np.float32), rng.uniform(-50, -32)).astype(np.float32)))
    return out


def dialogue(rng, pool, n_spk, seconds, cond, whole=False):
    """서로 다른 화자의 문장을 이어 붙인다. (소리, 말한 구간, 차례대로 한 말)."""
    spk = [int(s) for s in rng.permutation(sorted(pool))[:n_spk]]
    gain = {s: rng.uniform(-3, 3) for s in spk}
    rooms = {s: room(rng, rng.uniform(0.3, 0.6)) for s in spk}
    order = {s: list(rng.permutation(len(pool[s]))) for s in spk}
    out = np.zeros(int((seconds + 40) * RATE), np.float32)
    segs, turns, at, prev = [], [], 0.5, None
    todo = list(spk)  # 모두 한 번은 말한다
    while at < seconds:
        s = todo.pop(0) if todo else int(rng.choice([x for x in spk if x != prev] if rng.random() < 0.85 else spk))
        if not order[s]:
            order[s] = list(rng.permutation(len(pool[s])))
        raw, text = pool[s][order[s].pop()]
        x = decode(raw)
        a = active(x)
        x = x[int(a[0][0] * RATE):int(a[-1][1] * RATE)]
        if not whole:
            n = int(rng.uniform(1.2, 8) * RATE)
            i = int(rng.integers(0, max(1, len(x) - n)))
            x = x[i:i + n] * np.minimum(1, np.minimum(np.arange(len(x[i:i + n])), np.arange(len(x[i:i + n]))[::-1]) / 160)
        x = level(x, -23 + gain[s])
        if cond in ("overlap", "far") and prev not in (None, s) and rng.random() < 0.4:
            at = max(0.0, at - rng.uniform(0.5, 2.0))
        local = active(x)
        if cond in ("far", "phone"):
            x = fftconvolve(x, rooms[s])
        i = int(at * RATE)
        x = x[: len(out) - i]
        out[i:i + len(x)] += x
        segs += [[round(at + p, 2), round(at + q, 2), str(s)] for p, q in local]
        turns.append({"speaker": str(s), "start": round(at, 2), "text": text})
        at, prev = at + local[-1][1] + rng.uniform(0.15, 0.9), s
    out = out[: int(at * RATE)]
    if cond == "far":
        out = out + noise(rng, len(out), 1) * np.std(out) * 10 ** (-rng.uniform(8, 15) / 20)
    if cond == "phone":
        out = phone(rng, out)
    return out * min(1, 0.95 / (np.abs(out).max() + 1e-9)), segs, turns


def chunks(vad_file, x, limit=28.0):
    """말하는 곳만 골라 limit 초를 넘지 않게 묶는다. 모든 모델이 같은 조각을 받는다."""
    import sherpa_onnx as so
    cfg = so.VadModelConfig(silero_vad=so.SileroVadModelConfig(model=str(vad_file), threshold=0.5, min_silence_duration=0.3, max_speech_duration=20),
                            sample_rate=RATE, num_threads=1)
    vad = so.VoiceActivityDetector(cfg, buffer_size_in_seconds=60)
    segs = []

    def drain():
        while not vad.empty():
            segs.append((vad.front.start, vad.front.start + len(vad.front.samples)))
            vad.pop()
    for i in range(0, len(x), 512):
        vad.accept_waveform(np.pad(x[i:i + 512], (0, max(0, 512 - len(x[i:i + 512])))))
        drain()
    vad.flush()
    drain()
    out = []
    for a, b in segs:
        if out and b - out[-1][0] <= limit * RATE:
            out[-1][1] = b
        else:
            out.append([a, b])
    pad = RATE // 5
    return [(max(0, a - pad), min(len(x), b + pad)) for a, b in out]


def main():
    out = pathlib.Path(sys.argv[1]).resolve()
    work = out.parent / "speech-work"
    work.mkdir(parents=True, exist_ok=True)
    rng = np.random.default_rng(163)
    rows = []

    def add(set_, id_, x, ref):
        write_wav(out / "asr" / f"{id_}.wav", np.clip(x, -1, 1))
        rows.append({"id": id_, "set": set_, "wav": f"asr/{id_}.wav", "ref": ref, "seconds": round(len(x) / RATE, 2)})

    fl = fleurs(work, 120, rng)
    test = zeroth(work, "test-00000-of-00001")
    ze = [(f"zeroth-{s}-{i}", decode(raw), text) for s, i, raw, text in (test[j] for j in sorted(rng.permutation(len(test))[:120]))]
    for i, x, ref in fl:
        add("fleurs", i, x, ref)
    for i, x, ref in ze:
        add("zeroth", i, x, ref)
    for k, (i, x, ref) in enumerate(fl[:60] + ze[:60]):
        cond = ("far", "phone")[k % 2]
        add(cond, f"{cond}-{i}", (far if cond == "far" else phone)(rng, x), ref)
    say = tts(work)
    for k, s in enumerate(sentences.date_sentences(100)):
        x = say(s["say"], k % 10)
        add("dates", f"dates-{k:03d}", x, s["ref"])
        add("dates_phone", f"dates-phone-{k:03d}", phone(rng, x), s["ref"])
    vad = fetch("silero-vad", work)
    for i, x in silence(rng):
        add("silence", i, x, "")
        rows[-1]["vad_speech"] = bool(chunks(vad, x))
    write_jsonl(out / "asr.jsonl", rows)

    pool = {}
    for s, _, raw, text in zeroth(work, "train-00000-of-00006") + test:
        pool.setdefault(int(s), []).append((raw, text))
    pool = {s: u for s, u in pool.items() if len(u) >= 20}
    print(f"이어 붙이는 데 쓰는 화자 {len(pool)}명", flush=True)
    names = [int(s) for s in rng.permutation(sorted(pool))]
    split = {"dev": names[: len(names) // 4], "test": names[len(names) // 4:]}
    diar = []

    def add_diar(id_, sp, cond, n, made):
        x, segs, turns = made
        write_wav(out / "diar" / f"{id_}.wav", x)
        diar.append({"id": id_, "split": sp, "cond": cond, "speakers": n, "wav": f"diar/{id_}.wav", "segments": segs, "turns": turns,
                     "seconds": round(len(x) / RATE, 2)})

    for sp, times in (("dev", 1), ("test", 3)):
        for n in (2, 3, 5):
            for cond in ("clean", "overlap", "far", "phone"):
                for k in range(times):
                    group = {s: pool[s] for s in split[sp]}
                    add_diar(f"{sp}-{cond}-{n}-{k}", sp, cond, n, dialogue(rng, group, n, 180, cond))
    # 받아쓰기까지 이어 보는 자료: 문장을 자르지 않는다
    for n in (2, 3):
        for k in range(2):
            add_diar(f"talk-{n}-{k}", "talk", "clean", n, dialogue(rng, {s: pool[s] for s in split["test"]}, n, 180, "clean", whole=True))
    at, parts, segs, turns = 0.5, [np.zeros(RATE // 2, np.float32)], [], []
    for who, ref, spoken in sentences.DIALOGUE:
        x = level(say(spoken or ref, {"A": 1, "B": 6}[who]))
        segs += [[round(at + a, 2), round(at + b, 2), who] for a, b in active(x)]
        turns.append({"speaker": who, "start": round(at, 2), "text": ref})
        gap = np.zeros(int(rng.uniform(0.3, 0.8) * RATE), np.float32)
        parts += [x, gap]
        at += (len(x) + len(gap)) / RATE
    add_diar("example", "talk", "clean", 2, (np.concatenate(parts), segs, turns))

    long_rows = []
    for minutes in (10, 60):
        x, segs, turns = dialogue(rng, {s: pool[s] for s in split["test"]}, 4, minutes * 60, "clean", whole=True)
        add_diar(f"long{minutes}", f"long{minutes}", "clean", 4, (x, segs, turns))
        ref = " ".join(t["text"] for t in turns)
        cut = chunks(vad, x)
        for i, (a, b) in enumerate(cut):
            write_wav(out / f"long{minutes}" / f"{i:04d}.wav", x[a:b])
            long_rows.append({"id": f"long{minutes}-{i:04d}", "set": f"long{minutes}", "wav": f"long{minutes}/{i:04d}.wav", "ref": ref if i == 0 else None,
                              "seconds": round(len(x) / RATE, 2) if i == 0 else 0})
    write_jsonl(out / "diar.jsonl", diar)
    write_jsonl(out / "long.jsonl", long_rows)
    for s in sorted({r["set"] for r in rows + long_rows}):
        sub = [r for r in rows + long_rows if r["set"] == s]
        print(f"{s}: {len(sub)}개, {sum(r['seconds'] for r in sub) / 60:.1f}분")
    print(f"diar: {len(diar)}개, {sum(r['seconds'] for r in diar) / 60:.1f}분")


if __name__ == "__main__":
    main()
