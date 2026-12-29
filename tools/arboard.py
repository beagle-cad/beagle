"""Make small boards for autorouter experiments: single through pads joined
in two-pad signals, on the layers, design rules and autorouter settings of
Beagle's new-board template (internal/editor/templates/new.brd) with the
changes in SETUP and ROUTER, which the kinds' geometry and Eagle's recorded
results count on: 8 mil clearances, 10 mil tracks, 24 mil via drills, round
pads, a 25 mil routing grid, Top not routed, and dear steps against a
layer's direction. STEP (env, 0.635) is the kinds' grid step and DRILL
(env, 0.8) the pads' drill, in mm; tools/arboards.sh has the recipes of the
boards in testdata/arboards. TEMPLATE (env) names another board to start from, taken as it is:
the new-board template itself gives Eagle's default autorouter settings,
two layers and 6 mil rules.

    python tools/arboard.py kind out.brd

kinds:
  busalign   pairs of pads 30 grid steps (25 mil) apart in y, the far pad
             off by 0, 1, 2, 3, 4, 6, 8, 10 steps in x; a second row 10
             steps apart with the same offsets. Busses alone shows which
             Eagle takes for a connection lining up.
  bussame    pairs within one part and across two parts
  random     DIP pins joined at random (SEED, CHIPS, FILL); see random_
  hug        a short vertical pair and a longer one beside it, 2..12 steps
             away: how far Route jogs to run next to a track (cfHugging)
  hug2       the longer one must cross to beside the short one anyway: does
             it run next to it (cfHugging as a tie-break)?
  diagvia    diagonal pairs k steps apart on two layers: 45 degrees on one
             layer or two vias (TEMPLATE a two-layer board)
  padnear    straight pairs with a lone pad 2..10 steps off their line:
             how far cfPadImpact reaches
  buscross   two rows of BUSN pins joined in reverse order (two layers):
             how Route packs crossing connections
  ordermetric  which length Route sorts by: crossing pairs, X straight
             (length L) and Y offset (dx, dy), L chosen so that straight-
             line, Manhattan, longest-axis, octile and step-cost lengths
             disagree on which is shorter; each case four times (names
             swapped, turned 90 degrees). Route alone, mnRipupLevel 0, one
             "*" layer: the first one laid runs straight.
  ordersig   connection by connection or signal by signal: S's long
             vertical (60 steps) crosses T's shorter horizontal (40), with
             a short extra connection on S (10, in line beyond its end)
             and/or a long one on T (50 or 70, in line beyond its end).
  buspairs   three-pad signals: two pads lining up 30 steps apart in y and
             a third off the line between them (2, 4, 8 steps in x, near
             one end or the middle), so that neither airwire lines up;
             and an aligned pair with the third pad beyond one end.
  toporder   TopRouter's order on one layer: rings of lone pads too close
             for a track, with one gap for one track; two signals from
             inside each ring to outside it, so that only the first laid
             gets through (TOPCASES: lengths, names swapped, classes,
             three and four pads).
"""
import os
import re
import sys

REPO = __file__.replace("\\", "/").rsplit("/tools/", 1)[0]
TEMPLATE = os.environ.get("TEMPLATE", "")
NEW_BOARD = REPO + "/internal/editor/templates/new.brd"
# What is set on the new-board template: design rules by name, and
# autorouter parameters by pass and name (None: taken out of the pass, which
# then has the value of the pass it refers to).
SETUP = dict([(n, "8mil") for n in ("mdWireWire", "mdWirePad", "mdWireVia", "mdPadPad", "mdPadVia", "mdViaVia", "mdSmdPad",
                                    "mdSmdVia", "mdSmdSmd", "mdViaViaSameLayer", "mdDrill")],
             msWidth="10mil", msDrill="24mil", rlMinViaOuter="10mil", rlMinViaInner="10mil",
             psTop="1", psBottom="1", psFirst="1")
ROUTER = {
    "Default": {"RoutingGrid": "25mil", "PrefDir.1": "0", "cfNonPref": "50", "cfBase.1": "35"},
    "Follow-me": {"cfNonPref": "5", "cfBase.1": "0"},
    "Busses": {"cfBase.1": "30"},
    "Optimize1": {"cfNonPref": "99", "cfBase.1": "40"},
    "Optimize2": {"cfNonPref": None, "cfBase.1": "45"},
    "Optimize3": {"cfNonPref": "90", "cfBase.1": "99"},
    "Optimize4": {"cfChangeDir": "10"},
}
STEP = float(os.environ.get("STEP", "0.635"))

LIB = """<libraries>
<library name="exp">
<packages>
<package name="PAD">
<pad name="1" x="0" y="0" drill="%s"/>
</package>
</packages>
</library>
</libraries>""" % os.environ.get("DRILL", "0.8")


def busalign():
    offs = [0, 1, 2, 3, 4, 6, 8, 10]
    pairs = []
    for row, (y0, dy) in enumerate(((10, 30), (60, 10))):
        for k, o in enumerate(offs):
            x = 10 + 14 * k
            pairs.append(("R%dO%d" % (row, o), (x, y0), (x + o, y0 + dy)))
    return pairs, (0, 0, 10 + 14 * len(offs) + 10, 80)


def buspairs():
    sigs = []
    k = 0
    for off in (2, 4, 8):
        for at in (5, 15, 25):
            x = 10 + 16 * k
            sigs.append(("P%dA%d" % (off, at), (x, 10), (x + off, 10 + at), (x, 40)))
            k += 1
    x = 10 + 16 * k
    sigs.append(("BEYOND", (x, 10), (x, 40), (x + 4, 46)))
    return sigs, (0, 0, x + 20, 56)


def busjogs():
    """Aligned pairs 40 steps apart with n lone pads on the line (jogs),
    or a row of w pads 4 steps apart across it (one wide detour)."""
    sigs, lone = [], []
    k = 0
    for n in (1, 2, 3, 4, 6, 8):
        x = 10 + 16 * k
        sigs.append(("J%d" % n, (x, 10), (x, 50)))
        for i in range(n):
            lone.append((x, 10 + 40 * (i + 1) // (n + 1)))
        k += 1
    for w in (2, 3, 4):
        x = 10 + 16 * k
        sigs.append(("W%d" % w, (x, 10), (x, 50)))
        for i in range(w):
            lone.append((x + 4 * i - 2 * (w - 1), 30))
        k += 1
    return sigs, (0, 0, 10 + 16 * k + 4, 60), lone


def busorder():
    """Nested pairs in a row (an outer pair 12 steps apart around
    an inner pair 4 apart), named so that the outer pair comes first (A_,
    B_) or last, horizontal, with a lone pad row beside both to bound the
    room; and the same with three nested pairs."""
    sigs, lone = [], []
    y = 10
    for outer, inner in (("AOUT", "BIN"), ("BOUT", "AIN")):
        sigs.append((outer, (10, y), (22, y)))
        sigs.append((inner, (14, y), (18, y)))
        y += 12
    for names in (("CA", "CB", "CC"), ("DC", "DB", "DA")):
        sigs.append((names[0], (10, y), (30, y)))
        sigs.append((names[1], (14, y), (26, y)))
        sigs.append((names[2], (18, y), (22, y)))
        y += 12
    return sigs, (0, 0, 40, y + 4), lone


SHORT = [int(v) for v in os.environ.get("SHORT", "2,3,4,5,6,8").split(",")]


def busshort():
    """Lone pairs SHORT steps apart (env, default 2,3,4,5,6,8): vertical ones
    side by side, horizontal ones each on a row of its own, 5 mm apart."""
    sigs = []
    m = round(5 / STEP)
    longest = max(SHORT)
    for k, n in enumerate(SHORT):
        x = m + m * k
        sigs.append(("V%d" % n, (x, m), (x, m + n)))
        sigs.append(("H%d" % n, (m, 2 * m + longest + m * k), (m + n, 2 * m + longest + m * k)))
    return sigs, (0, 0, max(m * (len(SHORT) + 2), 2 * m + longest), 3 * m + longest + m * len(SHORT))


def busshortrow():
    """busshort with the horizontal pairs all on one row, each above its
    vertical one."""
    sigs, w = [], max(SHORT) + 4
    for k, n in enumerate(SHORT):
        x = 10 + w * k
        sigs.append(("V%d" % n, (x, 10), (x, 10 + n)))
        sigs.append(("H%d" % n, (x, 30), (x + n, 30)))
    return sigs, (0, 0, 10 + w * len(SHORT) + 4, 40)


def busnear():
    """Pairs 30 steps long, vertical and horizontal, with a lone pad on the
    line d steps from one end (d = 2, 3, 4, 6, 8, 10, 15)."""
    sigs, lone = [], []
    ds = (2, 3, 4, 6, 8, 10, 15)
    for k, d in enumerate(ds):
        x = 10 + 10 * k
        sigs.append(("V%d" % d, (x, 10), (x, 40)))
        lone.append((x, 40 - d))
        y = 50 + 10 * k
        sigs.append(("H%d" % d, (10, y), (40, y)))
        lone.append((40 - d, y))
    return sigs, (0, 0, 10 + 10 * len(ds) + 4, 50 + 10 * len(ds)), lone


def busdev():
    """Vertical pairs LEN (env, 40) steps long with a wall of touching pads across the
    middle, 2 steps apart, centered on the line (1, 3, 5, 7 pads) or all on
    one side of it starting at the line (2, 3, 4 pads): the track must go
    2, 4, 6, 8 steps aside, or 2 steps on the other side."""
    sigs, lone = [], []
    n2 = int(os.environ.get("LEN", "40")) // 2
    k = 0
    for n in (1, 3, 5, 7):
        x = 12 + 24 * k
        sigs.append(("C%d" % n, (x, 10), (x, 10 + 2 * n2)))
        for i in range(n):
            lone.append((x + 2 * i - (n - 1), 10 + n2))
        k += 1
    for n in (2, 3, 4):
        x = 12 + 24 * k
        sigs.append(("S%d" % n, (x, 10), (x, 10 + 2 * n2)))
        for i in range(n):
            lone.append((x + 2 * i, 10 + n2))
        k += 1
    return sigs, (0, 0, 12 + 24 * k, 20 + 2 * n2), lone


WALLS = [int(v) for v in os.environ.get("WALLS", "3,4,5,6").split(",")]


def busdev2():
    """With STEP=0.3175: vertical pairs 80 steps long, a wall of three pads
    across the middle at 0 and +-w steps (w = 3, 4, 5, 6): with 1.308 mm
    pads and 8 mil clearance the track must go 2.22, 2.54, 2.86, 3.18 mm
    aside."""
    sigs, lone = [], []
    for k, w in enumerate(WALLS):
        x = 20 + 40 * k
        sigs.append(("W%d" % w, (x, 10), (x, 90)))
        for o in (-w, 0, w):
            lone.append((x + o, 50))
    return sigs, (0, 0, 20 + 40 * len(WALLS), 100), lone


def busrace():
    """Who goes first (run with 0.4 mm drills, Top "-", Bottom "|"): a
    vertical pair 40 steps long crossed by a short horizontal pair 4 steps
    long (short horizontal pairs go on the "|" layer too). If the short one
    is laid first, the long one goes around it; if the long one is first,
    the short one is cut off. Names: long first, short first, and the same
    with the short pair's pads swapped (which pad is "first")."""
    sigs = []
    for k, (ln, sn) in enumerate((("A1", "B1"), ("B2", "A2"), ("A3", "Z3"), ("Z4", "A4"))):
        x = 12 + 20 * k
        sigs.append((ln, (x, 10), (x, 50)))
        sigs.append((sn, (x - 2, 30), (x + 2, 30)))
    return sigs, (0, 0, 12 + 20 * 4, 60)


def random_():
    """A routing test (env SEED, CHIPS, FILL): CHIPS 16-pin DIPs (lone pads
    2.54 mm apart in two rows 7.62 mm apart) in rows of three, a fraction
    FILL of their pins joined at random in nets of two or three pins."""
    import random
    rnd = random.Random(int(os.environ.get("SEED", "1")))
    chips = int(os.environ.get("CHIPS", "6"))
    fill = float(os.environ.get("FILL", "0.7"))
    pins = []
    for c in range(chips):
        x0, y0 = 10 + 44 * (c % 3), 10 + 32 * (c // 3)
        for i in range(8):
            pins.append((x0 + 4 * i, y0))
            pins.append((x0 + 4 * i, y0 + 12))
    rnd.shuffle(pins)
    used = int(len(pins) * fill)
    sigs, k, i = [], 0, 0
    while i + 2 <= used:
        n = 3 if rnd.random() < 0.3 and i + 3 <= used else 2
        sigs.append(("N%d" % k,) + tuple(pins[i:i + n]))
        k += 1
        i += n
    rows = (chips + 2) // 3
    return sigs, (0, 0, 10 + 44 * 3 - 4, 10 + 32 * rows - 8), pins[i:]


def diag():
    """Lone pairs offset diagonally (dx, dy in steps): (20, 10), (20, 5),
    (20, 15), (30, 10), (10, 10), (16, 4). Routed on one layer with no
    preferred direction, the track's shape shows Eagle's price of a 45
    degree step against an orthogonal one."""
    sigs = []
    for k, (dx, dy) in enumerate(((20, 10), (20, 5), (20, 15), (30, 10), (10, 10), (16, 4))):
        x, y = 6 + 40 * (k % 3), 6 + 26 * (k // 3)
        sigs.append(("D%dx%d" % (dx, dy), (x, y), (x + dx, y + dy)))
    return sigs, (0, 0, 6 + 40 * 3, 6 + 26 * 2)


def order():
    """Who Route lays first (one layer, Route alone, mnRipupLevel 0): pairs
    crossing each other, so that only the first one laid can get through:
    a long horizontal (50 steps) and a short vertical (20) one, named so the
    long one comes first (A) or last (Z); the same with both diagonal
    (not lining up) to keep Busses out of it either way."""
    sigs = []
    for k, (ln, sn) in enumerate((("ALONG", "ZSHORT"), ("ZLONG", "ASHORT"))):
        y0 = 20 + 40 * k
        sigs.append((ln, (10, y0 + 1), (60, y0 - 1)))
        sigs.append((sn, (35 + 1, y0 - 10), (35 - 1, y0 + 10)))
    return sigs, (0, 0, 70, 100)


# ordermetric's cases: (dx, dy) of Y, L of X, in grid steps.
# OCASES (env) replaces them: "dx,dy,L;dx,dy,L;...".
ORDER_CASES = [((20, 20), 34), ((20, 20), 24), ((80, 40), 93), ((80, 40), 98), ((80, 40), 110), ((80, 40), 86)]
if os.environ.get("OCASES"):
    ORDER_CASES = [((int(a), int(b)), int(c)) for a, b, c in (x.split(",") for x in os.environ["OCASES"].split(";"))]


def ordermetric():
    """Crossing pairs centred on one point: X straight across, Y offset by
    (dx, dy). Signal names: C<case>R<turn>N<names>X/Y with a leading A or
    Z, so the X of one copy sorts first by name and of the next last."""
    sigs, cell = [], 130
    k = 0
    # (case numbers past 9 take two digits)
    for ci, ((dx, dy), L) in enumerate(ORDER_CASES):
        for turn in range(int(os.environ.get("OTURNS", "2"))):
            for names in (0, 1):
                cx, cy = cell // 2 + cell * (k % 6), cell // 2 + cell * (k // 6)
                xa, xb = (cx - L // 2, cy), (cx - L // 2 + L, cy)
                ya, yb = (cx - dx // 2, cy - dy // 2), (cx - dx // 2 + dx, cy - dy // 2 + dy)
                for _ in range(turn):
                    rot = lambda p: (cx - (p[1] - cy), cy + (p[0] - cx))
                    xa, xb, ya, yb = rot(xa), rot(xb), rot(ya), rot(yb)
                tag = "C%02dR%dN%d" % (ci, turn, names)
                fx, fy = ("A", "Z") if names == 0 else ("Z", "A")
                sigs.append((fx + tag + "X", xa, xb))
                sigs.append((fy + tag + "Y", ya, yb))
                k += 1
    return sigs, (0, 0, cell * 6, cell * ((k + 5) // 6))


def ordersig():
    """Cases (S extra, T extra): a (10, -), b (10, 50), c (-, 50),
    d (-, -), e (10, 70); each four times (names swapped, turned 90
    degrees). Names <A|Z>K<case>R<turn>N<names><S|T>."""
    sigs, cell = [], 220
    k = 0
    for ci, (se, te) in enumerate(((10, 0), (10, 50), (0, 50), (0, 0), (10, 70))):
        for turn in (0, 1):
            for names in (0, 1):
                cx, cy = 70 + cell * (k % 5), 70 + cell * (k // 5)
                sp = [(cx, cy - 30), (cx, cy + 30)] + ([(cx, cy - 30 - se)] if se else [])
                tp = [(cx - 20, cy), (cx + 20, cy)] + ([(cx + 20 + te, cy)] if te else [])
                if turn:
                    rot = lambda p: (cx - (p[1] - cy), cy + (p[0] - cx))
                    sp, tp = [rot(p) for p in sp], [rot(p) for p in tp]
                tag = "K%dR%dN%d" % (ci, turn, names)
                fs, ft = ("A", "Z") if names == 0 else ("Z", "A")
                sigs.append((fs + tag + "S",) + tuple(sp))
                sigs.append((ft + tag + "T",) + tuple(tp))
                k += 1
    return sigs, (0, 0, cell * 5, cell * ((k + 4) // 5))


def ordersig2():
    """ordersig's case a (S 60 with a 10-step extra in line, T 40) in all
    four turns, the extra beyond S's first or second pad, names swapped.
    Names <A|Z>Q<turn>E<end>N<names><S|T>."""
    sigs, cell = [], 160
    k = 0
    for turn in range(4):
        for end in (0, 1):
            for names in (0, 1):
                cx, cy = 80 + cell * (k % 4), 80 + cell * (k // 4)
                sp = [(cx, cy - 30), (cx, cy + 30), (cx, cy - 40) if end == 0 else (cx, cy + 40)]
                tp = [(cx - 20, cy), (cx + 20, cy)]
                for _ in range(turn):
                    rot = lambda p: (cx - (p[1] - cy), cy + (p[0] - cx))
                    sp, tp = [rot(p) for p in sp], [rot(p) for p in tp]
                tag = "Q%dE%dN%d" % (turn, end, names)
                fs, ft = ("A", "Z") if names == 0 else ("Z", "A")
                sigs.append((fs + tag + "S",) + tuple(sp))
                sigs.append((ft + tag + "T",) + tuple(tp))
                k += 1
    return sigs, (0, 0, cell * 4, cell * ((k + 3) // 4))


def ordersig3():
    """S (60, vertical) with a 10-step extra beside one of its pads,
    sideways or in line, crossing T (40); turned 0 and 180 degrees, names
    swapped. Names <A|Z>W<turn>P<place>N<names><S|T>; places: beside the
    top pad right, left, in line; beside the bottom pad right, left, in
    line."""
    places = [(0, 30, 10, 0), (0, 30, -10, 0), (0, 30, 0, 10), (0, -30, 10, 0), (0, -30, -10, 0), (0, -30, 0, -10)]
    # OS3_ONE (env) "turn,place,x,y": that copy alone, centred at x, y.
    one = [int(v) for v in os.environ["OS3_ONE"].split(",")] if os.environ.get("OS3_ONE") else None
    sigs, cell = [], 160
    k = 0
    for turn in (0, 2):
        for pi, (px, py, ex, ey) in enumerate(places):
            for names in (0, 1):
                cx, cy = 80 + cell * (k % 6), 80 + cell * (k // 6)
                if one:
                    if (turn, pi, names) != (one[0], one[1], 0):
                        k += 1
                        continue
                    cx, cy = one[2], one[3]
                sp = [(cx, cy - 30), (cx, cy + 30), (cx + px + ex, cy + py + ey)]
                tp = [(cx - 20, cy), (cx + 20, cy)]
                for _ in range(turn):
                    rot = lambda p: (cx - (p[1] - cy), cy + (p[0] - cx))
                    sp, tp = [rot(p) for p in sp], [rot(p) for p in tp]
                tag = "W%dP%dN%d" % (turn, pi, names)
                fs, ft = ("A", "Z") if names == 0 else ("Z", "A")
                sigs.append((fs + tag + "S",) + tuple(sp))
                sigs.append((ft + tag + "T",) + tuple(tp))
                k += 1
    if one:
        return sigs, (0, 0, one[2] + 80, one[3] + 80)
    return sigs, (0, 0, cell * 6, cell * ((k + 5) // 6))


def orderblock():
    """A three-pad signal: pad B walled in by lone pads (unreachable) and a
    free pair U1-U2 (10 steps) 60 away; B at the bottom, top, left or right
    of the pair; names swapped; two copies each. Does Route lay the free
    pair when B, the start of the search, is walled in? Names
    <A|Z>B<side>N<names>C<copy>."""
    sigs, lone, cell = [], [], 120
    k = 0
    wall = [(x, y) for x in range(-6, 7, 4) for y in range(-6, 7, 4) if max(abs(x), abs(y)) == 6]
    for side in range(4):
        for names in (0, 1):
            for copy in (0, 1):
                cx, cy = 60 + cell * (k % 8), 60 + cell * (k // 8)
                b, u1, u2 = [(0, -30), (-5, 30), (5, 30)][0], (-5, 30), (5, 30)
                pts = [b, u1, u2] + wall
                for _ in range(side):
                    pts = [(-q[1], q[0]) for q in pts]
                pts = [(cx + q[0], cy + q[1]) for q in pts]
                f = "A" if names == 0 else "Z"
                sigs.append((f + "B%dN%dC%d" % (side, names, copy),) + tuple(pts[:3]))
                bx, by = pts[0]
                for w in wall:
                    lone.append((bx + w[0], by + w[1]))
                k += 1
    return sigs, (0, 0, cell * 8, cell * ((k + 7) // 8)), lone


def orderkey():
    """The order key of S's long connection (60 steps, vertical) with a
    short in-line extra (E steps) at its top or bottom: crossed by T of
    length LT, S goes first exactly when its key is below LT. Names
    S<side>E<e>L<lt>C<copy> and T<...>."""
    sigs, cell = [], 120
    k = 0
    for side in (1, -1):
        for e in (10, 20):
            for lt in (14, 20, 30, 40, 50, 56):
                for copy in (0, 1):
                    cx, cy = 60 + cell * (k % 8), 60 + cell * (k // 8)
                    tag = "%sE%dL%dC%d" % ("U" if side > 0 else "D", e, lt, copy)
                    sigs.append(("S" + tag, (cx, cy - 30), (cx, cy + 30), (cx, cy + side * (30 + e))))
                    sigs.append(("T" + tag, (cx - lt // 2, cy), (cx - lt // 2 + lt, cy)))
                    k += 1
    return sigs, (0, 0, cell * 8, cell * ((k + 7) // 8))


def treeshape():
    """Three pads A (0, 0), B (50, 12), C (0, 20): the minimum spanning
    tree joins A-C and C-B, a chain in coordinate order C-B-A. Four turns,
    two copies. Names R<turn>C<copy>."""
    sigs, cell = [], 120
    k = 0
    for turn in range(4):
        for copy in (0, 1):
            cx, cy = 60 + cell * (k % 4), 60 + cell * (k // 4)
            pts = [(-25, -10), (25, 2), (-25, 10)]
            for _ in range(turn):
                pts = [(-q[1], q[0]) for q in pts]
            sigs.append(("R%dC%d" % (turn, copy),) + tuple((cx + q[0], cy + q[1]) for q in pts))
            k += 1
    return sigs, (0, 0, cell * 4, cell * ((k + 3) // 4))


def hug():
    """Hugging (Route alone, one '|' layer): a short vertical pair A (40
    steps, laid first: shorter first) and a longer one B (60 steps) beside
    it, dx steps to the right, overlapping A over its whole length. B runs
    straight unless running next to A pays for the two jogs."""
    sigs = []
    for k, dx in enumerate((2, 3, 4, 5, 6, 8, 10, 12)):
        x = 6 + 20 * k
        sigs.append(("A%d" % dx, (x, 20), (x, 60)))
        sigs.append(("B%d" % dx, (x + dx, 10), (x + dx, 70)))
    return sigs, (0, 0, 6 + 20 * 8, 80)
def hug2():
    """Hugging as a tie-break (Route alone, one '|' layer): A as in hug; B
    from dx steps right of A down to one step right of A's column, so it
    must cross over anyway: early (then running next to A) or late, at the
    same price."""
    sigs = []
    for k, dx in enumerate((3, 4, 5, 6, 8, 10)):
        x = 6 + 20 * k
        sigs.append(("A%d" % dx, (x, 20), (x, 60)))
        sigs.append(("B%d" % dx, (x + dx, 10), (x + 1, 70)))
    return sigs, (0, 0, 6 + 20 * 6, 80)


def diagvia():
    """The price of a 45 degree step against a layer's direction (two
    layers, Route alone): pairs k steps apart in x and in y. On a "-" (or
    "|") layer the track either runs 45 degrees there or takes two vias to
    the other layer; the k where Eagle switches gives the price."""
    sigs = []
    for i, k in enumerate((2, 3, 4, 5, 6, 8, 10, 12, 16)):
        x = 6 + 24 * i
        sigs.append(("K%d" % k, (x, 10), (x + k, 10 + k)))
    return sigs, (0, 0, 6 + 24 * 9, 40)


def padnear():
    """Pad impact's reach (one layer, Route alone): straight 40-step pairs
    in the layer's direction (horizontal for "-") with a lone pad d steps
    off the line at the middle, d = 2..10: does the track bend away?"""
    sigs, lone = [], []
    for i, d in enumerate((2, 3, 4, 5, 6, 8, 10)):
        y = 6 + 16 * i
        sigs.append(("H%d" % d, (6, y), (46, y)))
        lone.append((26, y + d))
    return sigs, (0, 0, 52, 6 + 16 * 7), lone


def buscross():
    """Crossing connections between two rows of pins (two
    layers): N pins 4 steps (100 mil at 25 mil) apart, the top
    row joined to the bottom row in reverse order, so that every
    connection crosses every other; and a second group shifted by half
    the row. How does Route pack the crossings?"""
    sigs = []
    n = int(os.environ.get("BUSN", "8"))
    for i in range(n):
        gap = int(os.environ.get("BUSGAP", "40"))
        sigs.append(("C%d" % i, (6 + 4 * i, 10 + gap), (6 + 4 * (n - 1 - i), 10)))
    return sigs, (0, 0, 12 + 4 * n, 20 + int(os.environ.get("BUSGAP", "40")))


def board(pairs, box, lone=()):
    text = open(TEMPLATE or NEW_BOARD, encoding="utf-8").read()
    if not TEMPLATE:
        for n, v in SETUP.items():
            text, k = re.subn(r'(<param name="%s" value=")[^"]*' % re.escape(n), r"\g<1>" + v, text)
            assert k == 1, n
        for name, params in ROUTER.items():
            m = re.search(r'(?s)<pass name="%s"[^>]*>\n(.*?)</pass>' % name, text)
            body = m.group(1)
            for n, v in params.items():
                line = "" if v is None else '<param name="%s" value="%s"/>\n' % (n, v)
                body, k = re.subn(r'<param name="%s" value="[^"]*"/>\n' % re.escape(n), line, body)
                if not k:
                    body += line
            text = text[:m.start(1)] + body + text[m.end(1):]
    x0, y0, x1, y1 = [v * STEP for v in box]
    plain = "<plain>\n" + "".join(
        '<wire x1="%g" y1="%g" x2="%g" y2="%g" width="0" layer="20"/>\n' % (a + b)
        for a, b in (((x0, y0), (x1, y0)), ((x1, y0), (x1, y1)), ((x1, y1), (x0, y1)), ((x0, y1), (x0, y0)))) + "</plain>"
    els, sigs = [], []
    for name, *pads in pairs:
        refs = []
        for i, p in enumerate(pads):
            els.append('<element name="%s%s" library="exp" package="PAD" value="" x="%g" y="%g"/>'
                       % (name, "ABCDEFGH"[i], p[0] * STEP, p[1] * STEP))
            refs.append('<contactref element="%s%s" pad="1"/>' % (name, "ABCDEFGH"[i]))
        sigs.append('<signal name="%s">\n%s\n</signal>' % (name, "\n".join(refs)))
    for i, p in enumerate(lone):
        els.append('<element name="X%d" library="exp" package="PAD" value="" x="%g" y="%g"/>'
                   % (i, p[0] * STEP, p[1] * STEP))
    text = re.sub(r"(?s)<plain>.*?</plain>", lambda m: plain, text, count=1)
    text = re.sub(r"(?s)<libraries>.*?</libraries>", lambda m: LIB, text, count=1)
    text = re.sub(r"(?s)<elements>.*?</elements>", lambda m: "<elements>\n" + "\n".join(els) + "\n</elements>", text, count=1)
    text = re.sub(r"(?s)<signals>.*?</signals>", lambda m: "<signals>\n" + "\n".join(sigs) + "\n</signals>", text, count=1)
    return text


def bussame():
    """Pairs of pads lining up, as one two-pad part (both pads in the
    signal) and, beside it, the same geometry as two separate one-pad
    parts: vertical 4, 8 and 16 steps long, horizontal 8, 16 and 32 (past
    the three-diameter rule). Shows whether Busses takes two pads of the
    same part."""
    pkgs, els, sigs = [], [], []
    k = 0
    for d, n in (("V", 4), ("V", 8), ("V", 16), ("H", 8), ("H", 16), ("H", 32)):
        dx, dy = (0, n) if d == "V" else (n, 0)
        pkg = "DUAL%s%d" % (d, n)
        pkgs.append('<package name="%s">\n<pad name="1" x="0" y="0" drill="0.8"/>\n<pad name="2" x="%g" y="%g" drill="0.8"/>\n</package>'
                    % (pkg, dx * STEP, dy * STEP))
        x, y = 10 + 40 * (k % 3), 10 + 40 * (k // 3)
        els.append('<element name="S%s%d" library="exp" package="%s" value="" x="%g" y="%g"/>' % (d, n, pkg, x * STEP, y * STEP))
        sigs.append('<signal name="SAME%s%d">\n<contactref element="S%s%d" pad="1"/>\n<contactref element="S%s%d" pad="2"/>\n</signal>'
                    % (d, n, d, n, d, n))
        x += 20
        for i, (px, py) in enumerate(((x, y), (x + dx, y + dy))):
            els.append('<element name="T%s%d%s" library="exp" package="PAD" value="" x="%g" y="%g"/>' % (d, n, "AB"[i], px * STEP, py * STEP))
        sigs.append('<signal name="TWO%s%d">\n<contactref element="T%s%dA" pad="1"/>\n<contactref element="T%s%dB" pad="1"/>\n</signal>'
                    % (d, n, d, n, d, n))
        k += 1
    text = board([], (0, 0, 130, 90))
    text = text.replace("</packages>", "\n".join(pkgs) + "\n</packages>", 1)
    text = text.replace("<elements>\n", "<elements>\n" + "\n".join(els) + "\n", 1)
    text = text.replace("<signals>\n", "<signals>\n" + "\n".join(sigs) + "\n", 1)
    return text


def bussmd():
    """SMD pairs (0402-like pads, 0.6 x 0.5 mm, on Top), in mm on a 0.25 mm
    grid: vertical and horizontal, 1.0 to 3.5 mm apart, the pads' long
    side along the pair (A) or across it (X). Each pad is its own part."""
    pkgs = ['<package name="SMDA">\n<smd name="1" x="0" y="0" dx="0.5" dy="0.6" layer="1"/>\n</package>',
            '<package name="SMDX">\n<smd name="1" x="0" y="0" dx="0.6" dy="0.5" layer="1"/>\n</package>']
    els, sigs = [], []
    k = 0
    for d in "VH":
        for o in "AX":
            for gap in (1.0, 1.5, 2.0, 2.5, 3.0, 3.5):
                x, y = 3 + 6 * (k % 12), 3 + 8 * (k // 12)
                dx, dy = (0, gap) if d == "V" else (gap, 0)
                # A: long side along the pair; SMDA is long in y.
                pkg = ("SMDA" if o == "A" else "SMDX") if d == "V" else ("SMDX" if o == "A" else "SMDA")
                name = "%s%s%d" % (d, o, round(gap * 10))
                for i, (px, py) in enumerate(((x, y), (x + dx, y + dy))):
                    els.append('<element name="%s%s" library="exp" package="%s" value="" x="%g" y="%g"/>' % (name, "AB"[i], pkg, px, py))
                sigs.append('<signal name="%s">\n<contactref element="%sA" pad="1"/>\n<contactref element="%sB" pad="1"/>\n</signal>'
                            % (name, name, name))
                k += 1
    global STEP
    old, STEP = STEP, 1.0
    text = board([], (0, 0, 76, 36))
    STEP = old
    text = text.replace("</packages>", "\n".join(pkgs) + "\n</packages>", 1)
    text = text.replace("<elements>\n", "<elements>\n" + "\n".join(els) + "\n", 1)
    text = text.replace("<signals>\n", "<signals>\n" + "\n".join(sigs) + "\n", 1)
    return text


def bustol():
    """Vertical pairs 10 mm long, the far pad off in x by 0 to 0.4 mm:
    0402-like SMDs on Top (row 1) and 0.8 mm-drill through pads (row 2),
    in mm. Shows how far off a pair may be and still line up."""
    pkgs = ['<package name="SMDA">\n<smd name="1" x="0" y="0" dx="0.5" dy="0.6" layer="1"/>\n</package>']
    els, sigs = [], []
    offs = (0, 0.05, 0.1, 0.15, 0.2, 0.25, 0.3, 0.4)
    for row, pkg in enumerate(("SMDA", "PAD")):
        for k, o in enumerate(offs):
            x, y = 5 + 6 * k, 5 + 16 * row
            name = "%s%03d" % ("S" if row == 0 else "T", round(o * 100))
            for i, (px, py) in enumerate(((x, y), (x + o, y + 10))):
                els.append('<element name="%s%s" library="exp" package="%s" value="" x="%g" y="%g"/>' % (name, "AB"[i], pkg, px, py))
            sigs.append('<signal name="%s">\n<contactref element="%sA" pad="1"/>\n<contactref element="%sB" pad="1"/>\n</signal>'
                        % (name, name, name))
    global STEP
    old, STEP = STEP, 1.0
    text = board([], (0, 0, 5 + 6 * len(offs) + 2, 40))
    STEP = old
    text = text.replace("</packages>", "\n".join(pkgs) + "\n</packages>", 1)
    text = text.replace("<elements>\n", "<elements>\n" + "\n".join(els) + "\n", 1)
    text = text.replace("<signals>\n", "<signals>\n" + "\n".join(sigs) + "\n", 1)
    return text


def buslong():
    """Horizontal pairs 4, 6, 8, 10, 12 steps (25 mil) apart, of DIP-style
    oblong pads (0.8 mm drill, shape long, long side vertical: "L") and of
    round pads ("R"). Does the short-pair rule depend on the pad shape?"""
    pkgs = ['<package name="LONGV">\n<pad name="1" x="0" y="0" drill="0.8" shape="long" rot="R90"/>\n</package>']
    els, sigs = [], []
    for row, pkg in enumerate(("LONGV", "PAD")):
        for k, n in enumerate((4, 6, 8, 10, 12)):
            x, y = 6 + 20 * k, 8 + 16 * row
            name = "%s%d" % ("L" if row == 0 else "R", n)
            for i, px in enumerate((x, x + n)):
                els.append('<element name="%s%s" library="exp" package="%s" value="" x="%g" y="%g"/>' % (name, "AB"[i], pkg, px * STEP, y * STEP))
            sigs.append('<signal name="%s">\n<contactref element="%sA" pad="1"/>\n<contactref element="%sB" pad="1"/>\n</signal>'
                        % (name, name, name))
    text = board([], (0, 0, 6 + 20 * 5, 32))
    text = text.replace("</packages>", "\n".join(pkgs) + "\n</packages>", 1)
    text = text.replace("<elements>\n", "<elements>\n" + "\n".join(els) + "\n", 1)
    text = text.replace("<signals>\n", "<signals>\n" + "\n".join(sigs) + "\n", 1)
    return text


def ring(ox, oy):
    """A ring of lone pads (24 steps square, 3 apart: too close for a
    track) at (ox, oy) with one gap on its right side (3.6 steps: one
    track) between y 9 and 12.6."""
    pts = []
    for k in range(9):
        pts += [(ox + 3 * k, oy), (ox + 3 * k, oy + 24)]
    for k in range(1, 8):
        pts.append((ox, oy + 3 * k))
    for y in (3, 6, 9, 12.6, 15.6, 18.6, 21.6):
        pts.append((ox + 24, oy + y))
    return pts


TOPCASES = [
    # case: [(signal, class, pads relative to its ring), ...]
    ("LEN", [("LENS", 0, [(12, 8), (34, 11)]), ("LENT", 0, [(12, 14), (44, 11)])]),
    ("SWAP", [("SWAPT", 0, [(12, 8), (44, 11)]), ("SWAPS", 0, [(12, 14), (34, 11)])]),
    ("WIDE", [("WIDEA", 2, [(12, 8), (44, 11)]), ("WIDEB", 0, [(12, 14), (34, 11)])]),
    ("NUM", [("NUMA", 1, [(12, 8), (44, 11)]), ("NUMB", 0, [(12, 14), (34, 11)])]),
    # MA: its gap connection 22 steps, its total 22 + 10; MB 26.
    ("MULTI", [("MA", 0, [(12, 8), (34, 11), (12, 18)]), ("MB", 0, [(8, 14), (34, 13)])]),
    # FA: three pads in a line inside (3 apart) and one out.
    ("FOUR", [("FA", 0, [(6, 6), (6, 9), (6, 12), (34, 11)]), ("FB", 0, [(12, 16), (40, 14)])]),
    ("TIE", [("TIEQ", 0, [(12, 8), (34, 11)]), ("TIEP", 0, [(12, 14), (34, 17)])]),
    ("TIE2", [("TIEX", 0, [(12, 14), (34, 17)]), ("TIEY", 0, [(12, 8), (34, 11)])]),
]


TOPCASES2 = [
    # Each signal alone (controls).
    ("FAONLY", [("FA1", 0, [(6, 6), (6, 9), (6, 12), (34, 11)])]),
    ("FBONLY", [("FB1", 0, [(12, 16), (40, 14)])]),
    # Four pads (total 34) against two: 31 long, and 38.
    ("FOUR31", [("F31A", 0, [(6, 6), (6, 9), (6, 12), (34, 11)]), ("F31B", 0, [(12, 16), (43, 14)])]),
    ("FOUR38", [("F38A", 0, [(6, 6), (6, 9), (6, 12), (34, 11)]), ("F38B", 0, [(12, 16), (50, 14)])]),
    # Three pads (gap connection 22, inner 10, total 32) against two: 29,
    # and 34 (MB of TOPCASES is 26).
    ("M29", [("M29A", 0, [(12, 8), (34, 11), (12, 18)]), ("M29B", 0, [(8, 14), (37, 13)])]),
    ("M34", [("M34A", 0, [(12, 8), (34, 11), (12, 18)]), ("M34B", 0, [(8, 14), (42, 13)])]),
    # Three pads in a line (3 + 3 inside, gap connection 22, total 28)
    # against two at 26 and 30.
    ("L26", [("L26A", 0, [(12, 4), (12, 7), (12, 10), (34, 11)]), ("L26B", 0, [(8, 16), (34, 13)])]),
    ("L30", [("L30A", 0, [(12, 4), (12, 7), (12, 10), (34, 11)]), ("L30B", 0, [(8, 16), (38, 13)])]),
    # The names the other way round (B first in the file and by name).
    ("R31", [("R31B", 0, [(12, 16), (43, 14)]), ("R31A", 0, [(6, 6), (6, 9), (6, 12), (34, 11)])]),
    ("R29", [("R29B", 0, [(8, 14), (37, 13)]), ("R29A", 0, [(12, 8), (34, 11), (12, 18)])]),
]


def topcomb():
    """Bands, each a closed box of lone pads 3 steps apart (no track
    between two) split in two by a line of pads: a chain signal CkLl whose
    k + 1 pads are 3.6 steps apart (one track between two) in the line's
    middle, lone pads 3 apart on to the box's sides; and a two-pad signal
    XkLl, l steps long, across the line at the chain's middle gap. Only
    one gets through: the chain's links take every gap. By connection,
    the chain (3.6-step links) goes first; by signal total, the shorter
    of 3.6 k and l. (The boxes are closed because lines that run to the
    board's edge do not hold: Eagle's TopRouter goes through the lone pad
    nearest the edge.)"""
    bands = [(2, 12), (3, 12), (4, 12), (6, 12), (6, 30), (2, 6)]
    left, right, x0, half = 6, 60, 24, 18
    els, sigs, lone = [], [], []
    for n, (k, l) in enumerate(bands):
        y = 26 + 46 * n
        x = left
        while x <= right + 1e-9:
            lone += [(x, y - half), (x, y + half)]
            x += 3
        for dy in range(-half + 3, half, 3):
            lone += [(left, y + dy), (right, y + dy)]
        xs = [x0 + 3.6 * i for i in range(k + 1)]
        x = xs[0] - 3
        while x > left + 1e-9:
            lone.append((x, y))
            x -= 3
        x = xs[-1] + 3
        while x < right - 1e-9:
            lone.append((x, y))
            x += 3
        name = "C%dL%d" % (k, l)
        refs = []
        for i, px in enumerate(xs):
            el = "%s_%d" % (name, i)
            els.append('<element name="%s" library="exp" package="PAD" value="" x="%g" y="%g"/>' % (el, px * STEP, y * STEP))
            refs.append('<contactref element="%s" pad="1"/>' % el)
        sigs.append('<signal name="%s">\n%s\n</signal>' % (name, "\n".join(refs)))
        xc = (xs[k // 2] + xs[k // 2 - 1]) / 2 if k > 1 else (xs[0] + xs[1]) / 2
        name = "X%dL%d" % (k, l)
        refs = []
        for i, py in enumerate((y - l / 2, y + l / 2)):
            el = "%s_%d" % (name, i)
            els.append('<element name="%s" library="exp" package="PAD" value="" x="%g" y="%g"/>' % (el, xc * STEP, py * STEP))
            refs.append('<contactref element="%s" pad="1"/>' % el)
        sigs.append('<signal name="%s">\n%s\n</signal>' % (name, "\n".join(refs)))
    text = board([], (0, 0, right + 6, 46 * len(bands) + 6), lone)
    text = text.replace("<elements>\n", "<elements>\n" + "\n".join(els) + "\n", 1)
    return text.replace("<signals>\n", "<signals>\n" + "\n".join(sigs) + "\n", 1)


def toporder(cases=None):
    """TOPCASES, each in its own ring (see ring): two signals from inside
    to outside, so that only the first laid gets through the gap. Class 1
    has class 0's width, class 2 is 0.3 mm wide (still one track's gap)."""
    els, sigs, lone = [], [], []
    for k, (case, ss) in enumerate(cases or TOPCASES):
        ox, oy = 4 + 56 * (k % 2), 4 + 32 * (k // 2)
        lone += ring(ox, oy)
        for name, cls, pads in ss:
            refs = []
            for i, (x, y) in enumerate(pads):
                el = "%s%s" % (name, "ABCDEFGH"[i])
                els.append('<element name="%s" library="exp" package="PAD" value="" x="%g" y="%g"/>' % (el, (ox + x) * STEP, (oy + y) * STEP))
                refs.append('<contactref element="%s" pad="1"/>' % el)
            sigs.append('<signal name="%s" class="%d">\n%s\n</signal>' % (name, cls, "\n".join(refs)))
    rows = (len(cases or TOPCASES) + 1) // 2
    text = board([], (0, 0, 4 + 56 * 2, 4 + 32 * rows), lone)
    text = text.replace("<elements>\n", "<elements>\n" + "\n".join(els) + "\n", 1)
    text = text.replace("<signals>\n", "<signals>\n" + "\n".join(sigs) + "\n", 1)
    classes = ('<classes>\n<class number="0" name="default" width="0" drill="0">\n</class>\n'
               '<class number="1" name="one" width="0" drill="0">\n</class>\n'
               '<class number="2" name="wide" width="0.3" drill="0">\n</class>\n</classes>')
    return re.sub(r"(?s)<classes>.*?</classes>", lambda m: classes, text, count=1)


def main(argv):
    kind, out = argv
    if kind in ("bussame", "bussmd", "bustol", "buslong", "toporder", "toporder2", "topcomb"):
        open(out, "w", encoding="utf-8").write({"bussame": bussame, "bussmd": bussmd, "bustol": bustol, "buslong": buslong,
                                                "toporder": toporder, "toporder2": lambda: toporder(TOPCASES2), "topcomb": topcomb}[kind]())
        return
    pairs, box, *lone = {"busalign": busalign, "buspairs": buspairs, "busjogs": busjogs, "busorder": busorder, "busshort": busshort, "busshortrow": busshortrow, "busnear": busnear, "busdev": busdev, "busdev2": busdev2, "busrace": busrace, "random": random_, "diag": diag, "order": order, "ordermetric": ordermetric, "ordersig": ordersig, "ordersig2": ordersig2, "ordersig3": ordersig3, "orderblock": orderblock, "orderkey": orderkey, "treeshape": treeshape, "hug": hug, "hug2": hug2, "diagvia": diagvia, "padnear": padnear, "buscross": buscross}[kind]()
    open(out, "w", encoding="utf-8").write(board(pairs, box, *lone))


if __name__ == "__main__":
    main(sys.argv[1:])
