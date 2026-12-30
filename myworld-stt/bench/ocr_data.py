"""합성 사진 100장을 만든다: python ocr_data.py <나갈 폴더>. Playwright 의 Chromium 과 Noto CJK 글꼴이 있어야 한다."""
import html
import io
import pathlib
import sys

import cv2
import numpy as np

import ocr_specs
from benchlib import write_jsonl


def page(it):
    bg, fg, accent = it["palette"]
    d, esc = it["data"], html.escape
    size = it["size"]
    if it["shape"] == "chat":
        body = f"<div class=bar>{esc(d['title'])}</div>" + "".join(
            f"<div class='m {'me' if m['me'] else ''}'><span class=b>{esc(m['text'])}</span><span class=at>{esc(m['at'])}</span></div>" for m in d["msgs"])
    elif it["shape"] == "table":
        rows = d["rows"] if it["layout"] == "row" else [list(c) for c in zip(*d["rows"])]
        body = f"<h1>{esc(d['title'])}</h1><table>" + "".join("<tr>" + "".join(f"<td>{esc(c)}</td>" for c in r) + "</tr>" for r in rows) + "</table>"
    elif it["shape"] == "booking":
        body = f"<h1>{esc(d['title'])}</h1><div class=card>" + "".join(f"<div class=f><span class=k>{esc(k)}</span><b>{esc(v)}</b></div>" for k, v in d["fields"]) + \
            f"</div><p class=s>{esc(d['note'])}</p>"
    else:
        body = f"<h1 class=big>{esc(d['title'])}</h1>" + "".join(f"<p>{esc(x)}</p>" for x in d["body"])
    width = 860 if it["layout"] == "col" else 620 if it["kind"] in ("poster", "paper") or it["layout"] else 430
    font = "Noto Serif CJK KR" if it["serif"] else "Noto Sans CJK KR"
    return width, f"""<meta charset=utf-8><style>
*{{box-sizing:border-box}} body{{margin:0;padding:24px;width:{width}px;background:{bg};color:{fg};font:{size}px '{font}';white-space:nowrap}}
h1{{font-size:1.5em;color:{accent};margin:4px 0 18px}} .big{{font-size:2.1em;text-align:center}} p{{margin:12px 0}} .s{{font-size:.85em;opacity:.8}}
.bar{{border-bottom:1px solid {accent};padding-bottom:10px;margin-bottom:14px;font-weight:700}} .m{{margin:12px 0;display:flex;align-items:flex-end;gap:6px}}
.me{{flex-direction:row-reverse}} .b{{border:1px solid {accent};border-radius:14px;padding:8px 12px}} .me .b{{background:{accent};color:{bg}}} .at{{font-size:.72em;opacity:.75}}
table{{border-collapse:collapse;width:100%}} td{{border:1px solid {fg};padding:10px 8px;text-align:center}}
.card{{border:1px solid {accent};border-radius:10px;padding:6px 16px}} .f{{display:flex;justify-content:space-between;padding:9px 0}} .k{{opacity:.75}}
</style><body>{body}</body>"""


def resent(img, rng):
    """메신저로 여러 번 돌려 받은 캡처: 작게 줄이고 세게 누른다."""
    img = cv2.resize(img, None, fx=(f := rng.uniform(0.42, 0.55)), fy=f, interpolation=cv2.INTER_AREA)
    return cv2.imdecode(cv2.imencode(".jpg", img, [cv2.IMWRITE_JPEG_QUALITY, 35])[1], cv2.IMREAD_COLOR)


def photograph(img, rng, hard):
    """비스듬히 찍은 종이: 책상 위에 놓고 기울임, 원근, 그림자, 흐림, 잡음을 더한다. hard 는 더 기울고 흐리고 작다."""
    h, w = img.shape[:2]
    pad = int(0.12 * max(h, w))
    H, W = h + 2 * pad, w + 2 * pad
    desk = np.full((H, W, 3), rng.integers(70, 140, 3), np.uint8)
    src = np.float32([[0, 0], [w, 0], [w, h], [0, h]])
    a = np.deg2rad(rng.uniform(*((6, 12) if hard else (2, 7))) * rng.choice([-1, 1]))
    c = np.array([W / 2, H / 2])
    rot = np.array([[np.cos(a), -np.sin(a)], [np.sin(a), np.cos(a)]])
    dst = (src - [w / 2, h / 2]) @ rot.T + c + rng.uniform(-1, 1, (4, 2)) * (0.05 if hard else 0.035) * max(h, w)
    m = cv2.getPerspectiveTransform(src, np.float32(dst))
    out = cv2.warpPerspective(img, m, (W, H), desk, borderMode=cv2.BORDER_TRANSPARENT, flags=cv2.INTER_AREA).astype(np.float32)
    yy, xx = np.mgrid[0:H, 0:W]
    t = rng.uniform(0, 2 * np.pi)
    ramp = ((xx / W - 0.5) * np.cos(t) + (yy / H - 0.5) * np.sin(t))
    edge = 1 / (1 + np.exp(-(ramp - rng.uniform(-0.1, 0.2)) * 25))
    out *= (1 - rng.uniform(0.25, 0.45) * edge - 0.2 * (ramp + 0.5))[..., None]
    out = cv2.GaussianBlur(out, (0, 0), rng.uniform(*((1.8, 2.6) if hard else (0.8, 1.5))))
    if hard:
        out = cv2.resize(out, None, fx=0.5, fy=0.5, interpolation=cv2.INTER_AREA)
    return np.clip(out + rng.normal(0, 9 if hard else 5, out.shape), 0, 255).astype(np.uint8)


def main():
    from playwright.sync_api import sync_playwright
    out = pathlib.Path(sys.argv[1])
    out.mkdir(parents=True, exist_ok=True)
    items = ocr_specs.build(100)
    with sync_playwright() as p:
        browser = p.chromium.launch()
        for it in items:
            width, doc = page(it)
            tab = browser.new_page(viewport={"width": width, "height": 200}, device_scale_factor=2 if it["kind"] == "paper" else 1.5)
            tab.set_content(doc)
            img = cv2.imdecode(np.frombuffer(io.BytesIO(tab.screenshot(full_page=True)).getvalue(), np.uint8), cv2.IMREAD_COLOR)
            tab.close()
            rng = np.random.default_rng(it["seed"])
            if it["kind"] == "paper":
                img = photograph(img, rng, it["hard"])
            elif it["hard"]:
                img = resent(img, rng)
            cv2.imwrite(str(out / f"{it['id']}.jpg"), img, [cv2.IMWRITE_JPEG_QUALITY, (50 if it["hard"] else 70) if it["kind"] == "paper" else 82])
            it["height"], it["width"] = img.shape[:2]
        browser.close()
    write_jsonl(out / "ocr.jsonl", [{k: v for k, v in it.items() if k not in ("data", "palette", "serif", "size", "seed")} for it in items])
    print(f"사진 {len(items)}장, {sum(f.stat().st_size for f in out.glob('*.jpg')) / 1e6:.1f}MB")


if __name__ == "__main__":
    main()
