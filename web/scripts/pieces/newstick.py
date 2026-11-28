# เปลี่ยนไม้ม้าที่หักงอเป็นไม้ตรงท่อนเดียว: ทาสีครีมทับไม้เดิมในรูปหลายเหลี่ยม วาดไม้ใหม่จากจุดล่างถึงจุดบน แล้วตัดขอบครีมส่วนเกินของไม้เดิม
# ใช้: python newstick.py <work png> "<polygon ของไม้เดิม>" x0,y0 x1,y1 <y_min> <y_max>
import sys
import numpy as np
from PIL import Image, ImageDraw
path, poly, p0, p1 = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
ymin, ymax = float(sys.argv[5]), float(sys.argv[6])
x0, y0 = [float(v) for v in p0.split(',')]; x1, y1 = [float(v) for v in p1.split(',')]
im = Image.open(path).convert('RGBA'); a = np.asarray(im).astype(np.float64)
h, w = a.shape[:2]
pm = Image.new('L', (w, h), 0)
ImageDraw.Draw(pm).polygon([tuple(float(v) for v in p.split(',')) for p in poly.split()], fill=255)
old = np.asarray(pm) > 0
a[old, :3] = (252, 239, 216)
Z = 4
def line_mask(width):
    m = Image.new('L', (w * Z, h * Z), 0); d = ImageDraw.Draw(m); r = width * Z / 2
    d.line([(x0 * Z, y0 * Z), (x1 * Z, y1 * Z)], fill=255, width=int(round(width * Z)))
    for x, y in ((x0, y0), (x1, y1)): d.ellipse([x * Z - r, y * Z - r, x * Z + r, y * Z + r], fill=255)
    return np.asarray(m.resize((w, h), Image.LANCZOS)).astype(np.float64) / 255
outer, inner = line_mask(15.5), line_mask(8.5)
for col, f in (((85, 49, 10), outer), ((172, 116, 56), inner)):
    a[..., :3] = a[..., :3] * (1 - f[..., None]) + np.array(col, np.float64) * f[..., None]
a[..., 3] = np.where(outer > 0.5, 255, a[..., 3])
# ตัดขอบครีมของไม้เดิมที่อยู่ไกลจากไม้ใหม่
yy, xx = np.mgrid[0:h, 0:w]
dx, dy = x1 - x0, y1 - y0
t = np.clip(((xx - x0) * dx + (yy - y0) * dy) / (dx * dx + dy * dy), 0, 1)
dist = np.hypot(xx - (x0 + t * dx), yy - (y0 + t * dy))
cut = old & (dist > 7.75 + 7) & (yy >= ymin) & (yy <= ymax)
grow = np.zeros((h, w), bool)
# ขอบครีมรอบไม้เดิม (นอกรูปหลายเหลี่ยม) ก็ตัดด้วย: พิกเซลสีครีมในแถบ y เดียวกัน ที่ห่างจากไม้ใหม่และอยู่ใกล้รูปหลายเหลี่ยมเดิม
near_old = np.asarray(Image.fromarray((old * 255).astype(np.uint8)).filter(__import__('PIL.ImageFilter', fromlist=['MaxFilter']).MaxFilter(25))) > 127
s = a[..., :3].sum(axis=2)
cut |= near_old & (dist > 7.75 + 7) & (yy >= ymin) & (yy <= ymax) & (s > 640) & (a[..., 3] > 0)
a[cut, 3] = 0
Image.fromarray(a.clip(0, 255).astype(np.uint8), 'RGBA').save(path)
print('old px', int(old.sum()), 'cut', int(cut.sum()))
