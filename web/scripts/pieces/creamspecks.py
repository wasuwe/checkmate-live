# เก็บจุดและเส้นประเล็ก ๆ ที่ลอยอยู่ในพื้นสีครีมของขอบสติกเกอร์ (เศษเส้นที่เหลือจากการลบพื้นหลัง)
# ก้อนสีที่ไม่ใช่ครีม ขนาดไม่เกิน max และถูกล้อมด้วยสีครีมทั้งหมด -> ทาสีครีม
# ใช้: python creamspecks.py <prefix-K> <max_area> [x0,y0,x1,y1 ...]   (ไม่ใส่กรอบ = ทั้งตัว ใช้กับตัวละครที่ไม่มีสีครีมเท่านั้น)
import sys, os
from collections import deque
import numpy as np
from PIL import Image, ImageFilter
name, cap = sys.argv[1], int(sys.argv[2])
path = os.path.join('work', name + '.png')
a = np.asarray(Image.open(path).convert('RGBA')).copy()
rgb = a[..., :3].astype(np.float32); al = a[..., 3] > 0
h, w = al.shape
def ero(m, r): return np.asarray(Image.fromarray((m * 255).astype(np.uint8)).filter(ImageFilter.MinFilter(2 * r + 1))) > 127
def dil(m, r): return np.asarray(Image.fromarray((m * 255).astype(np.uint8)).filter(ImageFilter.MaxFilter(2 * r + 1))) > 127
band = al & ~ero(al, 6)
light = band & (rgb[..., 0] > 228) & (rgb[..., 1] > 208) & (rgb[..., 2] > 150)
cream = np.median(rgb[light], axis=0) if light.sum() > 200 else np.array([253.0, 241.0, 216.0])
isc = al & (np.sqrt(((rgb - cream) ** 2).sum(axis=2)) < 38)
zone = np.zeros((h, w), bool)
boxes = [[int(v) for v in b.split(',')] for b in sys.argv[3:]]
if boxes:
    for x0, y0, x1, y1 in boxes: zone[y0:y1, x0:x1] = True
else:
    zone[:] = True
cand = al & ~isc & zone
seen = np.zeros((h, w), bool); kill = np.zeros((h, w), bool); n = 0
for sy, sx in zip(*np.where(cand)):
    if seen[sy, sx]: continue
    q = deque([(sy, sx)]); seen[sy, sx] = True; pts = []
    big = False
    while q:
        y, x = q.popleft(); pts.append((y, x))
        if len(pts) > cap: big = True
        for dy in (-1, 0, 1):
            for dx in (-1, 0, 1):
                ny, nx = y + dy, x + dx
                if 0 <= ny < h and 0 <= nx < w and al[ny, nx] and not isc[ny, nx] and not seen[ny, nx]:
                    seen[ny, nx] = True; q.append((ny, nx))
    if big: continue
    ys = [p[0] for p in pts]; xs = [p[1] for p in pts]
    if any(not zone[y, x] for y, x in pts): continue
    y0, y1, x0, x1 = max(0, min(ys) - 3), min(h, max(ys) + 4), max(0, min(xs) - 3), min(w, max(xs) + 4)
    if not al[y0:y1, x0:x1].all(): continue          # ติดขอบนอกของสติกเกอร์ ไม่ใช่จุดลอย
    for y, x in pts: kill[y, x] = True
    n += 1
kill = dil(kill, 1) & al
a[kill, :3] = cream.astype(np.uint8)
Image.fromarray(a, 'RGBA').save(path)
print(name, 'cream', cream.astype(int), 'specks', n, 'px', int(kill.sum()))
