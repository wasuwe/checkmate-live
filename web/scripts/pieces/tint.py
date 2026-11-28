# เปลี่ยนสีเนื้อของส่วนหนึ่ง (เช่นมือที่ซีดกว่าตัว) ให้เป็นสีที่กำหนด คงแสงเงาเดิมไว้: python tint.py <work png> <#rrggbb> x,y [x,y ...]
import sys
from collections import deque
import numpy as np
from PIL import Image
path, col = sys.argv[1], sys.argv[2]
tgt = np.array([int(col[i:i + 2], 16) for i in (1, 3, 5)], np.float64)
a = np.asarray(Image.open(path).convert('RGBA')).astype(np.float64)
rgb = a[..., :3]; al = a[..., 3] > 0; s = rgb.sum(axis=2); h, w = s.shape
for seed in sys.argv[3:]:
    x, y = [int(v) for v in seed.split(',')]
    ok = al & (s >= 520)
    seen = np.zeros((h, w), bool); seen[y, x] = True; q = deque([(y, x)])
    while q:
        cy, cx = q.popleft()
        for dy, dx in ((1, 0), (-1, 0), (0, 1), (0, -1)):
            ny, nx = cy + dy, cx + dx
            if 0 <= ny < h and 0 <= nx < w and ok[ny, nx] and not seen[ny, nx]:
                seen[ny, nx] = True; q.append((ny, nx))
    med = np.median(rgb[seen], axis=0)
    rgb[seen] = np.clip(rgb[seen] / med * tgt, 0, 255)
    print('seed', (x, y), 'pixels', int(seen.sum()), 'was', med.astype(int))
a[..., :3] = rgb
Image.fromarray(a.clip(0, 255).astype(np.uint8), 'RGBA').save(path)
