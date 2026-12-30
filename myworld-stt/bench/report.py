"""결과 폴더의 JSON 을 모아 표로 만든다: python report.py <결과 폴더> > report.md"""
import collections
import json
import pathlib
import sys

KINDS = {"chat": "대화", "timetable": "일정표", "poster": "안내문", "booking": "예약 확인", "paper": "비스듬한 종이"}


def pct(a, b):
    return f"{100 * a / b:.1f}%" if b else "-"


def table(head, rows):
    print("| " + " | ".join(head) + " |\n|" + "---|" * len(head))
    for r in rows:
        print("| " + " | ".join(map(str, r)) + " |")
    print()


def cer(items, key="cer"):
    n = sum(i[key][1] for i in items)
    return sum(i[key][0] for i in items) / n if n else None


def asr(files):
    models = collections.defaultdict(lambda: {"items": [], "sets": {}, "bytes": 0})
    for f in files:
        m = models[f["model"]]
        m["items"] += f["items"]
        m["sets"].update(f["sets"])
        m["bytes"] = f["bytes"]
    rows = []
    for name, m in models.items():
        by = collections.defaultdict(list)
        for i in m["items"]:
            by[i["set"]].append(i)
        read = by["fleurs"] + by["zeroth"]
        dates = by["dates"] + by["dates_phone"]
        want, miss = sum(len(i["want"]) for i in dates), sum(len(i["missed"]) for i in dates)
        whole = sum(not i["missed"] for i in dates)
        fmt = lambda v: "-" if v is None else f"{100 * v:.2f}%"
        sil = by["silence"]
        l10, l60 = m["sets"].get("long10"), m["sets"].get("long60")
        rows.append((whole / len(dates) if dates else 0, -(cer(read + by["far"] + by["phone"]) or 9), [
            name, f"{m['bytes'] / 1e6:.0f}MB", pct(whole, len(dates)), pct(want - miss, want), pct(sum(not i["missed"] for i in by["dates_phone"]), len(by["dates_phone"])),
            fmt(cer(by["fleurs"])), fmt(cer(by["zeroth"])), fmt(cer(by["far"])), fmt(cer(by["phone"])), fmt(cer(read, "cer_sp")),
            f"{sum(i['made_up'] > 0 for i in sil)}/{len(sil)}", f"{sum(i['made_up'] > 0 and i['vad_speech'] for i in sil)}/{len(sil)}",
            f"{l10['wall_s'] / 60:.1f}분" if l10 else "-", f"{l60['wall_s'] / 60:.0f}분" if l60 else "-",
            f"{max(s['peak_mb'] for s in m['sets'].values()):.0f}MB"]))
    print("## 받아쓰기\n")
    table(["모델", "파일", "날짜·시각 문장이 모두 맞음", "날짜·시각·수 항목", "그중 전화 음질 문장", "CER FLEURS", "CER Zeroth", "CER 울림·소음", "CER 전화 음질",
           "CER 띄어쓰기 포함", "말 없는데 지어냄", "VAD 를 앞에 두면", "10분 음성", "60분 음성", "최고 메모리"], [r for *_, r in sorted(rows, key=lambda r: r[:2], reverse=True)])


def diar(files):
    rows, whole = [], {}
    for f in files:
        whole.setdefault(f["system"], {**f, "items": []})["items"] += f["items"]
    for f in whole.values():
        t = [i for i in f["items"] if i["split"] == "test"]

        def d(sub, key="collar"):
            w = sum(i[key]["speech_s"] for i in sub)
            return sum(i[key]["der"] * i[key]["speech_s"] for i in sub) / w if w else 9
        long = {i["split"]: i for i in f["items"] if i["split"].startswith("long")}
        cell = lambda v: f"{100 * v:.2f}%" if v < 9 else "-"
        rows.append((d(t), [f["system"], "-" if f["setting"] is None else f["setting"], cell(d(t)), cell(d(t, "strict")),
                            *[cell(d([i for i in t if i["cond"] == c])) for c in ("clean", "overlap", "far", "phone")],
                            pct(sum(i["collar"]["hyp_speakers"] == i["speakers"] for i in t), len(t)),
                            *[pct(sum(i["collar"]["hyp_speakers"] == n for i in t if i["speakers"] == n), sum(i["speakers"] == n for i in t)) for n in (2, 3, 5)],
                            *[f"{long[k]['wall_s'] / 60:.1f}분" if k in long else "-" for k in ("long10", "long60")],
                            cell(long["long60"]["collar"]["der"]) if "long60" in long else "-", f"{max(i['peak_mb'] for i in f['items']):.0f}MB"]))
    print("## 발화자 분리\n")
    table(["방식", "문턱", "DER(0.25초 여유)", "DER(여유 없음)", "깨끗함", "겹쳐 말함", "울림·소음", "전화 음질", "사람 수 맞음", "2명", "3명", "5명", "10분 음성", "60분 음성",
           "60분 DER", "최고 메모리"], [r for _, r in sorted(rows, key=lambda r: r[0])])


def ocr(files):
    engines = collections.defaultdict(list)
    for f in files:
        engines[f["engine"]] += f["items"]
    rows, kinds = [], []
    for name, items in engines.items():
        s = [i["score"] for i in items]
        t = collections.Counter()
        for x in s:
            t.update({k: v for k, v in x.items() if isinstance(v, int)})
        when = t["date_ok"] + t["time_ok"], t["date"] + t["time"]
        rows.append((when[0] / when[1], t["when_all_ok"], [
            name, len(s), pct(*when), pct(t["when_all_ok"], len(s)), pct(t["char_errors"], t["chars"]), pct(t["line_ok"], t["lines"]), pct(t["phone_ok"], t["phone"]),
            pct(t["money_ok"], t["money"]), pct(t["pairs_ok"], t["pairs"]), pct(t["pairs_level_ok"], t["pairs"]), f"{t['out_chars'] / t['chars']:.2f}배",
            f"{sorted(i['wall_s'] for i in items)[len(items) // 2]:.1f}초", f"{max(i['wall_s'] for i in items):.1f}초", f"{max(i['peak_mb'] for i in items):.0f}MB"]))
        by = []
        for sub in [[x for x in s if x["kind"] == k] for k in KINDS] + [[x for x in s if x["hard"] == h] for h in (False, True)]:
            by.append(pct(sum(x["date_ok"] + x["time_ok"] for x in sub), sum(x["date"] + x["time"] for x in sub)))
        kinds.append((when[0] / when[1], [name, *by]))
    print("## 사진 글 읽기\n")
    table(["엔진", "장", "날짜·시각 맞음", "한 장의 날짜·시각이 모두 맞음", "글자 오류율", "줄 전체 맞음", "전화번호", "금액", "날짜와 내용의 짝", "기울기를 되돌린 짝", "읽은 글의 양", "한 장(가운데값)", "한 장(가장 긴 것)",
           "최고 메모리"], [r for *_, r in sorted(rows, key=lambda r: r[:2], reverse=True)])
    print("날짜·시각이 맞은 비율을 사진 종류로 나눈 것:\n")
    table(["엔진", *KINDS.values(), "또렷한 50장", "흐리거나 작은 50장"], [r for _, r in sorted(kinds, reverse=True, key=lambda r: r[0])])


def talk(files):
    print("## 이어 돌린 결과\n")
    table(["분리", "받아쓰기", "자료", "사람 수", "화자까지 본 글자 오류율"],
          [[f["system"], f["model"], i["id"], f"{i['found']}/{i['speakers']}", f"{100 * i['cp_cer']:.2f}%"] for f in files for i in f["items"]])
    for f in files:
        for i in f["items"]:
            if "hyp" in i:
                print(f"예시({f['system']} + {f['model']}):\n")
                table(["시작", "화자", "받아쓴 글"], [[f"{h['start']:.1f}초", h["speaker"], h["text"]] for h in i["hyp"]])


if __name__ == "__main__":
    found = collections.defaultdict(list)
    for p in sorted(pathlib.Path(sys.argv[1]).rglob("*.json")):
        found[p.name.split("__")[0]].append(json.loads(p.read_text(encoding="utf-8")))
    for kind, show in (("asr", asr), ("diar", diar), ("talk", talk), ("ocr", ocr)):
        if found[kind]:
            show(found[kind])
