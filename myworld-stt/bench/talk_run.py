"""분리한 구간마다 받아써서 '누가 무슨 말을' 까지 이어 본다: python talk_run.py <분리 결과.json> <받아쓰기 모델> <자료> <모델 폴더> <결과.json>"""
import itertools
import json
import pathlib
import sys

from asr_run import transcribe
from benchlib import RATE, read_jsonl, read_wav, write_wav
from ko_text import edit_distance, normalize


def join_turns(segs, gap=1.0, limit=28.0):
    """같은 사람이 이어 말한 구간을 하나로 묶는다. 0.2초보다 짧은 구간은 버린다."""
    out = []
    for a, b, s in sorted(map(tuple, segs)):
        if out and out[-1][2] == s and a - out[-1][1] <= gap and b - out[-1][0] <= limit:
            out[-1][1] = max(b, out[-1][1])
        elif b - a >= 0.2:
            out.append([a, b, s])
    return out


def cp_cer(ref, hyp):
    """화자별로 이어 붙인 글의 오류율. 화자 짝은 가장 좋은 것으로."""
    names = sorted(hyp) + [None] * max(0, len(ref) - len(hyp))
    total = sum(map(len, ref.values()))
    best = min(sum(edit_distance(r, hyp.get(n, "")) for r, n in zip(ref.values(), p)) + sum(len(hyp[n]) for n in hyp if n not in p)
               for p in itertools.permutations(names, len(ref)))
    return best / total


def main():
    diar, model, data, model_dir, dest = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8")), sys.argv[2], pathlib.Path(sys.argv[3]).resolve(), pathlib.Path(sys.argv[4]).resolve(), pathlib.Path(sys.argv[5])
    work = dest.resolve().parent / "turns"
    rows = {r["id"]: r for r in read_jsonl(data / "diar.jsonl") if r["split"] == "talk"}
    res = {"system": diar["system"], "model": model, "items": []}
    for it in (i for i in diar["items"] if i["split"] == "talk"):
        r, x = rows[it["id"]], read_wav(data / rows[it["id"]]["wav"])
        turns = join_turns(it["segments"])
        wavs = []
        for k, (a, b, _) in enumerate(turns):
            wavs.append(work / f"{it['id']}-{k:03d}.wav")
            write_wav(wavs[-1], x[max(0, int((a - 0.15) * RATE)):int((b + 0.15) * RATE)])
        texts = [t for t, _ in transcribe(model, model_dir / "model.bin", wavs)[0]]
        ref, hyp = {}, {}
        for t in r["turns"]:
            ref[t["speaker"]] = ref.get(t["speaker"], "") + normalize(t["text"], False)
        for (_, _, s), t in zip(turns, texts):
            hyp[s] = hyp.get(s, "") + normalize(t, False)
        item = {"id": r["id"], "speakers": r["speakers"], "found": len(hyp), "cp_cer": cp_cer(ref, hyp)}
        if r["id"] == "example":
            item["ref"] = r["turns"]
            item["hyp"] = [{"start": round(a, 1), "speaker": s, "text": t.strip()} for (a, _, s), t in zip(turns, texts)]
        res["items"].append(item)
        print(f"{r['id']}: 화자까지 본 글자 오류율 {100 * item['cp_cer']:.2f}%, 사람 {len(hyp)}/{r['speakers']}", flush=True)
    dest.write_text(json.dumps(res, ensure_ascii=False, indent=1), encoding="utf-8")


if __name__ == "__main__":
    main()
