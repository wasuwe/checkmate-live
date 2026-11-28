# วาดเส้นขอบเพิ่ม (เส้นโค้งผ่านจุดที่ให้ ปลายมน ขอบเรียบ): python stroke.py <work png> <#rrggbb> <width> "x,y x,y ..."
import sys
import numpy as np
from PIL import Image, ImageDraw
path, col, width = sys.argv[1], sys.argv[2], float(sys.argv[3])
pts = [tuple(float(v) for v in p.split(',')) for p in sys.argv[4].split()]
im = Image.open(path).convert('RGBA')
Z = 4
# เส้นโค้ง Catmull-Rom ผ่านทุกจุด
def cr(p0, p1, p2, p3, t):
    return tuple(0.5 * ((2 * p1[i]) + (-p0[i] + p2[i]) * t + (2 * p0[i] - 5 * p1[i] + 4 * p2[i] - p3[i]) * t * t + (-p0[i] + 3 * p1[i] - 3 * p2[i] + p3[i]) * t ** 3) for i in (0, 1))
P = [pts[0]] + pts + [pts[-1]]
curve = []
for i in range(1, len(P) - 2):
    for k in range(20):
        curve.append(cr(P[i - 1], P[i], P[i + 1], P[i + 2], k / 20))
curve.append(pts[-1])
m = Image.new('L', (im.width * Z, im.height * Z), 0)
d = ImageDraw.Draw(m)
r = width * Z / 2
for x, y in curve:
    d.ellipse([x * Z - r, y * Z - r, x * Z + r, y * Z + r], fill=255)
m = m.resize(im.size, Image.LANCZOS)
a = np.asarray(im).astype(np.float64)
f = (np.asarray(m).astype(np.float64) / 255)[..., None]
rgb = np.array([int(col[i:i + 2], 16) for i in (1, 3, 5)], np.float64)
a[..., :3] = a[..., :3] * (1 - f) + rgb * f
Image.fromarray(a.clip(0, 255).astype(np.uint8), 'RGBA').save(path)
print('stroke drawn', len(curve))
