"""P4 黄金截图 vs 原生截图 对比工具（PIL）：区域误差统计、像素采样、裁剪拼图。

用法：python compare-p4.py [stats|probe|crop ...]
"""
import sys
from PIL import Image, ImageChops, ImageStat, ImageDraw

GOLD = r"E:\000 app\RB_editer\native\parity\golden\01-main-default.png"
NAT = r"E:\000 app\RB_editer\native\parity\p4\01-main-default.png"
OUT = r"E:\000 app\RB_editer\native\parity\p4"

REGIONS = {
    "menubar": (0, 0, 2498, 81),
    "toolbar": (0, 81, 438, 1521),
    "stage_top": (438, 81, 2498, 300),
    "field_main": (438, 300, 2498, 1360),
    "legend": (438, 1360, 2498, 1420),
    "transport": (438, 1420, 2498, 1521),
    "side_red": (599, 81, 1439, 300),
    "side_blue": (1588, 81, 2428, 300),
    "wavecol": (1439, 160, 1588, 1360),
}


def load():
    g = Image.open(GOLD).convert("RGB")
    n = Image.open(NAT).convert("RGB")
    return g, n


def diff_img(g, n):
    return ImageChops.difference(g, n)


def stats():
    g, n = load()
    print("size", g.size, n.size)
    for name, box in REGIONS.items():
        d = diff_img(g.crop(box), n.crop(box))
        st = ImageStat.Stat(d)
        mean = sum(st.mean) / 3
        # 像素完全一致比例
        hist = d.convert("L").histogram()
        same = sum(hist[:2])
        tot = sum(hist)
        big = sum(hist[24:])
        print(f"{name:10s} meanAbs={mean:6.2f}  same={same/tot*100:5.1f}%  >24={big/tot*100:5.1f}%")


def probe():
    g, n = load()
    pts = [
        ("menubar_bg", 700, 20), ("menubar_grad_top", 900, 2), ("menubar_border", 700, 80),
        ("tb_bg", 220, 300), ("tb_card_bg", 200, 250), ("tb_card_border", 24, 400),
        ("tb_quant_selected", 50, 210), ("tb_quant_unsel", 95, 170),
        ("tb_seg_box", 200, 560), ("tb_seg_selected", 300, 365),
        ("tb_mini_btn", 200, 680), ("tb_foot_bg", 220, 1480),
        ("stage_far", 2450, 100), ("stage_mid", 1200, 500), ("stage_top_left", 900, 140),
        ("field_bg_red", 800, 500), ("topgroup_red", 640, 400), ("topgroup_red2", 760, 400),
        ("field_bg_red2", 900, 400), ("ruler_bg", 500, 400), ("wavecol_bg", 1500, 400),
        ("side_head_red", 700, 120), ("side_head_blue", 1650, 120),
        ("side_lane_red", 640, 160), ("side_lane_red0", 660, 160),
        ("judge_line", 600, 1278), ("grid_line_v", 1094, 500),
        ("legend_bg", 1200, 1400), ("transport_bg", 1600, 1480),
        ("seek_track_mid", 1300, 1465), ("seek_track_fill", 1300, 1455),
        ("vol_fill", 200, 1238), ("vol_thumb", 307, 1238),
        ("play_btn_center", 495, 1465), ("play_btn_edge", 475, 1440),
        ("wave_col_bg2", 1460, 800),
    ]
    for name, x, y in pts:
        print(f"{name:18s} @({x:4d},{y:4d}) gold={g.getpixel((x,y))} nat={n.getpixel((x,y))}")


def crop(name, x, y, w, h, scale=2):
    g, n = load()
    box = (x, y, x + w, y + h)
    gc = g.crop(box)
    nc = n.crop(box)
    if scale != 1:
        gc = gc.resize((w * scale, h * scale), Image.NEAREST)
        nc = nc.resize((w * scale, h * scale), Image.NEAREST)
    gap = 6
    canvas = Image.new("RGB", (gc.width, gc.height * 2 + gap), (255, 0, 255))
    canvas.paste(gc, (0, 0))
    canvas.paste(nc, (0, gc.height + gap))
    path = f"{OUT}\\cmp_{name}.png"
    canvas.save(path)
    print("saved", path, canvas.size)


if __name__ == "__main__":
    cmd = sys.argv[1] if len(sys.argv) > 1 else "stats"
    if cmd == "stats":
        stats()
    elif cmd == "probe":
        probe()
    elif cmd == "crop":
        crop(sys.argv[2], int(sys.argv[3]), int(sys.argv[4]), int(sys.argv[5]), int(sys.argv[6]), int(sys.argv[7]) if len(sys.argv) > 7 else 2)