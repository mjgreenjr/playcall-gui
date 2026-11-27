#!/usr/bin/env python3
"""Render the app icon's PNG and Windows .ico from its two SVGs.

icon.svg (the scoreboard) is used from 32 px up and icon-small.svg (the score
alone, which stays readable) below that. Run after changing either one and
commit the results. Needs rsvg-convert and Pillow.

Run: python3 -P tools/make_icon.py
"""
import io
import pathlib
import subprocess

from PIL import Image

DIR = pathlib.Path(__file__).resolve().parent.parent / "cmd" / "playcall-gui" / "icon"
SMALL = (16, 20, 24)  # 16 px at 100, 125 and 150 percent display scaling
LARGE = (32, 40, 48, 64, 128, 256)


def render(name, size):
    png = subprocess.run(["rsvg-convert", "-w", str(size), "-h", str(size), str(DIR / name)],
                         check=True, capture_output=True).stdout
    return Image.open(io.BytesIO(png)).convert("RGBA")


def main():
    images = [render("icon-small.svg", s) for s in SMALL] + [render("icon.svg", s) for s in LARGE]
    images[-1].save(DIR / "icon.png")
    images[-1].save(DIR / "icon.ico", format="ICO", sizes=[i.size for i in images], append_images=images[:-1])
    ico = Image.open(DIR / "icon.ico")
    for want in images:
        if ico.ico.getimage(want.size).convert("RGBA").tobytes() != want.tobytes():
            raise SystemExit(f"icon.ico: the {want.size[0]} px image is not the one rendered")
    print("wrote icon.png and icon.ico with sizes", ", ".join(str(i.size[0]) for i in images))


if __name__ == "__main__":
    main()
