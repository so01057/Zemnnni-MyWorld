"""발화자 오류율(DER). 겹친 말도 센다. 구간은 (시작 초, 끝 초, 화자)."""
import numpy as np
from scipy.optimize import linear_sum_assignment

STEP = 0.01


def _grid(segs, names, n):
    g = np.zeros((len(names), n), bool)
    for a, b, s in segs:
        g[names.index(s), int(round(a / STEP)):int(round(b / STEP))] = True
    return g


def score(ref, hyp, collar):
    n = int(round(max(e for _, e, _ in list(ref) + list(hyp)) / STEP)) + 1
    rn, hn = sorted({s for *_, s in ref}), sorted({s for *_, s in hyp})
    r, h = _grid(ref, rn, n), _grid(hyp, hn, n)
    keep = np.ones(n, bool)
    if collar:
        for a, b, _ in ref:
            for t in (a, b):
                keep[max(0, int(round((t - collar) / STEP))):int(round((t + collar) / STEP))] = False
    r, h = r[:, keep], h[:, keep]
    nr, nh = r.sum(0), h.sum(0)
    total = max(1, nr.sum())
    hit = 0
    if hn:
        m = r.astype(np.float32) @ h.astype(np.float32).T
        i, j = linear_sum_assignment(-m)
        hit = m[i, j].sum()
    miss, fa = np.maximum(nr - nh, 0).sum(), np.maximum(nh - nr, 0).sum()
    conf = np.minimum(nr, nh).sum() - hit
    return {"der": float((miss + fa + conf) / total), "miss": float(miss / total), "false_alarm": float(fa / total),
            "confusion": float(conf / total), "speech_s": float(total * STEP), "ref_speakers": len(rn), "hyp_speakers": len(hn)}
