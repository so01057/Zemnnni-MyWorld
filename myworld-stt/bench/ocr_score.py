"""사진에서 읽은 글을 정답과 견준다. 읽은 순서는 따지지 않는다(대화와 표는 엔진마다 순서가 다르다)."""
import html
import re
from statistics import median

from ko_text import entities, substring_distance


def squash(s):
    return re.sub(r"\s+", "", s.replace("：", ":"))


def grid(text):
    """마크다운 표와 HTML 표를 줄·칸으로. 표가 아닌 줄은 칸이 하나인 줄이다."""
    t = re.sub(r"\s*\n\s*(?=</?(?:t|/t))", "", text)
    t = re.sub(r"</tr\s*>|<br\s*/?>|</p>", "\n", t, flags=re.I)
    t = re.sub(r"</t[dh]\s*>\s*(?=<t[dh])", "\t", t, flags=re.I)
    t = html.unescape(re.sub(r"<[^>]+>", "", t))
    rows = []
    for line in t.splitlines():
        s = re.sub(r"[*#`]+", "", line).strip(" ")
        if not s.strip() or re.fullmatch(r"[\s|:\-]+", s):
            continue
        if "|" in s:
            s = s.strip("| ").replace("|", "\t")
        rows.append([c.strip() for c in s.split("\t")])
    return rows


def _find(cells, want):
    """want 가 든 칸의 자리. 똑같이 든 것이 없으면 두 글자까지 틀린 것 가운데 가장 가까운 칸."""
    w = squash(want)
    dist, i = min(((substring_distance(w, squash(c)), i) for i, c in enumerate(cells)), default=(99, 0))
    return i if dist <= min(2, len(w) // 4) else None


def _pairs_boxes(item, lines, slope=0.0):
    """상자의 자리만 보고 짝짓는다: 내용의 가운데에서 줄(또는 칸) 방향으로 가장 가까운 날짜. slope 는 되돌릴 줄의 기울기."""
    axis = 1 if item["layout"] == "row" else 0
    texts = [x["text"] for x in lines]
    mid = [x["box"][axis] + x["box"][axis + 2] / 2 for x in lines]
    if axis:
        mid = [m - slope * (x["box"][0] + x["box"][2] / 2) for m, x in zip(mid, lines)]
    at = {d: _find(texts, d) for d, _ in item["pairs"]}
    known = {d: mid[i] for d, i in at.items() if i is not None}
    ok = 0
    for d, c in item["pairs"]:
        i = _find(texts, c)
        if i is not None and d in known:
            ok += min(known, key=lambda k: abs(known[k] - mid[i])) == d
    return ok


def _pairs_text(item, text):
    """글만 있을 때: 줄 표는 같은 줄이거나 다음 날짜보다 앞, 칸 표는 같은 칸 번호."""
    rows = grid(text)
    ok = 0
    if item["layout"] == "col":
        def column(want):
            return next((i for i in (_find(r, want) for r in rows if len(r) > 1) if i is not None), None)
        return sum(column(d) is not None and column(d) == column(c) for d, c in item["pairs"])
    flat = [" ".join(r) for r in rows]
    where = {d: _find(flat, d) for d, _ in item["pairs"]}
    for d, c in item["pairs"]:
        i, j = where[d], _find(flat, c)
        if i is None or j is None or j < i:
            continue
        between = [w for k, w in where.items() if k != d and w is not None and i <= w <= j]
        ok += not between
    return ok


def score(item, out):
    lines = out.get("lines")
    text = "\n".join(x["text"] for x in lines) if lines is not None else out["text"]
    cells = [c for r in grid(text) for c in r]
    joined = [squash(c) for c in cells]
    hay = "".join(joined)
    ref = [squash(x) for x in item["lines"]]
    want = {e for e in entities("\n".join(item["lines"]), counts=False) if e[0] in "dtpw"}
    got = entities("\n".join(cells), counts=False) | entities(" ".join(cells), counts=False)
    s = {"kind": item["kind"], "hard": bool(item.get("hard")), "chars": sum(map(len, ref)), "char_errors": sum(substring_distance(x, hay) for x in ref),
         "out_chars": len(hay), "lines": len(ref), "line_ok": sum(any(x in c for c in joined) for x in ref), "pairs": len(item["pairs"]), "pairs_ok": 0, "pairs_level_ok": 0}
    for name, key in (("date", "d"), ("time", "t"), ("phone", "p"), ("money", "w")):
        w = {e for e in want if e[0] == key}
        s[name], s[name + "_ok"] = len(w), len(w & got)
    s["when_all_ok"] = int(s["date"] + s["time"] == s["date_ok"] + s["time_ok"])
    if item["pairs"]:
        s["pairs_ok"] = _pairs_boxes(item, lines) if lines is not None else _pairs_text(item, text)
        s["pairs_level_ok"] = _pairs_boxes(item, lines, median(x.get("slope", 0) for x in lines)) if lines else s["pairs_ok"]
    return s
