# ย่อภาพกลุ่มตัวหมากที่ตัดแล้ว (cut_group.py) ให้ด้านยาว 640 พิกเซล บันทึกเป็น WebP พื้นโปร่งใส และทำภาพตรวจบนพื้นอ่อน
# ใช้: python install_game.py <cut.png> <out.webp> <preview.png>
import sys
import numpy as np
from PIL import Image
im = Image.open(sys.argv[1]).convert('RGBA')
k = 640 / max(im.size)
small = im.resize((round(im.width * k), round(im.height * k)), Image.LANCZOS)
small.save(sys.argv[2], 'WEBP', quality=90, method=6)
s = Image.new('RGB', im.size, '#f7f2e8'); s.paste(im, (0, 0), im); s.save(sys.argv[3])
print(small.size)
