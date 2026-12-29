"""Synthetic boards derived from Eagle's routed synthetic goldens
(testdata/golden/autoroute/<board>/<board>.brd):

  <board>-pre   part of Eagle's routing kept as predefined tracks (the
                power nets and every third other signal), the rest
                unrouted: the autorouter on a board routed by hand in part.
  <board>-pour  Eagle's routing with GND polygons over the whole board on
                Top and Bottom (and on the inner layers of a 4-layer
                board): polygon pour against Eagle's, through the CAM
                output (tools/camfab.py).

    python tools/synthboards/derive.py [-o testdata/synth] board ...
"""
import argparse
import os
import re

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
GOLD = os.path.join(REPO, "testdata", "golden", "autoroute")


def signals(text):
    a, b = text.index("<signals>"), text.index("</signals>")
    return a, b


def routed(sig):
    return re.search(r'<wire [^>]*layer="(\d|1[0-6])"|<via ', sig) is not None


def strip_routing(sig):
    sig = re.sub(r'<wire [^>]*layer="(?:[1-9]|1[0-6])"[^>]*/>\n?', "", sig)
    return re.sub(r'<via [^>]*/>\n?', "", sig)


def pre(text):
    a, b = signals(text)
    body = text[a:b]
    parts = re.split(r"(?=<signal )", body)
    out, k = [], 0
    for p in parts:
        m = re.match(r'<signal name="([^"]*)"', p)
        if not m:
            out.append(p)
            continue
        power = 'class="1"' in p.split(">", 1)[0]
        keep = power or k % 3 == 0
        if not power:
            k += 1
        out.append(p if keep else strip_routing(p))
    return text[:a] + "".join(out) + text[b:]


def pour(text):
    m = re.findall(r'<wire x1="([-\d.]+)" y1="([-\d.]+)" x2="([-\d.]+)" y2="([-\d.]+)" width="[^"]*" layer="20"/>', text)
    xs = [float(v) for w in m for v in (w[0], w[2])]
    ys = [float(v) for w in m for v in (w[1], w[3])]
    x1, y1, x2, y2 = min(xs), min(ys), max(xs), max(ys)
    layers = [1, 16]
    if '"layerSetup" value="(1*2*15*16)"' in text:
        layers = [1, 2, 15, 16]
    polys = ""
    for ly in layers:
        polys += ('<polygon width="0.254" layer="%d" isolate="0.3048">\n' % ly +
                  "".join('<vertex x="%g" y="%g"/>\n' % p for p in ((x1, y1), (x2, y1), (x2, y2), (x1, y2))) +
                  "</polygon>\n")
    i = text.index('<signal name="GND"')
    j = text.index("</signal>", i)
    return text[:j] + polys + text[j:]


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("-o", default=os.path.join(REPO, "testdata", "synth"))
    ap.add_argument("boards", nargs="+")
    a = ap.parse_args()
    for n in a.boards:
        text = open(os.path.join(GOLD, n, n + ".brd"), encoding="utf-8").read()
        for kind, fn in (("pre", pre), ("pour", pour)):
            out = os.path.join(a.o, "%s-%s.brd" % (n, kind))
            open(out, "w", encoding="utf-8", newline="\n").write(fn(text))
            print(out)
