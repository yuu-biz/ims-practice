"""Draw one contact sheet per generated deck, in playback order."""

import argparse
from io import BytesIO
from pathlib import Path

from PIL import Image, ImageDraw
from playwright.sync_api import sync_playwright

from capture import serve


def sheet(page, url, output):
    page.goto(url)
    page.evaluate("document.fonts.ready")
    frames = []
    while True:
        frame = Image.open(BytesIO(page.screenshot(type="jpeg", quality=82)))
        frames.append((page.evaluate("location.hash"), frame))
        if page.locator("#next").is_disabled():
            break
        page.keyboard.press("ArrowRight")
    width, height = frames[0][1].size
    cols = 5
    rows = (len(frames) + cols - 1) // cols
    board = Image.new("RGB", (cols * width, rows * (height + 20)), "#ffffff")
    labels = ImageDraw.Draw(board)
    for i, (label, frame) in enumerate(frames):
        x, y = i % cols * width, i // cols * (height + 20)
        board.paste(frame, (x, y))
        labels.text((x + 4, y + height + 2), label, fill="black")
    output.parent.mkdir(parents=True, exist_ok=True)
    board.save(output, quality=86)


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("dist", type=Path)
    cli.add_argument("output", type=Path)
    cli.add_argument("--browser")
    cli.add_argument("--pattern", default="*/*.html")
    args = cli.parse_args()
    with serve(args.dist) as origin, sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=args.browser)
        page = browser.new_page(viewport={"width": 1280, "height": 720},
                                reduced_motion="reduce", device_scale_factor=0.25)
        for deck in sorted(args.dist.glob(args.pattern)):
            name = deck.relative_to(args.dist)
            sheet(page, f"{origin}/{name.as_posix()}", args.output / name.with_suffix(".jpg"))
        browser.close()


if __name__ == "__main__":
    main()
