"""Preview an ngui display list (JSON) as a PNG. Fonts approximate Segoe UI with Inter.

Usage: python3 render.py in.json out.png
"""
import json
import sys

from PIL import Image, ImageDraw, ImageFont

S = 2  # supersampling
FONTS = {
    400: "/usr/share/fonts/opentype/inter/Inter-Regular.otf",
    600: "/usr/share/fonts/opentype/inter/Inter-SemiBold.otf",
    700: "/usr/share/fonts/opentype/inter/Inter-Bold.otf",
    "mono400": "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
    "mono700": "/usr/share/fonts/truetype/dejavu/DejaVuSansMono-Bold.ttf",
}
_cache = {}


def font(size, weight, mono):
    key = ("mono700" if weight >= 600 else "mono400") if mono else (700 if weight >= 700 else 600 if weight >= 600 else 400)
    k = (key, size)
    if k not in _cache:
        _cache[k] = ImageFont.truetype(FONTS[key], max(1, round(size * S * 0.96)))
    return _cache[k]


def col(c):
    c = int(c)
    return ((c >> 16) & 255, (c >> 8) & 255, c & 255, (c >> 24) & 255)


def main(src, dst):
    d = json.load(open(src))
    W, H = int(d["w"]), int(d["h"])
    base = Image.new("RGBA", (W * S, H * S), (0, 0, 0, 255))
    clip = None

    def layer():
        return Image.new("RGBA", base.size, (0, 0, 0, 0))

    for o in d["ops"]:
        k = o["k"]
        g = lambda n: o.get(n, 0) * S
        if k == "clip":
            clip = (g("x"), g("y"), g("x") + g("w"), g("y") + g("h"))
            continue
        if k == "unclip":
            clip = None
            continue
        alphas = [(int(o.get(k, 0)) >> 24) & 255 for k in ("f", "s") if o.get(k)]
        direct = clip is None and all(a == 255 for a in alphas)
        L = base if direct else layer()
        dr = ImageDraw.Draw(L)
        if k == "rect":
            box = [g("x"), g("y"), g("x") + g("w") - 1, g("y") + g("h") - 1]
            if box[2] < box[0] or box[3] < box[1]:
                continue
            fill = col(o["f"]) if o.get("f") else None
            out = col(o["s"]) if o.get("s") else None
            dr.rounded_rectangle(box, radius=g("r"), fill=fill, outline=out, width=max(1, round(o.get("sw", 1) * S)))
        elif k == "text":
            f = font(o["sz"], o.get("wt", 400), o.get("mono", False))
            x, y, w, h = g("x"), g("y"), g("w"), g("h")
            text = o.get("t", "")
            if not text:
                continue
            if o.get("wrap"):
                dr.multiline_text((x, y), text, font=f, fill=col(o["f"]), spacing=o["sz"] * S * 0.45)
            else:
                while text and dr.textlength(text, font=f) > w and len(text) > 1:
                    text = text[:-2] + "…"
                tw = dr.textlength(text, font=f)
                al = o.get("al", 0)
                tx = x if al == 0 else x + (w - tw) / 2 if al == 1 else x + w - tw
                dr.text((tx, y + h / 2), text, font=f, fill=col(o["f"]), anchor="lm")
        elif k == "poly":
            pts = [(o["pts"][i] * S, o["pts"][i + 1] * S) for i in range(0, len(o["pts"]), 2)]
            if o.get("f"):
                dr.polygon(pts, fill=col(o["f"]))
            if o.get("s"):
                dr.line(pts, fill=col(o["s"]), width=max(1, round(o.get("sw", 1) * S)), joint="curve")
        elif k == "circle":
            r = g("r")
            box = [g("x") - r, g("y") - r, g("x") + r, g("y") + r]
            dr.ellipse(box, fill=col(o["f"]) if o.get("f") else None, outline=col(o["s"]) if o.get("s") else None, width=max(1, round(o.get("sw", 1) * S)))
        elif k == "arc":
            r = g("r")
            box = [g("x") - r, g("y") - r, g("x") + r, g("y") + r]
            a0 = o.get("a0", 0)
            dr.arc(box, a0, a0 + o.get("a1", 0), fill=col(o["s"]), width=round(o.get("sw", 1) * S))
        if direct:
            continue
        if clip:
            m = Image.new("L", base.size, 0)
            ImageDraw.Draw(m).rectangle(clip, fill=255)
            L.putalpha(Image.composite(L.getchannel("A"), Image.new("L", base.size, 0), m))
        base.alpha_composite(L)
    base.resize((W, H), Image.LANCZOS).convert("RGB").save(dst)


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
