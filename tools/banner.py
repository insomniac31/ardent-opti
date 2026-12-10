"""README banner: logo + title on black, dashboard screenshot on the right."""
from PIL import Image, ImageDraw, ImageFont, ImageFilter

W, H = 1600, 640
F = "/usr/share/fonts/opentype/inter/Inter-%s.otf"
im = Image.new("RGB", (W, H), (0, 0, 0))
d = ImageDraw.Draw(im)
# soft light behind the screenshot
glow = Image.new("L", (W, H), 0)
ImageDraw.Draw(glow).ellipse([820, 60, 1700, 700], fill=60)
im.paste((40, 40, 40), mask=glow.filter(ImageFilter.GaussianBlur(120)))
# logo
k = 1.6
x0, y0 = 90, 150
d.rounded_rectangle([x0, y0, x0 + 64 * k, y0 + 64 * k], radius=14 * k, fill=(0, 0, 0), outline=(60, 60, 60), width=2)
pts = [(32, 10), (52, 52), (43, 52), (32, 28), (21, 52), (12, 52)]
d.polygon([(x0 + px * k, y0 + py * k) for px, py in pts], fill="white")
d.rectangle([x0 + 24 * k, y0 + 38 * k, x0 + 41 * k, y0 + 43 * k], fill="white")
d.rectangle([x0 + 45 * k, y0 + 38 * k, x0 + 54 * k, y0 + 41 * k], fill="white")
d.text((x0, 290), "Ardent Opti", font=ImageFont.truetype(F % "Bold", 82), fill="white")
d.text((x0 + 4, 392), "Plus de FPS. Moins de lag. Un PC au frais.", font=ImageFont.truetype(F % "Regular", 30), fill=(170, 170, 170))
pill = ImageFont.truetype(F % "SemiBold", 22)
x = x0
for label in ["Gratuit", "Windows 10 / 11", "Bêta 0.5"]:
    w = d.textlength(label, font=pill) + 36
    d.rounded_rectangle([x, 462, x + w, 506], radius=22, outline=(70, 70, 70), width=2)
    d.text((x + 18, 484), label, font=pill, fill="white", anchor="lm")
    x += w + 12
# screenshot
shot = Image.open("docs/screens/dash.png").convert("RGB")
sw = 760
shot = shot.resize((sw, int(shot.height * sw / shot.width)), Image.LANCZOS)
frame = Image.new("RGB", (shot.width + 4, shot.height + 4), (55, 55, 55))
frame.paste(shot, (2, 2))
mask = Image.new("L", frame.size, 0)
ImageDraw.Draw(mask).rounded_rectangle([0, 0, frame.width - 1, frame.height - 1], radius=14, fill=255)
im.paste(frame, (W - frame.width - 70, (H - frame.height) // 2 + 10), mask)
im.save("docs/banner.png", optimize=True)
print("ok", im.size)
