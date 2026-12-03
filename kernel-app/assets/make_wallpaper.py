# Запуск: python kernel-app/assets/make_wallpaper.py  → пересобирает wallpaper.png (вшивается в KERNEL.exe)
# Чёткие 4K-обои KERNEL из присланной картинки 2000x1125.
# Логотип и линии вентилятора: апскейл маски + жёсткий порог (векторная чёткость краёв),
# текст — заново шрифтом Inter, точки и фон — заново.
import os, sys, numpy as np, cv2
from PIL import Image, ImageDraw, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
SRC = os.path.join(HERE, 'wallpaper-src.webp')   # исходник от kernel
FONTS = os.path.join(HERE, '..', 'fonts')
OUT = sys.argv[1] if len(sys.argv) > 1 else os.path.join(HERE, 'wallpaper.png')
W, H = 3840, 2160
S = W / 2000.0          # масштаб от исходника
SS = 2                  # суперсэмплинг для гладких краёв
BG = 12

src = np.asarray(Image.open(SRC).convert('L')).astype(np.float32)

def up(mask, scale):
    h, w = mask.shape
    return cv2.resize(mask, (round(w * scale), round(h * scale)), interpolation=cv2.INTER_CUBIC)

# --- холст в суперсэмплинге (только яркость, картинка монохромная) ---
CW, CH = W * SS, H * SS
canvas = np.full((CH, CW), BG, np.float32)

# --- точки: сетка 25px только в полосе между линиями (y 398..727 в исходнике) ---
y0, y1 = 398 * S, 727 * S
step = 25 * S
dots = np.zeros((CH, CW), np.uint8)
gx = np.arange(11 * S, W, step)
gy = np.arange(12 * S, H, step)
for y in gy:
    if y0 + 6 < y < y1 - 6:
        for x in gx:
            fx = x / S  # плавное появление точек слева и затухание справа, как в исходнике
            a = min(1.0, max(0.0, (fx - 250) / 300)) * min(1.0, max(0.0, (2000 - fx) / 250))
            if a <= 0.05: continue
            cv2.circle(dots, (int(x * SS * 16), int(y * SS * 16)), int(1.3 * S * SS * 16), int(255 * a), -1, cv2.LINE_AA, 4)
canvas = np.maximum(canvas, BG + dots.astype(np.float32) / 255 * 6)

# --- линии (горизонтальные, разделитель, вентилятор): из исходника, без логотипа и текста ---
d = np.clip(src - BG, 0, None)
d[500:625, 425:1130] = 0          # логотип
tr = d[515:600, 1335:1585]          # текст: убираем только яркие пиксели букв, линии вентилятора за ним остаются
tm = cv2.dilate((tr > 45).astype(np.uint8), np.ones((5, 5), np.uint8)) > 0
tr[tm] = 0
d[d < 2.5] = 0                    # шум сжатия
du = up(d, S * SS)
du = du[:CH, :CW]
peak = 30.0
lines = np.clip((du - 5.0) / 5.0, 0, 1) * peak  # жёсткий край
# горизонтальные линии тоньше и тусклее — у них своя яркость в исходнике
canvas = np.maximum(canvas, BG + lines)

# --- вертикальный разделитель между логотипом и текстом ---
cv2.rectangle(canvas, (round(1305 * S * SS), round(506 * S * SS)), (round(1307.2 * S * SS), round(617 * S * SS)), BG + 26, -1)

# --- логотип ---
lx0, ly0, lx1, ly1 = 425, 500, 1130, 625
lm = np.clip((src[ly0:ly1, lx0:lx1] - BG) / (255 - BG), 0, 1)
lu = up(lm, S * SS)
lu = (lu > 0.5).astype(np.float32)
oy, ox = round(ly0 * S * SS), round(lx0 * S * SS)
h, w = lu.shape
canvas[oy:oy + h, ox:ox + w] = np.maximum(canvas[oy:oy + h, ox:ox + w], lu * 255)

# --- вниз до 4K: края становятся сглаженными ---
img = cv2.resize(canvas, (W, H), interpolation=cv2.INTER_AREA)
img = Image.fromarray(np.clip(img, 0, 255).astype(np.uint8)).convert('RGB')

# --- текст ---
dr = ImageDraw.Draw(img)
right = 1570 * S
link = 't.me/kernel1lab'
f = ImageFont.truetype(os.path.join(FONTS, 'Inter-SemiBold.otf'), 10)
target_w = (1570 - 1348) * S
size = 10
while True:
    f = ImageFont.truetype(os.path.join(FONTS, 'Inter-SemiBold.otf'), size)
    if dr.textlength(link, font=f) >= target_w: break
    size += 1
bb = dr.textbbox((0, 0), link, font=f)
# верх букв «t» и «k» в исходнике ~ y=570
dr.text((right - bb[2], 570 * S - bb[1]), link, font=f, fill=(244, 244, 244))

lab = 'TELEGRAM'
f2 = ImageFont.truetype(os.path.join(FONTS, 'Inter-Medium.otf'), round(14 * S))
track = 0.28 * f2.size
xs = []
x = 0
for ch in lab:
    xs.append(x); x += dr.textlength(ch, font=f2) + track
total = x - track
bb2 = dr.textbbox((0, 0), 'T', font=f2)
sx = right - total
for ch, cx in zip(lab, xs):
    dr.text((sx + cx, 530 * S - bb2[1]), ch, font=f2, fill=(130, 130, 130))

img.convert('L').save(OUT, optimize=True)  # картинка чёрно-белая: оттенки серого вдвое легче RGB
print(OUT, img.size)
