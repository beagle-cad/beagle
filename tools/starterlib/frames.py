"""beagle-frames: drawing frames for schematics, with a title block.

Frame and title block are one symbol, so ADD places them with one click."""
from libxml import SYM, Lib, Sym, el

BORDER = 3.81  # the width of a frame's zone border

# Name, paper, width and height in 0.1 inch (margins of about 10 mm on the
# sheet), columns and rows.
FRAMES = [
    ("FRAME-A4-L", "A4 landscape", 110, 75, 6, 4),
    ("FRAME-A4-P", "A4 portrait", 75, 110, 4, 6),
    ("FRAME-A3-L", "A3 landscape", 158, 109, 8, 6),
    ("FRAME-LETTER-L", "US Letter landscape", 102, 77, 6, 4),
]


def symbol(name, desc, w, h, cols, rows):
    s = Sym(name, desc)
    s.items.append(el("frame", ("x1", 0), ("y1", 0), ("x2", w), ("y2", h), ("columns", cols), ("rows", rows),
                      ("layer", SYM)))
    # The title block: the title over the date and the sheet.
    x, y, r = w - BORDER - 101.6, BORDER, w - BORDER
    low, top, mid = y + 10.16, y + 25.4, x + 66.04
    s.line((x, y), (x, top), (r, top), width=0.4064)
    s.line((x, low), (r, low))
    s.line((mid, y), (mid, low))
    for tx, ty, height, caption, field, size in (
            (x, low, 15.24, "Title", ">DRAWING_NAME", 3.81),
            (x, y, 10.16, "Date", ">LAST_DATE_TIME", 2.54),
            (mid, y, 10.16, "Sheet", ">SHEET", 2.54)):
        s.text(tx + 1.27, ty + height - 2.54, caption, 1.27, SYM)
        s.text(tx + 2.54, ty + 2.54, field, size, SYM)
    return s


def library():
    lib = Lib("beagle-frames", "Drawing frames for schematics, with a title block that shows the "
              "drawing's name, its date and the sheet.")
    for name, paper, w, h, cols, rows in FRAMES:
        desc = "Drawing frame, " + paper
        lib.set(name, "FRAME", desc).gate("G$1", symbol(name, desc, w * 2.54, h * 2.54, cols, rows)).device("")
    return lib
