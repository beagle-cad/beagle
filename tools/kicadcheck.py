"""An independent check of routed boards with KiCad (kicad-cli): each
Eagle board is imported and KiCad's DRC run on it; the report counts the
unconnected items (airwires KiCad finds) and the violations by type.
Types that come from KiCad's default rules and not from the routing
(track_width, silk..., courtyards, annular rings) are listed but mean
nothing here; unconnected items, shorting_items, tracks_crossing and
clearance are the ones to compare between a board routed by Beagle and
the same board routed by Eagle.

    python tools/kicadcheck.py [-o dir] board.brd ...
"""
import argparse
import collections
import json
import os
import subprocess

KICAD = os.environ.get("KICAD") or "kicad-cli"  # on PATH, or named by KICAD
ROUTING = ("shorting_items", "tracks_crossing", "clearance", "hole_clearance", "copper_edge_clearance")


def check(brd, out):
    name = os.path.splitext(os.path.basename(brd))[0]
    pcb = os.path.join(out, name + ".kicad_pcb")
    rep = os.path.join(out, name + ".json")
    r = subprocess.run([KICAD, "pcb", "import", "--format", "eagle", brd, "-o", pcb], capture_output=True, text=True)
    if not os.path.exists(pcb):
        return {"board": brd, "error": (r.stdout + r.stderr).strip()[-300:]}
    subprocess.run([KICAD, "pcb", "drc", "--format", "json", "--severity-all", "--refill-zones", "-o", rep, pcb],
                   capture_output=True, text=True)
    if not os.path.exists(rep):
        return {"board": brd, "error": "no DRC report"}
    d = json.load(open(rep, encoding="utf-8"))
    c = collections.Counter(v["type"] for v in d.get("violations", []))
    return {"board": brd, "unconnected": len(d.get("unconnected_items", [])),
            "routing": {k: c[k] for k in ROUTING if c[k]}, "other": {k: v for k, v in c.items() if k not in ROUTING}}


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("-o", default=os.path.join("out", "kicad"))
    ap.add_argument("boards", nargs="+")
    a = ap.parse_args()
    os.makedirs(a.o, exist_ok=True)
    for b in a.boards:
        r = check(b, a.o)
        if "error" in r:
            print("%-60s ERROR %s" % (os.path.basename(b), r["error"]))
        else:
            print("%-60s unconnected %3d  routing %s  (other %d)" % (os.path.basename(b), r["unconnected"], r["routing"], sum(r["other"].values())), flush=True)
