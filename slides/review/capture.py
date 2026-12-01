"""Capture deck evidence locally. Requires Python Playwright and Pillow.

Pass a generated DIST directory and an OUTPUT directory. --matrix also
captures bilingual compositions at four sizes, a signal in flight and the
result of interrupting it. See --help for the baseline Book illustration.
"""

import argparse
from contextlib import contextmanager
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from io import BytesIO
from pathlib import Path
from threading import Thread
from urllib.parse import quote

from PIL import Image, ImageDraw
from playwright.sync_api import expect, sync_playwright


SCENES = [
    ("nonce", "04-registration", "challenge/store"),
    ("routes", "04-registration", "routes/path"),
    ("rollback", "05-call", "rollback/restored"),
]
SIZES = [(1920, 1080), (1280, 720), (640, 360), (390, 844)]
VISIBLE = "#stage > .slide:not([hidden])"


@contextmanager
def serve(directory):
    handler = partial(SimpleHTTPRequestHandler, directory=directory)
    with ThreadingHTTPServer(("127.0.0.1", 0), handler) as server:
        worker = Thread(target=server.serve_forever, daemon=True)
        worker.start()
        try:
            yield f"http://127.0.0.1:{server.server_port}"
        finally:
            server.shutdown()
            worker.join()


def open_stop(page, url, anchor):
    page.goto(f"{url}#{anchor}")
    page.evaluate("document.fonts.ready")
    assert page.evaluate("location.hash.slice(1)") == anchor, anchor
    step_id = anchor.split("/")[1]
    assert page.locator(f'{VISIBLE} [data-step="{step_id}"]:visible').count(), anchor


def sheet(cells, columns, filename, cell_width=420, cell_height=235):
    rows = (len(cells) + columns - 1) // columns
    output = Image.new("RGB", (columns * cell_width, rows * (cell_height + 24)), "white")
    painter = ImageDraw.Draw(output)
    for i, (label, screenshot) in enumerate(cells):
        image = Image.open(BytesIO(screenshot)).convert("RGB")
        image.thumbnail((cell_width, cell_height), Image.Resampling.LANCZOS)
        x = (i % columns) * cell_width
        y = (i // columns) * (cell_height + 24)
        painter.text((x + 5, y + 4), label, fill="black")
        output.paste(image, (x, y + 24))
    output.save(filename)


def inspect_sizes(page, origin, output):
    for name, deck, anchor in SCENES:
        cells = []
        for width, height in SIZES:
            page.set_viewport_size({"width": width, "height": height})
            for language in ("ja", "en"):
                open_stop(page, f"{origin}/{language}/{deck}.html", anchor)
                overflow = page.evaluate("document.documentElement.scrollWidth - innerWidth")
                assert overflow <= 1, (name, language, width, overflow)
                cells.append((f"{language}  {width} x {height}", page.screenshot()))
        sheet(cells, 2, output / f"{name}-sizes.png")


def capture_storyboards(page, origin, output):
    page.set_viewport_size({"width": 1280, "height": 720})
    collections = {
        "nonce": ("04-registration", ["challenge/nonce", "challenge/store", "challenge/challenge-401", "accept/compare"]),
        "routes": ("04-registration", ["routes/register", "routes/path", "routes/service-route", "routes/both"]),
        "rollback": ("05-call", ["rollback/agreed", "rollback/offered", "rollback/restored", "rollback/forwarded"]),
    }
    for name, (deck, anchors) in collections.items():
        cells = []
        for anchor in anchors:
            open_stop(page, f"{origin}/ja/{deck}.html", anchor)
            cells.append((anchor, page.screenshot()))
        sheet(cells, 2, output / f"{name}-stops.png", 560, 315)
    cells = []
    for deck, anchor in [("04-registration", "overview/settled"),
                         ("09-volte", "precondition/ready"),
                         ("10-interconnect", "sms/match")]:
        open_stop(page, f"{origin}/ja/{deck}.html", anchor)
        cells.append((f"{deck}  /  {anchor}", page.screenshot()))
    sheet(cells, 3, output / "other-scenes.png", 500, 281)


def capture_book(page, book, output):
    files = ["04-registration.challenge.store.svg", "04-registration.routes.path.svg",
             "05-call.rollback.forwarded.svg"]
    with serve(book) as origin:
        cells = []
        for filename in files:
            for language, width in [("ja", 390), ("en", 390), ("ja", 720), ("en", 720)]:
                page.set_viewport_size({"width": width, "height": 900})
                url = f"{origin}/{language}/figures/{filename}"
                page.set_content(f'<style>body{{margin:0}}img{{width:100%;display:block}}</style><img src="{url}">')
                image = page.locator("img")
                assert image.evaluate("async el => {await el.decode(); return el.naturalWidth > 0}")
                cells.append((f"{filename}  /  {language}  {width}", image.screenshot()))
        sheet(cells, 4, output / "book-sizes.png", 330, 285)


def stopped_state(page):
    # A compositor can rasterize glyph edges differently after a transition.
    # Compare the content, geometry and final emphasis actually visible.
    return page.locator(VISIBLE).evaluate("""slide => ({
        hash: location.hash,
        text: slide.innerText,
        camera: slide.querySelector('svg.diagram').getAttribute('viewBox'),
        parts: Array.from(slide.querySelectorAll('.node,.event,.interior'), item => [
            item.dataset.id, item.dataset.state, item.getAttribute('transform')
        ]),
        transient: slide.querySelectorAll('.traveller,.opening,.pending,.ghost').length
    })""")


def inspect_controls(browser, origin, output):
    page = browser.new_page(viewport={"width": 1280, "height": 720})
    page.clock.install()
    url = f"{origin}/en/04-registration.html"
    open_stop(page, url, "challenge/assign")
    assert page.locator("#play").get_attribute("aria-pressed") == "false"
    page.clock.pause_at(page.evaluate("new Date(Date.now()+1000).toISOString()"))
    page.keyboard.press("ArrowRight")
    page.clock.run_for(200)
    assert page.locator(".traveller").count() == 1
    page.screenshot(path=output / "in-flight.png")
    page.emulate_media(reduced_motion="reduce")
    expect(page.locator("#motion")).to_have_attribute("aria-pressed", "true")
    assert page.locator(".traveller").count() == 0
    assert page.locator("#motion").get_attribute("aria-pressed") == "true"
    assert page.url.endswith("#challenge/maa")
    stopped = stopped_state(page)
    page.reload()
    page.clock.run_for(100)
    assert stopped_state(page) == stopped, "OS motion change and reload disagree"
    page.emulate_media(reduced_motion="no-preference")
    page.clock.run_for(50)
    page.keyboard.press("ArrowRight")
    page.keyboard.press("ArrowLeft")
    page.clock.run_for(3000)
    assert page.url.endswith("#challenge/maa")
    assert page.locator(".traveller,.opening,.pending,.ghost").count() == 0
    page.keyboard.press("p")
    assert page.locator("#play").get_attribute("aria-pressed") == "true"
    open_stop(page, url, "routes/path")
    assert page.locator("#play").get_attribute("aria-pressed") == "false"
    page.locator("#translation").click()
    assert page.url.endswith("/ja/04-registration.html#routes/path")
    page.locator("#steps button").last.click()
    assert page.url.endswith("#routes/both")
    assert page.locator('#steps button[aria-current="step"]').evaluate("el => el === document.activeElement")
    page.locator("#jump").focus()
    page.keyboard.press("ArrowDown")
    assert page.evaluate("document.activeElement.id") == "jump"
    page.locator("#jump").blur()
    page.keyboard.press("End")
    assert page.locator("#next").is_disabled()
    page.keyboard.press("Home")
    assert page.locator("#prev").is_disabled()
    for _, deck, anchor in SCENES:
        for language in ("ja", "en"):
            open_stop(page, f"{origin}/{language}/{deck}.html", anchor)
            stopped = stopped_state(page)
            page.locator("#replay").click()
            page.clock.run_for(6000)
            assert stopped_state(page) == stopped, (anchor, "replay")
            page.emulate_media(reduced_motion="reduce")
            expect(page.locator("#replay")).to_be_disabled()
            page.keyboard.press("ArrowLeft")
            page.keyboard.press("ArrowRight")
            assert stopped_state(page) == stopped, (anchor, "reduced motion")
            page.emulate_media(reduced_motion="no-preference")
            expect(page.locator("#replay")).to_be_enabled()
    page.close()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("dist", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--browser")
    parser.add_argument("--matrix", action="store_true")
    parser.add_argument("--storyboards", action="store_true")
    parser.add_argument("--book", type=Path, help="root of generated ja/en figure directories")
    parser.add_argument("--rollback-book", type=Path,
                        help="use the earlier Book SVG in a build predating the rollback scene")
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)

    with sync_playwright() as playwright, serve(args.dist) as origin:
        browser = playwright.chromium.launch(executable_path=args.browser)
        page = browser.new_page(viewport={"width": 1280, "height": 720})
        for name, deck, anchor in SCENES:
            if name == "rollback" and args.rollback_book:
                with serve(args.rollback_book.parent) as book_origin:
                    page.goto(f"{book_origin}/{quote(args.rollback_book.name)}")
                    page.evaluate("document.fonts.ready")
            else:
                open_stop(page, f"{origin}/ja/{deck}.html", anchor)
            page.screenshot(path=args.output / f"{name}.png")
        if args.storyboards:
            capture_storyboards(page, origin, args.output)
        if args.book:
            capture_book(page, args.book, args.output)
        if args.matrix:
            inspect_sizes(page, origin, args.output)
            inspect_controls(browser, origin, args.output)
        print(browser.version, args.output)
        browser.close()


if __name__ == "__main__":
    main()
