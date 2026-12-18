"""P5 音符/长按/选中态 参照版 vs 原生版 区域差异统计。

用法：python parity/p5/compare-p5.py
说明：WebView2 在 2498x1521 物理客户区（175% DPI）上报 innerWidth=1428/innerHeight=870，
原生按物理尺寸换算为 1427.43x869.14 CSS，竖直方向存在约 2 物理像素（1 CSS px）的稳定整体偏移；
统计时允许 ±4 物理像素的平移补偿，取最优 dy 后计算区域均值差。
"""
from pathlib import Path
from PIL import Image, ImageChops, ImageStat

HERE = Path(__file__).resolve().parent
BOX = (730, 690, 1050, 1040)  # 覆盖普通音符与长按音符的 320x350 区域
PAIRS = [
    ("note-long", "p5-ref-02-note-long.png", "p5-nat-02-note-long.png"),
    ("selected", "p5-ref-03-selected.png", "p5-nat-03-selected.png"),
]


def diff_stats(a, b):
    d = ImageChops.difference(a, b).convert("L")
    hist = d.histogram()
    total = sum(hist)
    le1 = sum(hist[:2]) / total * 100
    gt24 = sum(hist[25:]) / total * 100
    return sum(ImageStat.Stat(ImageChops.difference(a, b)).mean) / 3, le1, gt24


for name, ra, nb in PAIRS:
    ref = Image.open(HERE / ra).convert("RGB").crop(BOX)
    nat = Image.open(HERE / nb).convert("RGB")
    best = None
    for dy in range(-4, 5):
        crop = nat.crop((BOX[0], BOX[1] + dy, BOX[2], BOX[3] + dy))
        m, le1, gt24 = diff_stats(ref, crop)
        if best is None or m < best[0]:
            best = (m, le1, gt24, dy)
    print(f"{name:10s} meanAbs={best[0]:.2f}  gray<=1={best[1]:.1f}%  gray>24={best[2]:.1f}%  best_dy={best[3]}px(physical)")

# 撤销/重做与选中截图的差异包围盒（用于确认交互生效）
ref_sel = Image.open(HERE / "p5-nat-03-selected.png").convert("RGB")
for other in ["p5-nat-02-note-long.png", "p5-nat-04-undo.png", "p5-nat-05-redo.png"]:
    cur = Image.open(HERE / other).convert("RGB")
    print(f"bbox sel vs {other}: {ImageChops.difference(ref_sel, cur).getbbox()}")