"""End-to-end test of Beagle through its automation API.

A user's whole job, done through the GUI: make a library (packages,
symbols, devices), draw a schematic with it (a 555 LED flasher with a
7400, resistors, capacitors, LEDs and a header), create the board, place
the parts, route it with the autorouter and run the CAM processor.

    python test_e2e.py            (needs bin/beagle.exe and bin/refharness.exe)

Screenshots of each step go to the directory in BEAGLE_E2E_OUT (default:
a temporary directory, printed at the end).
"""

import glob
import os
import re
import shutil
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from beagle import Beagle, BeagleError, REPO  # noqa: E402

# --- the library ---------------------------------------------------------------

# Coordinates in inches (GRID INCH 0.1).
LIBRARY = r"""
GRID INCH 0.05;
EDIT DIL8.pac;
CHANGE DRILL 0.032;
PAD 0.06 round '1' (-0.15 -0.15);
PAD 0.06 round '2' (-0.05 -0.15);
PAD 0.06 round '3' (0.05 -0.15);
PAD 0.06 round '4' (0.15 -0.15);
PAD 0.06 round '5' (0.15 0.15);
PAD 0.06 round '6' (0.05 0.15);
PAD 0.06 round '7' (-0.05 0.15);
PAD 0.06 round '8' (-0.15 0.15);
LAYER 21;
LINE 0.01 (-0.2 -0.1) (0.2 -0.1) (0.2 0.1) (-0.2 0.1) (-0.2 -0.1);
LAYER 25;
TEXT '>NAME' (-0.2 0.2);
LAYER 27;
TEXT '>VALUE' (-0.2 -0.25);

EDIT NE555.sym;
LAYER 94;
LINE 0.01 (-0.4 -0.3) (0.4 -0.3) (0.4 0.3) (-0.4 0.3) (-0.4 -0.3);
PIN 'TRIG' in middle R0 (-0.6 0.2);
PIN 'THRES' in middle R0 (-0.6 0.1);
PIN 'CTRL' in middle R0 (-0.6 0);
PIN 'RESET' in middle R0 (-0.6 -0.1);
PIN 'DISCH' oc middle R0 (-0.6 -0.2);
PIN 'OUT' out middle R180 (0.6 0);
PIN 'VCC' pwr middle R270 (0 0.5);
PIN 'GND' pwr middle R90 (0 -0.5);
LAYER 95;
TEXT '>NAME' (-0.4 0.35);
LAYER 96;
TEXT '>VALUE' (-0.4 -0.4);

EDIT NE555.dev;
ADD NE555 'G$1' (0 0);
PREFIX 'U';
PACKAGE DIL8 N;
CONNECT G$1.GND 1 G$1.TRIG 2 G$1.OUT 3 G$1.RESET 4 G$1.CTRL 5 G$1.THRES 6 G$1.DISCH 7 G$1.VCC 8;

EDIT LED3.pac;
CHANGE DRILL 0.032;
PAD 0.065 round 'A' (-0.05 0);
PAD 0.065 square 'K' (0.05 0);
LAYER 21;
CIRCLE 0.01 (0 0) (0.1 0);
LAYER 25;
TEXT '>NAME' (-0.1 0.15);

EDIT LED.sym;
LAYER 94;
LINE 0.01 (-0.1 0.05) (0.1 0.05) (0 -0.1) (-0.1 0.05);
LINE 0.01 (-0.1 -0.1) (0.1 -0.1);
PIN 'A' pas short R270 (0 0.2);
PIN 'C' pas short R90 (0 -0.25);
LAYER 95;
TEXT '>NAME' (0.15 0);

EDIT LED.dev;
ADD LED 'G$1' (0 0);
PREFIX 'LED';
PACKAGE LED3 3MM;
CONNECT G$1.A A G$1.C K;

EDIT HDR6.pac;
CHANGE DRILL 0.04;
PAD 0.07 square '1' (0 -0.25);
PAD 0.07 round '2' (0 -0.15);
PAD 0.07 round '3' (0 -0.05);
PAD 0.07 round '4' (0 0.05);
PAD 0.07 round '5' (0 0.15);
PAD 0.07 round '6' (0 0.25);
LAYER 21;
LINE 0.01 (-0.05 -0.3) (0.05 -0.3) (0.05 0.3) (-0.05 0.3) (-0.05 -0.3);
LAYER 25;
TEXT '>NAME' (-0.05 0.35);

EDIT HDR6.sym;
LAYER 94;
LINE 0.01 (-0.1 -0.3) (0.1 -0.3) (0.1 0.3) (-0.1 0.3) (-0.1 -0.3);
PIN '1' pas short R0 (-0.2 0.25);
PIN '2' pas short R0 (-0.2 0.15);
PIN '3' pas short R0 (-0.2 0.05);
PIN '4' pas short R0 (-0.2 -0.05);
PIN '5' pas short R0 (-0.2 -0.15);
PIN '6' pas short R0 (-0.2 -0.25);
LAYER 95;
TEXT '>NAME' (-0.1 0.35);

EDIT HDR6.dev;
ADD HDR6 'G$1' (0 0);
PREFIX 'J';
PACKAGE HDR6 P;
CONNECT G$1.1 1 G$1.2 2 G$1.3 3 G$1.4 4 G$1.5 5 G$1.6 6;
"""

# --- the schematic ---------------------------------------------------------------

# Parts: name, device@library, position (inches), extra commands.
PARTS = [
    ("U1", "NE555N@e2e", (3.0, 3.0)),
    ("R1", "R@beagle-test", (1.5, 4.0)),
    ("R2", "R@beagle-test", (1.5, 3.5)),
    ("C1", "C-DIP@beagle-test", (1.5, 2.5)),
    ("C2", "C-DIP@beagle-test", (1.5, 2.0)),
    ("R3", "R@beagle-test", (4.5, 3.5)),
    ("R4", "R@beagle-test", (4.5, 2.5)),
    ("LED1", "LED3MM@e2e", (5.5, 3.5)),
    ("LED2", "LED3MM@e2e", (5.5, 2.5)),
    ("IC1", "7400LSN@beagle-test", (3.0, 1.0)),
    ("J1", "HDR6P@e2e", (6.5, 1.5)),
]

# Nets: name, then (part, pin) pairs joined one after the other. Pins of
# multi-gate parts are "GATE.PIN".
NETS = [
    ("VCC", [("U1", "VCC"), ("U1", "RESET"), ("R1", "1"), ("J1", "1"), ("IC1", "P.VCC")]),
    ("GND", [("U1", "GND"), ("C1", "2"), ("C2", "2"), ("LED1", "C"), ("LED2", "C"), ("J1", "2"), ("IC1", "P.GND")]),
    ("DIS", [("U1", "DISCH"), ("R1", "2"), ("R2", "1"), ("J1", "6")]),
    ("TH", [("U1", "THRES"), ("U1", "TRIG"), ("R2", "2"), ("C1", "1"), ("J1", "5")]),
    ("CV", [("U1", "CTRL"), ("C2", "1")]),
    ("CLK", [("U1", "OUT"), ("IC1", "A.I0"), ("IC1", "A.I1"), ("R3", "1"), ("J1", "3")]),
    ("NCLK", [("IC1", "A.O"), ("IC1", "B.I0"), ("IC1", "B.I1"), ("R4", "1"), ("J1", "4")]),
    ("LA", [("R3", "2"), ("LED1", "A")]),
    ("LB", [("R4", "2"), ("LED2", "A")]),
]


class EndToEnd(unittest.TestCase):

    @classmethod
    def setUpClass(cls):
        cls.out = os.environ.get("BEAGLE_E2E_OUT") or tempfile.mkdtemp(prefix="beagle-e2e-")
        cls.work = tempfile.mkdtemp(prefix="beagle-e2e-work-")
        cls.libdir = os.path.join(cls.work, "lbr")
        os.makedirs(cls.libdir)
        shutil.copy(os.path.join(REPO, "testdata", "parity", "base", "beagle-test.lbr"), cls.libdir)
        print("screenshots in", cls.out)

    def shot(self, b, name, window=0):
        """The whole screen, and the drawing's own canvas fitted."""
        b.screenshot(os.path.join(self.out, name + "-screen.png"))
        if window:
            b.exec_("WINDOW FIT;", window=window)
            b.canvas(os.path.join(self.out, name + ".png"), window=window)

    def test_flasher(self):
        lib = os.path.join(self.libdir, "e2e.lbr")
        sch = os.path.join(self.work, "flasher.sch")
        brd = os.path.join(self.work, "flasher.brd")
        with Beagle.launch([lib], libpath=[self.libdir]) as b:
            # 1. The library, made with the library commands.
            b.exec_(LIBRARY)
            b.exec_("WRITE;")
            self.shot(b, "1-library", window=b.window(kind="library")["number"])
            self.assertTrue(os.path.exists(lib), "library not written")

            # 2. The schematic.
            b.open(sch)
            win = b.window(kind="schematic")["number"]
            b.exec_("GRID INCH 0.1;", window=win)
            for name, dev, (x, y) in PARTS:
                b.exec_("ADD '%s' '%s' (%g %g);" % (dev, name, x, y), window=win)
                b.key("esc")
            # The 7400's second gate and its power gate.
            b.exec_("INVOKE IC1 B (3.0 0.3);", window=win)
            b.exec_("INVOKE IC1 P (4.0 0.6);", window=win)
            b.exec_("GRID MM; SET WIRE_BEND 2;", window=win)
            for net, pins in NETS:
                where = []
                for part, pin in pins:
                    gate = None
                    if "." in pin:
                        gate, pin = pin.split(".", 1)
                    pos = [p for p in b.pins(part, window=win)
                           if p["name"] == pin and (gate is None or p.get("gate") == gate)]
                    self.assertTrue(pos, "no pin %s %s" % (part, pin))
                    where.append((pos[0]["x"], pos[0]["y"]))
                for (x1, y1), (x2, y2) in zip(where, where[1:]):
                    b.exec_("NET '%s' (%g %g) (%g %g);" % (net, x1, y1, x2, y2), window=win)
            b.exec_("ERC;", window=win)
            self.shot(b, "2-schematic", window=win)
            b.exec_("WRITE;", window=win)

            # 3. The board from the schematic, with the parts placed on it.
            b.exec_("BOARD;", window=win)
            st = b.wait_until(lambda s: any(w.get("kind") == "board" for w in s["windows"]) or
                              any("Warning" in (w.get("dialogs") or []) for w in s["windows"]), timeout=30)
            if any("Warning" in (w.get("dialogs") or []) for w in st["windows"]):
                b.button("dlg:Yes")
            bw = b.wait_until(lambda s: any(w.get("kind") == "board" for w in s["windows"]), timeout=30)
            board = [w for w in bw["windows"] if w.get("kind") == "board"][0]["number"]
            b.exec_("GRID INCH 0.05;", window=board)
            places = {"U1": (1.2, 1.5), "R1": (0.5, 2.4), "R2": (0.5, 2.1), "C1": (0.5, 1.6),
                      "C2": (0.5, 1.0), "R3": (2.0, 2.4), "R4": (2.0, 1.9), "LED1": (2.8, 2.4),
                      "LED2": (2.8, 1.8), "IC1": (1.6, 0.6), "J1": (3.5, 1.2)}
            for name, (x, y) in places.items():
                b.exec_("MOVE %s (%g %g);" % (name, x, y), window=board)
            b.exec_("RATSNEST;", window=board)
            self.shot(b, "3-board-placed", window=board)

            # 4. Route: TopRouter off, Effort Low.
            ctl = os.path.join(self.work, "quick.ctl")
            b.exec_("AUTO SAVE '%s';" % ctl, window=board)
            with open(ctl) as f:
                text = f.read()
            # The file pads its values ("TopRouterVariant=    1").
            text, n = re.subn(r"(TopRouterVariant\s*=\s*)\d+", r"\g<1>0", text)
            self.assertEqual(n, 1, "no TopRouterVariant in the control file")
            text = re.sub(r"(Efforts\s*=\s*)\d+", r"\g<1>0", text)
            with open(ctl, "w") as f:
                f.write(text)
            b.exec_("AUTO LOAD '%s'; AUTO;" % ctl, window=board)
            st = b.wait_until(lambda s: not any((w.get("autorouter") or {}).get("running") for w in s["windows"]),
                              timeout=900)
            auto = [w for w in st["windows"] if w.get("kind") == "board"][0].get("autorouter")
            self.assertIsNotNone(auto, "the Routing Variants dialog did not open")
            self.shot(b, "4-routed", window=board)
            b.button("dlg:End Job")
            b.wait(5)
            b.exec_("WRITE;", window=board)
            # Recorded here and failed at the end, so CAM is still tested.
            problems = []
            if auto["percent"] < 99.9:
                problems.append("routing finished at %.1f%%" % auto["percent"])

            # 5. CAM: the processor with Beagle's default job.
            b.front(board)
            b.button("tb:CAM")
            b.wait(5)
            # Eagle's Export to Project Directory: no question, then "Job
            # processed successfully!".
            b.button("check:Export to Project Directory")
            b.wait(5)
            b.button("dlg:Process Job")
            b.wait(10)
            b.button("dlg:OK")
            b.wait(5)
            self.shot(b, "5-cam")
            cams = [w for w in b.state()["windows"] if w.get("kind") == "cam"]
            self.assertTrue(cams and cams[0]["files"] > 0, "CAM wrote nothing: %s" % (cams and cams[0]["message"]))

            self.shot(b, "6-board-final", window=board)
        files = glob.glob(os.path.join(self.work, "*"))
        names = " ".join(os.path.basename(f) for f in files)
        self.assertTrue(any(f.lower().endswith((".gbr", ".gtl", ".cmp")) for f in files) or
                        os.path.isdir(os.path.join(self.work, "CAMOutputs")),
                        "no Gerber files among: " + names)
        self.assertEqual(problems, [])


if __name__ == "__main__":
    unittest.main()
