from PIL import Image, ImageDraw, ImageFilter
import io
import os
import struct

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ASSETS = os.path.join(ROOT, "assets")

S = 2048
OUT = 1024
MARGIN = 92 * 2
RADIUS = 250 * 2


def draw_large():
    """1024 主图：保留原有蓝色卡片和波形设计。"""
    img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    grad = Image.new("RGBA", (S, S))
    gd = ImageDraw.Draw(grad)
    top = (108, 182, 255)
    bottom = (47, 127, 224)
    for y in range(S):
        t = y / (S - 1)
        t = t * t * (3 - 2 * t)
        c = tuple(int(top[i] * (1 - t) + bottom[i] * t) for i in range(3))
        gd.line([(0, y), (S, y)], fill=c + (255,))

    mask = Image.new("L", (S, S), 0)
    md = ImageDraw.Draw(mask)
    md.rounded_rectangle([MARGIN, MARGIN, S - MARGIN, S - MARGIN], radius=RADIUS, fill=255)
    img.paste(grad, (0, 0), mask)

    shadow = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    sd = ImageDraw.Draw(shadow)
    sd.rounded_rectangle(
        [MARGIN, MARGIN + 26, S - MARGIN, S - MARGIN + 26],
        radius=RADIUS,
        fill=(13, 38, 76, 90),
    )
    shadow = shadow.filter(ImageFilter.GaussianBlur(34))
    img = Image.alpha_composite(shadow, img)

    sheen = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    shd = ImageDraw.Draw(sheen)
    shd.ellipse([-S * 0.25, -S * 0.55, S * 1.05, S * 0.55], fill=(255, 255, 255, 38))
    sheen.putalpha(Image.composite(sheen.getchannel("A"), Image.new("L", (S, S), 0), mask))
    img = Image.alpha_composite(img, sheen)

    border = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    bd = ImageDraw.Draw(border)
    bd.rounded_rectangle(
        [MARGIN + 8, MARGIN + 8, S - MARGIN - 8, S - MARGIN - 8],
        radius=RADIUS - 8,
        outline=(255, 255, 255, 55),
        width=5,
    )
    img = Image.alpha_composite(img, border)

    wave = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    wd = ImageDraw.Draw(wave)
    pts = [(176, 512), (296, 512), (372, 352), (458, 704), (548, 250), (638, 642), (710, 512), (848, 512)]
    pts = [(x * 2, y * 2) for x, y in pts]
    stroke = 64 * 2
    wd.line(pts, fill=(255, 255, 255, 255), width=stroke, joint="curve")
    r = stroke // 2
    for x, y in pts:
        wd.ellipse([x - r, y - r, x + r, y + r], fill=(255, 255, 255, 255))
    img = Image.alpha_composite(img, wave)

    return img.resize((OUT, OUT), Image.LANCZOS)


def draw_small(size):
    """小尺寸图标：减少波形折线密度，避免 16/32px 缩放产生雪花纹。"""
    scale = 4
    s = size * scale
    margin = max(1, round(s * 0.075))
    radius = max(2, round(s * 0.23))

    img = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    grad = Image.new("RGBA", (s, s))
    gd = ImageDraw.Draw(grad)
    top = (108, 182, 255)
    bottom = (47, 127, 224)
    for y in range(s):
        t = y / (s - 1)
        t = t * t * (3 - 2 * t)
        c = tuple(int(top[i] * (1 - t) + bottom[i] * t) for i in range(3))
        gd.line([(0, y), (s, y)], fill=c + (255,))

    mask = Image.new("L", (s, s), 0)
    md = ImageDraw.Draw(mask)
    md.rounded_rectangle([margin, margin, s - margin, s - margin], radius=radius, fill=255)
    img.paste(grad, (0, 0), mask)

    border = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    bd = ImageDraw.Draw(border)
    bd.rounded_rectangle(
        [margin, margin, s - margin, s - margin],
        radius=radius,
        outline=(255, 255, 255, 45),
        width=max(1, round(s * 0.012)),
    )
    img = Image.alpha_composite(img, border)

    # 16px 只保留一个主脉冲；24/32px 保留较缓的次峰，避免高频细节。
    if size <= 20:
        pts_norm = [(0.20, 0.56), (0.43, 0.56), (0.52, 0.27), (0.60, 0.73), (0.70, 0.56), (0.82, 0.56)]
    else:
        pts_norm = [
            (0.18, 0.56),
            (0.36, 0.56),
            (0.45, 0.40),
            (0.52, 0.70),
            (0.60, 0.30),
            (0.68, 0.64),
            (0.76, 0.56),
            (0.84, 0.56),
        ]
    pts = [(round(x * s), round(y * s)) for x, y in pts_norm]
    stroke = max(2 * scale, round(size * 0.115) * scale)
    wave = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    wd = ImageDraw.Draw(wave)
    wd.line(pts, fill=(255, 255, 255, 255), width=stroke, joint="curve")
    r = stroke // 2
    for x, y in pts:
        wd.ellipse([x - r, y - r, x + r, y + r], fill=(255, 255, 255, 255))
    img = Image.alpha_composite(img, wave)
    return img.resize((size, size), Image.LANCZOS)


def png_bytes(image):
    buf = io.BytesIO()
    image.save(buf, format="PNG")
    return buf.getvalue()


def write_icns(path, images):
    chunks = []
    for typ, image in images:
        data = png_bytes(image)
        chunks.append(typ.encode("ascii") + struct.pack(">I", len(data) + 8) + data)
    body = b"".join(chunks)
    with open(path, "wb") as f:
        f.write(b"icns" + struct.pack(">I", len(body) + 8) + body)


def write_ico(path, images):
    entries = []
    payloads = []
    offset = 6 + 16 * len(images)
    for size, image in images:
        data = png_bytes(image)
        w = 0 if size >= 256 else size
        entries.append(struct.pack("<BBBBHHII", w, w, 0, 0, 1, 32, len(data), offset))
        payloads.append(data)
        offset += len(data)
    with open(path, "wb") as f:
        f.write(struct.pack("<HHH", 0, 1, len(images)))
        f.write(b"".join(entries))
        f.write(b"".join(payloads))


def main():
    os.makedirs(ASSETS, exist_ok=True)
    large = draw_large()
    small16 = draw_small(16)
    small24 = draw_small(24)
    small32 = draw_small(32)

    large.save(os.path.join(ASSETS, "app-icon.png"))
    write_ico(
        os.path.join(ASSETS, "app.ico"),
        [(16, small16), (24, small24), (32, small32)]
        + [(size, large.resize((size, size), Image.LANCZOS)) for size in (48, 64, 128, 256)],
    )
    write_icns(
        os.path.join(ASSETS, "app.icns"),
        [
            ("icp4", small16),
            ("icp5", small32),
            ("icp6", large.resize((64, 64), Image.LANCZOS)),
            ("ic07", large.resize((128, 128), Image.LANCZOS)),
            ("ic08", large.resize((256, 256), Image.LANCZOS)),
            ("ic09", large.resize((512, 512), Image.LANCZOS)),
            ("ic10", large),
            # Retina 小尺寸条目，避免 Finder/Dock 回退到 1024 图缩放。
            ("ic11", small32),
            ("ic12", large.resize((64, 64), Image.LANCZOS)),
            ("ic13", large.resize((256, 256), Image.LANCZOS)),
            ("ic14", large.resize((512, 512), Image.LANCZOS)),
        ],
    )
    print("wrote", os.path.join(ASSETS, "app-icon.png"), os.path.join(ASSETS, "app.ico"), os.path.join(ASSETS, "app.icns"))


if __name__ == "__main__":
    main()
