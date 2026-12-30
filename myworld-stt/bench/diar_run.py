"""발화자 분리를 잰다: python diar_run.py <방식> <자료> <결과.json> [조각 번호/조각 수]

설정값(묶는 문턱)이 필요한 방식은 화자가 겹치지 않는 dev 자료에서만 고르고 test 로 견준다.
"""
import json
import os
import pathlib
import subprocess
import sys
import tarfile
import tempfile
import time

import der
from benchlib import fetch, read_jsonl, read_wav, run, self_peak_mb

WORK = pathlib.Path(tempfile.mkdtemp())


def nemotron(preset):
    """NVIDIA 가 낸 실행기와 GGUF. 파일마다 새 프로세스라 메모리도 파일마다 잰다."""
    with tarfile.open(fetch("nemo-speech", WORK)) as t:
        t.extractall(WORK, filter="data")
    exe = next(p for p in WORK.rglob("nemo-speech") if p.is_file())
    model = fetch("nemotron-diar", WORK / "model") / "Nemotron-3-Diarization.q8_0.gguf"

    def go(wav, _):
        out = WORK / "out.rttm"
        out.unlink(missing_ok=True)
        _, sec, mem = run([exe, "diarize", wav, "--model", model, "--format", "rttm", "--output", out, *preset], stdout=subprocess.DEVNULL)
        rows = [line.split() for line in out.read_text().splitlines() if line.startswith("SPEAKER")]
        return [(float(r[3]), float(r[3]) + float(r[4]), r[7]) for r in rows], mem
    return go, [None]


def sherpa(embedding):
    import sherpa_onnx as so
    with tarfile.open(fetch("pyannote-seg3", WORK)) as t:
        t.extractall(WORK, filter="data")
    emb = str(fetch(embedding, WORK))
    seg = str(WORK / "sherpa-onnx-pyannote-segmentation-3-0/model.onnx")
    made = {}

    def go(wav, threshold):
        if threshold not in made:
            made.clear()
            made[threshold] = so.OfflineSpeakerDiarization(so.OfflineSpeakerDiarizationConfig(
                segmentation=so.OfflineSpeakerSegmentationModelConfig(pyannote=so.OfflineSpeakerSegmentationPyannoteModelConfig(model=seg), num_threads=4),
                embedding=so.SpeakerEmbeddingExtractorConfig(model=emb, num_threads=4),
                clustering=so.FastClusteringConfig(num_clusters=-1, threshold=threshold), min_duration_on=0.3, min_duration_off=0.5))
        return [(s.start, s.end, str(s.speaker)) for s in made[threshold].process(read_wav(wav)).sort_by_start_time()], self_peak_mb()
    return go, [0.4, 0.5, 0.6, 0.7, 0.8, 0.9]


def pypi_diarize():
    from diarize import diarize
    return lambda wav, _: ([(s.start, s.end, s.speaker) for s in diarize(str(wav)).segments], self_peak_mb()), [None]


def diarizen(pin):
    from diarizen.pipelines.inference import DiariZenPipeline
    hub = fetch(pin, WORK / "hub")
    # 한 번에 32조각이면 3분 음성에도 13GB 를 쓴다. 결과는 같고 메모리만 준다
    conf = hub / "config.toml"
    conf.write_text(conf.read_text().replace("batch_size = 32", "batch_size = 4"))
    emb = fetch("wespeaker-pyannote", WORK / "emb") / "pytorch_model.bin"
    pipe = DiariZenPipeline(diarizen_hub=hub, embedding_model=str(emb))
    return lambda wav, _: ([(t.start, t.end, s) for t, _, s in pipe(str(wav), sess_name="x").itertracks(yield_label=True)], self_peak_mb()), [None]


SYSTEMS = {
    "nemotron3-offline": lambda: nemotron(["--preset", "v3-offline"]),
    "nemotron3-default": lambda: nemotron([]),
    "sherpa-campplus": lambda: sherpa("spk-campplus"),
    "sherpa-eres2netv2": lambda: sherpa("spk-eres2netv2"),
    "sherpa-resnet293": lambda: sherpa("spk-resnet293"),
    "diarize-0.1.2": pypi_diarize,
    "diarizen-large-v2": lambda: diarizen("diarizen-large"),
    "diarizen-base": lambda: diarizen("diarizen-base"),
}


def main():
    name, data, dest = sys.argv[1], pathlib.Path(sys.argv[2]).resolve(), pathlib.Path(sys.argv[3])
    k, n = map(int, (sys.argv[4] if len(sys.argv) > 4 else "0/1").split("/"))
    rows = read_jsonl(data / "diar.jsonl")
    if name.startswith("diarizen"):  # 실시간의 3배가 걸려 60분 음성은 재지 않는다
        rows = [r for r in rows if r["split"] != "long60"]
    go, options = SYSTEMS[name]()
    res = {"system": name, "setting": options[0], "dev": {}, "items": []}
    if len(options) > 1:
        for o in options:
            got = [der.score(r["segments"], go(data / r["wav"], o)[0], 0.25)["der"] for r in rows if r["split"] == "dev"]
            res["dev"][str(o)] = sum(got) / len(got)
            print(f"{name} dev 문턱 {o}: DER {100 * res['dev'][str(o)]:.2f}%", flush=True)
        res["setting"] = min(options, key=lambda o: res["dev"][str(o)])
    for r in sorted((r for r in rows if r["split"] != "dev"), key=lambda r: r["seconds"])[k::n]:
        t = time.time()
        segs, mem = go(data / r["wav"], res["setting"])
        item = {k: r[k] for k in ("id", "split", "cond", "speakers", "seconds")}
        item.update(wall_s=time.time() - t, peak_mb=mem, strict=der.score(r["segments"], segs, 0), collar=der.score(r["segments"], segs, 0.25))
        if r["split"] == "talk":
            item["segments"] = segs
        res["items"].append(item)
        print(f"{name} {r['id']}: DER {100 * item['collar']['der']:.2f}% 사람 {item['collar']['hyp_speakers']}/{r['speakers']} {item['wall_s']:.0f}초 {mem:.0f}MB", flush=True)
        dest.write_text(json.dumps(res, ensure_ascii=False), encoding="utf-8")


if __name__ == "__main__":
    os.environ.setdefault("OMP_NUM_THREADS", "4")
    main()
