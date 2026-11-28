# ลบเส้นหรือจุดในพื้นที่รูปหลายเหลี่ยม แล้วเติมด้วยสีรอบข้าง (เกลี่ยจากพิกเซลข้างเคียงที่ไม่ถูกลบ)
# ใช้: python inpaint.py <work png> <thr|all> "x,y x,y x,y ..." ["..."]
#   thr  ตัวเลข = ลบเฉพาะพิกเซลที่ความสว่าง (r+g+b) ต่ำกว่าค่านี้, all = ลบทุกพิกเซลในรูปหลายเหลี่ยม
#   รูปหลายเหลี่ยมที่มีจุดเดียว "x,y,r" = วงกลมรัศมี r
import sys
import numpy as np
from PIL import Image, ImageDraw, ImageFilter
path, thr = sys.argv[1], sys.argv[2]
im = Image.open(path).convert('RGBA')
a = np.asarray(im).astype(np.float64)
al = a[..., 3] > 0
pm = Image.new('L', im.size, 0); d = ImageDraw.Draw(pm)
for poly in sys.argv[3:]:
    pts = poly.split()
    if len(pts) == 1:
        x, y, r = [float(v) for v in pts[0].split(',')]
        d.ellipse([x - r, y - r, x + r, y + r], fill=255)
    else:
        d.polygon([tuple(float(v) for v in p.split(',')) for p in pts], fill=255)
poly = np.asarray(pm) > 0
s = a[..., :3].sum(axis=2)
mask = poly & al if thr == 'all' else poly & al & (s < float(thr))
grow = np.asarray(Image.fromarray((mask * 255).astype(np.uint8)).filter(ImageFilter.MaxFilter(5))) > 127
mask = grow & al & (poly if thr == 'all' else np.asarray(Image.fromarray((poly * 255).astype(np.uint8)).filter(ImageFilter.MaxFilter(5))) > 127)
def box(v, r):
    p = np.pad(v, ((r + 1, r), (r + 1, r)), mode='constant')
    c = p.cumsum(0).cumsum(1)
    n = 2 * r + 1
    return c[n:, n:] - c[:-n, n:] - c[n:, :-n] + c[:-n, :-n]
known = al & ~mask
rgb = a[..., :3].copy()
todo = mask.copy()
for it in range(200):
    if not todo.any(): break
    w = box(known.astype(np.float64), 2)
    ok = todo & (w >= 3)
    if not ok.any(): ok = todo & (w > 0)
    if not ok.any(): break
    for c in range(3):
        rgb[..., c][ok] = (box(rgb[..., c] * known, 2)[ok] / w[ok])
    known |= ok; todo &= ~ok
a[..., :3] = rgb
Image.fromarray(a.clip(0, 255).astype(np.uint8), 'RGBA').save(path)
print('inpainted', int(mask.sum()), 'left', int(todo.sum()))
