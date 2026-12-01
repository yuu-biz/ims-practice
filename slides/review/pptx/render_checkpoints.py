"""Render representative native slides and check a value can be edited.

Usage: python render_checkpoints.py slides/dist /tmp/pptx-review
Needs python-pptx, LibreOffice, pdftoppm and pdftotext.
"""
import argparse
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory

from pptx import Presentation
from pptx.enum.shapes import MSO_SHAPE_TYPE


def shapes_in(shapes):
    for shape in shapes:
        yield shape
        if shape.shape_type == MSO_SHAPE_TYPE.GROUP:
            yield from shapes_in(shape.shapes)


def render(source, destination):
    subprocess.run(["soffice", "--headless", "--convert-to", "pdf", "--outdir",
                    destination, source], check=True, timeout=120)
    return destination / source.with_suffix(".pdf").name


def snapshot(pdf, page, output):
    subprocess.run(["pdftoppm", "-f", str(page), "-l", str(page), "-singlefile",
                    "-scale-to", "1280", "-png", pdf, output], check=True, timeout=30)


def inspect(dist, output):
    for lang in ("ja", "en"):
        for deck, examples in [
            ("04-registration", [
                ("nonce", "value stored-nonce", "event r401-s-i"),
                ("routes", "event mt-p-ue", "event mo-p-s"),
            ]),
            ("05-call", [("rollback", "event rb-set-a", "event rb-forward")]),
        ]:
            source = dist / lang / (deck + ".pptx")
            slides = Presentation(source)
            with TemporaryDirectory() as directory:
                tmp = Path(directory)
                pdf = render(source, tmp)
                for title, present, absent in examples:
                    for index, slide in enumerate(slides.slides, start=1):
                        names = {shape.name: shape for shape in shapes_in(slide.shapes)}
                        if present in names and absent not in names:
                            break
                    else:
                        raise ValueError(f"{lang}/{deck}: missing checkpoint for {title}")
                    snapshot(pdf, index, output / f"{title}-{lang}")
                    print(f"{lang}/{deck} slide {index}  {title}")
                    if title == "nonce":
                        # Edit the actual text run, keeping the chip, grouping
                        # and fonts, then open the saved file in LibreOffice.
                        value = names[present]
                        run = next(r for p in value.text_frame.paragraphs
                                   for r in p.runs if r.text == "N1")
                        run.text = "N-EDIT"
                        edited = tmp / "edited.pptx"
                        slides.save(edited)
                        test_pdf = render(edited, tmp)
                        extracted = subprocess.check_output(["pdftotext", "-f", str(index),
                                                             "-l", str(index), test_pdf, "-"],
                                                            timeout=30)
                        if b"N-EDIT" not in extracted:
                            raise ValueError(f"{lang}: the edited value did not render")
                        print(f"{lang}/{deck}  editable stored-nonce verified")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("dist", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    inspect(args.dist.resolve(), args.output.resolve())
