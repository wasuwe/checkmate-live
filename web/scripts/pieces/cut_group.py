# ตัดกลุ่มตัวหมากออกจากภาพที่พื้นเป็นสีเรียบสีเดียว: เก็บก้อนที่ไม่ใช่สีพื้นซึ่งอยู่กลางภาพ เติมรู หดขอบทิ้งริมที่เปื้อนสีพื้น ทำขอบนุ่ม
# ใช้: python cut_group.py <in> <out.png> [tol=70] [shrink=2] [all]
import sys
import numpy as np
from PIL import Image, ImageFilter, ImageDraw
src, out = sys.argv[1], sys.argv[2]
tol = float(sys.argv[3]) if len(sys.argv) > 3 else 70
shrink = int(sys.argv[4]) if len(sys.argv) > 4 else 2
im = Image.open(src).convert('RGBA')
a = np.asarray(im).astype(np.float32)
h, w = a.shape[:2]
p = 14
samp = np.concatenate([a[:p, :p, :3].reshape(-1, 3), a[:p, -p:, :3].reshape(-1, 3), a[-p:, :p, :3].reshape(-1, 3), a[-p:, -p:, :3].reshape(-1, 3)])
bg = np.median(samp, axis=0)
dist = np.sqrt(((a[..., :3] - bg) ** 2).sum(-1))
fg = dist > tol
mask = Image.fromarray((fg * 255).astype(np.uint8)).copy()
cy, cx = h // 2, w // 2
seed = None
for r in range(0, min(h, w) // 3, 2):
    for dx, dy in ((0, 0), (r, 0), (-r, 0), (0, r), (0, -r)):
        if fg[cy + dy, cx + dx]:
            seed = (cx + dx, cy + dy); break
    if seed: break
ImageDraw.floodfill(mask, seed, 128)
grp = np.asarray(mask) == 128
solid = Image.fromarray((grp * 255).astype(np.uint8)).copy()
padded = Image.new('L', (w + 2, h + 2), 0); padded.paste(solid, (1, 1))
ImageDraw.floodfill(padded, (0, 0), 128)
m = np.asarray(padded)[1:-1, 1:-1] != 128
ys, xs = np.where(m)
print('bg', bg.astype(int), 'group', int(m.sum()), 'of', int(fg.sum()), 'box', xs.min(), ys.min(), xs.max(), ys.max())
# สติกเกอร์ไม่มีรู: ช่องสีพื้นที่ถูกล้อมไว้ (ระหว่างตัวหมาก) ทาเป็นสีครีมของขอบ รวมริมที่เปื้อนสีพื้นรอบช่องนั้น
M = Image.fromarray((m * 255).astype(np.uint8)).copy()
band = m & ~(np.asarray(M.filter(ImageFilter.MinFilter(13))) > 127)
rgb = a[..., :3]
light = band & (rgb[..., 0] > 225) & (rgb[..., 1] > 205) & (rgb[..., 2] > 150)
cream = np.median(rgb[light], axis=0) if light.sum() > 200 else np.array([252.0, 236.0, 204.0])
holes = m & ~fg
if holes.any():
    grown = np.asarray(Image.fromarray((holes * 255).astype(np.uint8)).copy().filter(ImageFilter.MaxFilter(15))) > 127
    # ริมที่เปื้อน: สีที่ช่องสีเด่นของพื้น (เช่น เขียว) นำช่องอื่นชัดเจน รวมเฉดเข้มของสีพื้นด้วย
    k = int(np.argmax(bg))
    others = np.delete(rgb, k, axis=2).max(-1)
    stained = grown & ((rgb[..., k] - others > 10) | (dist < 150))
    if len(sys.argv) > 5 and sys.argv[5] == 'all':      # ตัวหมากไม่มีสีตระกูลเดียวกับพื้นเลย: ล้างสีนั้นทั้งภาพ
        wide = np.asarray(Image.fromarray(((rgb[..., k] - others > 10) & m).astype(np.uint8) * 255).copy().filter(ImageFilter.MaxFilter(5))) > 127
        stained |= wide & ((rgb[..., k] - others > 4) | (dist < 150))
    rgb[stained | holes] = cream
    im = Image.fromarray(np.dstack([rgb, a[..., 3]]).clip(0, 255).astype(np.uint8), 'RGBA')
    print('holes', int(holes.sum()), 'cream', cream.astype(int))
alpha = M.filter(ImageFilter.MinFilter(2 * shrink + 1)).filter(ImageFilter.GaussianBlur(0.8))
res = im.copy(); res.putalpha(alpha)
box = alpha.point(lambda v: 255 if v > 8 else 0).getbbox()
res.crop((max(0, box[0]-4), max(0, box[1]-4), min(w, box[2]+4), min(h, box[3]+4))).save(out)
