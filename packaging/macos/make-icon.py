#!/usr/bin/env python3
# Copyright (c) 2026 Nyx Software, Inc. All rights reserved.
# SPDX-License-Identifier: AGPL-3.0-only OR LicenseRef-Nyx-Commercial
"""The macOS app icon, from artwork to the two files the build ships.

    make-icon.py art  <square artwork.png>   -> packaging/macos/icon-1024.png
    make-icon.py icns                        -> packaging/macos/CodeDistill.icns

"art" puts square artwork on Apple's icon grid: a 1024 canvas with the picture
in an 824 rounded square at its centre and a soft shadow under it. An icon
that fills the whole canvas shows in the Dock larger than every other app's,
with square corners. "icns" packs icon-1024.png into the .icns the bundle
names in Info.plist (CFBundleIconFile). Both files are committed, so a
release build needs neither a Mac nor this script. Needs Pillow.
"""
import sys
from pathlib import Path

from PIL import Image, ImageChops, ImageDraw, ImageFilter

HERE = Path(__file__).resolve().parent
CANVAS, BODY, RADIUS = 1024, 824, 185  # Apple's macOS icon grid


def art(src: str) -> None:
    pic = Image.open(src).convert("RGBA").resize((BODY, BODY), Image.LANCZOS)
    mask = Image.new("L", (BODY * 4, BODY * 4), 0)
    ImageDraw.Draw(mask).rounded_rectangle((0, 0, BODY * 4 - 1, BODY * 4 - 1), RADIUS * 4, fill=255)
    mask = mask.resize((BODY, BODY), Image.LANCZOS)
    off = (CANVAS - BODY) // 2
    shadow = Image.new("RGBA", (CANVAS, CANVAS), (0, 0, 0, 0))
    shadow.paste((0, 0, 0, 110), (off, off + 12), mask)
    out = shadow.filter(ImageFilter.GaussianBlur(14))
    body = Image.new("RGBA", (CANVAS, CANVAS), (0, 0, 0, 0))
    body.paste(pic, (off, off), ImageChops.multiply(mask, pic.getchannel("A")))
    out.alpha_composite(body)
    out.save(HERE / "icon-1024.png")
    print("wrote", HERE / "icon-1024.png")


def icns() -> None:
    im = Image.open(HERE / "icon-1024.png").convert("RGBA")
    im.save(HERE / "CodeDistill.icns", format="ICNS",
            sizes=[(16, 16), (32, 32), (64, 64), (128, 128), (256, 256), (512, 512), (1024, 1024)])
    print("wrote", HERE / "CodeDistill.icns")


if __name__ == "__main__":
    if len(sys.argv) == 3 and sys.argv[1] == "art":
        art(sys.argv[2])
    elif len(sys.argv) == 2 and sys.argv[1] == "icns":
        icns()
    else:
        sys.exit(__doc__)
