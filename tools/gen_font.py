"""日本語グリフの SDF アトラスを生成する。

使い方:
    python tools/gen_font.py <NotoSerifCJK-SemiBold.ttc> data/charset_extra.txt data/

収録文字: JIS X 0208 の 1〜5 区（記号・英数・かな）と第 1 水準漢字（16〜47 区）、
および日本語訳に使われている第 2 水準漢字など（data/charset_extra.txt）。
ゲームの元フォントにすでにある文字（EXISTING）は除く。

出力:
    data/jp_alpha.zlib  4096x4096 の 8bit アルファ (左上 1024x1024 は空 = 元の英字用)
    data/jp_glyphs.bin  グリフ表 (uint32 code, float x, y, w, h, ox, oy, advance) x N

ゲームの fonts/default は SDF フォント (縁 = 128, 傾き約 19.3/px, 基準線 47px) なので、
それに合わせて 8 倍で描画し距離変換してから縮小している。
"""
import struct
import sys
import zlib

import numpy as np
from PIL import Image, ImageDraw, ImageFont
from scipy.ndimage import distance_transform_edt

FONT_PATH, EXTRA, OUTDIR = sys.argv[1], sys.argv[2], sys.argv[3].rstrip('/\\')
E = 46.0         # 全角の大きさ (px)
S = 8            # スーパーサンプリング倍率
K = 19.3         # SDF の傾き (1px あたり)
PAD = 3          # 矩形のインク周り余白
GAP = 3          # アトラス上の矩形間隔
TEX = 4096
LATIN = 1024     # 左上の英字領域 (パッチ時に元のテクスチャから埋める)
BASELINE = 47.0

# 元フォント (fonts/default) に収録済みの文字
EXISTING = {0xa2, 0xa3, 0xa7, 0xa8, 0xac, 0xb0, 0xb1, 0xb4, 0xb6, 0xd7, 0xf7,
            0x2015, 0x2018, 0x2019, 0x201c, 0x201d, 0x2020, 0x2021, 0x2026, 0x2030}


def build_charset():
    cs = set(open(EXTRA, encoding='utf-8').read().strip())
    for r1 in list(range(0xA1, 0xA6)) + list(range(0xB0, 0xD0)):
        for r2 in range(0xA1, 0xFF):
            try:
                cs.add(bytes([r1, r2]).decode('euc_jp'))
            except UnicodeDecodeError:
                pass
    return sorted(c for c in cs if ord(c) not in EXISTING)


chars = build_charset()
font = ImageFont.truetype(FONT_PATH, int(E * S), index=0)
atlas = np.zeros((TEX, TEX), np.uint8)


def sdf_glyph(ch):
    bbox = font.getbbox(ch, anchor='ls')
    adv = font.getlength(ch) / S
    if bbox[2] <= bbox[0] or bbox[3] <= bbox[1]:
        return None, adv
    l, t, r, b = bbox
    L = int(np.floor(l / S)) - PAD
    T = int(np.floor(t / S)) - PAD
    R = int(np.ceil(r / S)) + PAD
    B = int(np.ceil(b / S)) + PAD
    w, h = R - L, B - T
    img = Image.new('L', (w * S, h * S), 0)
    ImageDraw.Draw(img).text((-L * S, -T * S), ch, font=font, fill=255, anchor='ls')
    m = np.array(img) >= 128
    sd = (distance_transform_edt(m) - distance_transform_edt(~m)) / S
    sd = sd.reshape(h, S, w, S).mean(axis=(1, 3))
    v = np.clip(128 + sd * K, 0, 255).round().astype(np.uint8)
    return (L, T, w, h, v), adv


cx, cy, shelf_h = LATIN + GAP, GAP, 0
recs = []
for ch in chars:
    g, adv = sdf_glyph(ch)
    if g is None:
        recs.append((ord(ch), 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, adv))
        continue
    L, T, w, h, v = g
    if cx + w + GAP > TEX:
        cx = (LATIN + GAP) if cy + shelf_h + GAP < LATIN else GAP
        cy += shelf_h + GAP
        shelf_h = 0
        if cy < LATIN and cx < LATIN:
            cx = LATIN + GAP
    if cy + h > TEX:
        raise SystemExit('atlas full')
    if cy < LATIN and cy + h >= LATIN and cx < LATIN:
        cx = LATIN + GAP
    atlas[cy:cy + h, cx:cx + w] = v
    recs.append((ord(ch), float(cx), float(cy), float(w), float(h), float(L), BASELINE + T, adv))
    cx += w + GAP
    shelf_h = max(shelf_h, h)

atlas[:LATIN, :LATIN] = 0
open(OUTDIR + '/jp_alpha.zlib', 'wb').write(zlib.compress(atlas.tobytes(), 9))
open(OUTDIR + '/jp_glyphs.bin', 'wb').write(b''.join(struct.pack('<Ifffffff', *r) for r in recs))
print('glyphs:', len(recs), 'atlas height used:', cy + shelf_h)
