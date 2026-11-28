# ตัดแผ่นที่มาพร้อมพื้นหลังโปร่งใสอยู่แล้ว (ใช้ช่อง alpha ของแผ่นโดยตรง ไม่ต้องไหลสีลบพื้น)
# ใช้: python cut_alpha.py <sheet.png> <work_dir> <prefix> <K,Q,R,B,N,P>
import sys, os, json
from collections import deque
import numpy as np
from PIL import Image
sheet, work, prefix, order = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4].split(',')
a = np.asarray(Image.open(sheet).convert('RGBA')).copy()
h, w = a.shape[:2]
m = a[..., 3] > 127
lab = np.zeros((h, w), np.int32); comps = []; n = 0
for sy in range(h):
    for sx in range(w):
        if m[sy, sx] and lab[sy, sx] == 0:
            n += 1; lab[sy, sx] = n; q = deque([(sy, sx)]); c = 0; x0 = x1 = sx; y0 = y1 = sy
            while q:
                y, x = q.popleft(); c += 1
                x0, x1, y0, y1 = min(x0, x), max(x1, x), min(y0, y), max(y1, y)
                for dy, dx in ((1, 0), (-1, 0), (0, 1), (0, -1)):
                    ny, nx = y + dy, x + dx
                    if 0 <= ny < h and 0 <= nx < w and m[ny, nx] and lab[ny, nx] == 0:
                        lab[ny, nx] = n; q.append((ny, nx))
            comps.append((c, n, x0, y0, x1, y1))
comps.sort(reverse=True)
print('kept', [c[0] for c in comps[:len(order)]], 'next', [c[0] for c in comps[len(order):len(order) + 4]])
pieces = sorted(comps[:len(order)], key=lambda c: (0 if (c[3] + c[5]) / 2 < h / 2 else 1, (c[2] + c[4]) / 2))
os.makedirs(work, exist_ok=True)
M = 16
for kind, (c, n, x0, y0, x1, y1) in zip(order, pieces):
    X0, Y0, X1, Y1 = max(0, x0 - M), max(0, y0 - M), min(w, x1 + 1 + M), min(h, y1 + 1 + M)
    out = a[Y0:Y1, X0:X1].copy()
    out[..., 3] = np.where(lab[Y0:Y1, X0:X1] == n, 255, 0)
    Image.fromarray(out, 'RGBA').save(os.path.join(work, f'{prefix}-{kind}.png'))
    print(kind, 'box', (X0, Y0, X1, Y1), 'px', c)
