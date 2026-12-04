"""把 TUI 的 ANSI 渲染结果（cmd/tui-shot 生成的 .ansi）转成 PNG 截图（docs/023）。

用法：python cmd/tui-shot/ansi2png.py [目录]，默认 TMP/uigen/out。
仅本机开发用（Windows 字体路径），不参与构建。

ASCII / 制表符用 Cascadia Mono，中文用 NSimSun，按固定单元格栅格绘制，
保证宽字符占两格、竖线能跨行连接。支持 24 位色、xterm-256 色与反显。
"""

import os
import re
import sys
import unicodedata

from PIL import Image, ImageDraw, ImageFont

ANSI_RE = re.compile(r"\x1b\[([0-9;]*)m")

ASCII_FONT = r"C:\Windows\Fonts\CascadiaMono.ttf"
CJK_FONT = r"C:\Windows\Fonts\simsun.ttc"
CJK_INDEX = 1  # NSimSun

ASCII_SIZE = 20
CJK_SIZE = 24
CELL_W = 12
# 行高要容纳 CJK 字形的完整 ascender+descender（simsun 24px 约 28px 高），
# 否则字形顶部会溢出行框、与上一行文字视觉重叠（2026-12-04 修复）。
LINE_H = 30
BASELINE = 24
PAD = 20

LIGHT_FG = (31, 35, 40)
DARK_FG = (230, 237, 243)
LIGHT_BG = (255, 255, 255)
DARK_BG = (13, 17, 23)

BASE16 = [
    (0, 0, 0), (128, 0, 0), (0, 128, 0), (128, 128, 0),
    (0, 0, 128), (128, 0, 128), (0, 128, 128), (192, 192, 192),
    (128, 128, 128), (255, 0, 0), (0, 255, 0), (255, 255, 0),
    (0, 0, 255), (255, 0, 255), (0, 255, 255), (255, 255, 255),
]


def xterm256(n):
    if n < 16:
        return BASE16[n]
    if n < 232:
        n -= 16
        r, g, b = n // 36, (n % 36) // 6, n % 6
        conv = lambda v: 0 if v == 0 else 55 + v * 40
        return (conv(r), conv(g), conv(b))
    v = 8 + (n - 232) * 10
    return (v, v, v)


def char_width(ch):
    if unicodedata.combining(ch):
        return 0
    return 2 if unicodedata.east_asian_width(ch) in ("W", "F") else 1


def parse_line(line, fg, bg, bold, reverse):
    """把一行拆成 (text, fg, bg, bold, reverse) 片段，并返回结束时的样式。

    与真实终端一致：\x1b[0m 全部复位（包括背景），样式状态跨行延续。
    （曾为绕过 lipgloss 内层 0m 保留背景而加了 keep_bg，但副作用是行尾未清
    背景时整行空白继承上一段背景色、画出横贯的色块，2026-12-04 去掉。）
    """
    runs = []
    pos = 0
    for m in ANSI_RE.finditer(line):
        if m.start() > pos:
            runs.append((line[pos:m.start()], fg, bg, bold, reverse))
        codes = [int(c) for c in m.group(1).split(";") if c != ""]
        i = 0
        while i < len(codes):
            c = codes[i]
            if c == 0:
                fg, bg, bold, reverse = None, None, False, False
            elif c == 1:
                bold = True
            elif c == 22:
                bold = False
            elif c == 7:
                reverse = True
            elif c == 27:
                reverse = False
            elif c == 39:
                fg = None
            elif c == 49:
                bg = None
            elif c in (38, 48):
                if i + 1 < len(codes) and codes[i + 1] == 2 and i + 4 < len(codes):
                    color = (codes[i + 2], codes[i + 3], codes[i + 4])
                    i += 4
                    if c == 38:
                        fg = color
                    else:
                        bg = color
                elif i + 1 < len(codes) and codes[i + 1] == 5 and i + 2 < len(codes):
                    color = xterm256(codes[i + 2])
                    i += 2
                    if c == 38:
                        fg = color
                    else:
                        bg = color
            i += 1
        pos = m.end()
    if pos < len(line):
        runs.append((line[pos:], fg, bg, bold, reverse))
    return runs, fg, bg, bold, reverse


def render(ansi_path, png_path, dark):
    with open(ansi_path, "r", encoding="utf-8") as f:
        text = f.read().replace("\r\n", "\n").rstrip("\n")
    lines = text.split("\n")

    default_fg = DARK_FG if dark else LIGHT_FG
    page_bg = DARK_BG if dark else LIGHT_BG

    fg = None
    bg = None
    bold = False
    reverse = False
    parsed = []
    max_cells = 0
    for line in lines:
        runs, fg, bg, bold, reverse = parse_line(line, fg, bg, bold, reverse)
        parsed.append(runs)
        cells = sum(char_width(ch) for run in runs for ch in run[0])
        max_cells = max(max_cells, cells)

    width = PAD * 2 + max_cells * CELL_W
    height = PAD * 2 + len(parsed) * LINE_H

    img = Image.new("RGB", (width, height), page_bg)
    draw = ImageDraw.Draw(img)
    ascii_font = ImageFont.truetype(ASCII_FONT, ASCII_SIZE)
    cjk_font = ImageFont.truetype(CJK_FONT, CJK_SIZE, index=CJK_INDEX)

    y = PAD
    for runs in parsed:
        x = PAD
        for content, rfg, rbg, rbold, rreverse in runs:
            if not content:
                continue
            cells = sum(char_width(ch) for ch in content)
            fg_color = rfg if rfg is not None else default_fg
            bg_color = rbg if rbg is not None else page_bg
            if rreverse:
                fg_color, bg_color = bg_color, fg_color
            if rbg is not None or rreverse:
                draw.rectangle(
                    [x, y, x + cells * CELL_W - 1, y + LINE_H - 1], fill=bg_color
                )
            for ch in content:
                w = char_width(ch)
                if w == 0:
                    continue
                font = cjk_font if w == 2 else ascii_font
                draw.text(
                    (x, y + BASELINE),
                    ch,
                    font=font,
                    fill=fg_color,
                    anchor="ls",
                    stroke_width=1 if rbold else 0,
                    stroke_fill=fg_color,
                )
                x += w * CELL_W
        y += LINE_H

    img.save(png_path)
    print(f"{png_path}: {width}x{height}, {len(parsed)} lines")


def main():
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join("TMP", "uigen", "out")
    dark_names = {"02-main-dark", "10-variety-dark", "13-media-dark"}
    for name in sorted(os.listdir(out)):
        if not name.endswith(".ansi"):
            continue
        base = name[: -len(".ansi")]
        render(
            os.path.join(out, name),
            os.path.join(out, base + ".png"),
            dark=base in dark_names,
        )


if __name__ == "__main__":
    sys.exit(main())
