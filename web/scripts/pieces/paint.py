# ทาสีทับพิกเซลในรูปหลายเหลี่ยม (เฉพาะช่วงความสว่างที่กำหนด): python paint.py <work png> <#rrggbb|cream> <min_s> <max_s> "x,y ..." | "x,y,r"
import sys
import numpy as np
from PIL import Image, ImageDraw
path, col, lo, hi = sys.argv[1], sys.argv[2], float(sys.argv[3]), float(sys.argv[4])
im = Image.open(path).convert('RGBA'); a = np.asarray(im).copy()
pm = Image.new('L', im.size, 0); d = ImageDraw.Draw(pm)
for poly in sys.argv[5:]:
    pts = poly.split()
    if len(pts) == 1:
        x, y, r = [float(v) for v in pts[0].split(',')]; d.ellipse([x - r, y - r, x + r, y + r], fill=255)
    else:
        d.polygon([tuple(float(v) for v in p.split(',')) for p in pts], fill=255)
s = a[..., :3].astype(int).sum(axis=2)
m = (np.asarray(pm) > 0) & (a[..., 3] > 0) & (s >= lo) & (s <= hi)
rgb = (253, 241, 216) if col == 'cream' else tuple(int(col[i:i + 2], 16) for i in (1, 3, 5))
a[m, :3] = rgb
Image.fromarray(a, 'RGBA').save(path); print('painted', int(m.sum()))
