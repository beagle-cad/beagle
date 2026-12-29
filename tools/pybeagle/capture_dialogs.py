"""Capture Beagle's dialogs as tools/refharness/uisteps/capture.py captures
Eagle's: each dialog's picture and its controls, under
<out>/<name>/ (default: a temporary directory).

    python tools/pybeagle/capture_dialogs.py [-out dir] [name ...]
"""
import os
import shutil
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from beagle import Beagle, REPO  # noqa: E402

# (The step scripts at the end of the path: they have a menus.py too.)
sys.path.append(os.path.join(REPO, "tools", "refharness", "uisteps"))
import objects  # noqa: E402
from capture import P, at  # noqa: E402  (the points Eagle's captures click)

BASE = os.path.join(REPO, "testdata", "parity", "base")

# name: (drawing, commands run in turn; the last one opens the dialog;
# "@tb:NAME" clicks a toolbar button, "@type:TEXT" types into the command
# line)
CASES = {
    "sch-info-net": ("{base}.sch", ["GRID MM;", "INFO %s;" % at("net")]),
    "sch-info-bus": (P["bus"][0], ["GRID MM;", "INFO %s;" % at("bus")]),
    "brd-info-polyedge": ("{base}.brd", ["GRID MM;", "INFO %s;" % at("polyedge")]),
    "brd-display": ("{base}.brd", ["DISPLAY;"]),
    "brd-set": ("{base}.brd", ["SET;"]),
    "brd-assign": ("{base}.brd", ["ASSIGN;"]),
    "brd-print": ("{base}.brd", ["PRINT;"]),
    "brd-add": ("{base}.brd", ["ADD;"]),
    "brd-replace": ("{base}.brd", ["REPLACE;"]),
    "brd-info": ("{base}.brd", ["INFO R1;"]),
    "brd-error": ("{base}.brd", ["@type:FOO"]),
    "brd-name": ("{base}.brd", ["GRID MM;", "NAME " + at("r1")]),
    "brd-value": ("{base}.brd", ["GRID MM;", "VALUE " + at("r1")]),
    "brd-grid": ("{base}.brd", ["@tb:GRIDSET"]),
    "brd-cam": ("{base}.brd", ["@tb:CAM"]),
    "brd-drc": ("{base}.brd", ["DRC;"]),
    "brd-auto": ("{base}.brd", ["AUTO"]),
    "sch-display": ("{base}.sch", ["DISPLAY;"]),
    "sch-add": ("{base}.sch", ["ADD;"]),
    "sch-erc": ("{base}.sch", ["ERC;"]),
    "sch-info": ("{base}.sch", ["INFO R1;"]),
    "sch-variant": ("{base}.sch", ["VARIANT;"]),
    "sch-invoke": ("{base}.sch", ["GRID MM;", "DELETE %s;" % at("power gate"), "INVOKE " + at("gate")]),
    "sch-text": ("{base}.sch", ["TEXT"]),
    "sch-name-net": ("{base}.sch", ["GRID MM;", "NAME " + at("segment")]),
    "sch-name-net1": ("{base}.sch", ["GRID MM;", "NAME " + at("one segment")]),
    "sch-replace": ("{base}.sch", ["REPLACE;"]),
    "sch-print": ("{base}.sch", ["PRINT;"]),
    "sch-board": ("{base}.sch", ["BOARD;"]),
    "brd-variant": ("{base}.brd", ["VARIANT;"]),
    "lbr-connect": ("beagle-test.lbr", ["EDIT R.dev;", "CONNECT;"]),
    "lbr-add": ("beagle-test.lbr", ["EDIT R.dev;", "ADD;"]),
    "lbr-technology": ("beagle-test.lbr", ["EDIT R.dev;", "TECHNOLOGY;"]),
    "lbr-package": ("beagle-test.lbr", ["EDIT R.dev;", "PACKAGE;"]),
    "lbr-attribute": ("beagle-test.lbr", ["EDIT R.dev;", "ATTRIBUTE;"]),
    "opt-3": ("{base}.brd", ["@menu:Options/User interface..."]),
    "cp-opt-1": (None, ["@cpmenu:Options/Directories..."]),
    "cp-opt-2": (None, ["@cpmenu:Options/Backup / Locking..."]),
    "cp-opt-3": (None, ["@cpmenu:Options/User interface..."]),
    "cp-opt-6": (None, ["@cpmenu:Options/Directories..."]),
    "cp-opt-7": (None, ["@cpmenu:Options/Backup / Locking..."]),
    "opt-1": ("{base}.brd", ["@menu:Options/Assign..."]),
    "opt-2": ("{base}.brd", ["@menu:Options/Set..."]),
    "brd-main": ("{base}.brd", []),
    "brd-assign-change": ("{base}.brd", ["ASSIGN;", "@click:dlg:Change"]),
    "brd-assign-new": ("{base}.brd", ["ASSIGN;", "@click:dlg:New"]),
    "brd-cam-assembly": ("{base}.brd", ["@tb:CAM", "@click:tree:Assembly"]),
    "brd-cam-drill": ("{base}.brd", ["@tb:CAM", "@click:item:Auto Drill"]),
    "brd-cam-gerber-group": ("{base}.brd", ["@tb:CAM", "@click:tree:Gerber"]),
    "brd-cam-drill-group": ("{base}.brd", ["@tb:CAM", "@click:tree:Drill"]),
    "brd-cam-gerber": ("{base}.brd", ["@tb:CAM", "@click:item:Top Copper"]),
    "brd-cam-legacy": ("{base}.brd", ["@tb:CAM", "@click:tree:Legacy"]),
    "brd-cam-pnp": ("{base}.brd", ["@tb:CAM", "@click:item:Pick and Place"]),
    "brd-cam-drawings": ("{base}.brd", ["@tb:CAM", "@click:tree:Drawings"]),
    "brd-cam-profile": ("{base}.brd", ["@tb:CAM", "@click:item:Profile"]),
    "lbr-attribute-new": ("beagle-test.lbr", ["EDIT R.dev;", "ATTRIBUTE;", "@click:dlg:New"]),
    "lbr-package-import": ("beagle-test.lbr", ["EDIT R.dev;", "PACKAGE;", "@click:dlg:Import..."]),
    "lbr-padarray": ("beagle-test.lbr", ["EDIT R0805.pac;", "PADARRAY;"]),
    "lbr-smdarray": ("beagle-test.lbr", ["EDIT R0805.pac;", "SMDARRAY;"]),
    "lbr-pinarray": ("beagle-test.lbr", ["EDIT R.sym;", "PINARRAY;"]),
    "sch-export-again": ("{base}.sch", ["EXPORT NETLIST net.txt;", "EXPORT NETLIST net.txt;"]),
    "sch-name-join": ("{base}.sch", ["GRID MM;", "NAME 'GND' " + at("segment")]),
    "sch-remove-sheet": ("{base}.sch", ["REMOVE .s1;"]),
    "sch-supply": ("{base}.sch", ["GRID MM;", "NET (299.72 0) (309.88 0);",
                                      "ADD GND@beagle-test (309.88 -2.54)"]),
    "sch-variant-new": ("{base}.sch", ["VARIANT;", "@click:dlg:New..."]),
    "sch-variant2": ("{base}.sch", ["VARIANT +V1;", "VARIANT V1 C1 NOPOPULATE;", "VARIANT;"]),
    "sch-info-netclass": ("{base}.sch", ["GRID MM;", "INFO %s;" % at("net"), "@click:dlg:..."]),
}


def capture(name, out):
    drawing, cmds = CASES[name]
    d = os.path.join(out, name)
    os.makedirs(d, exist_ok=True)
    files = []
    if drawing:
        src = objects.ref(drawing)
        files = [os.path.join(d, os.path.basename(src))]
        shutil.copy(src, files[0])
    b = Beagle.launch(files, single=False, libpath=[BASE], invisible=False if not files else None)
    try:
        w = {"title": "", "number": 0}
        if files:
            w = b.state()["windows"][0]
            b.front(w["number"])
        b.wait(5)
        before = set(x["name"] for x in b.windows())
        for c in cmds:
            if c.startswith("@type:"):
                # Typed into the command line (an error shows its box).
                b.native_click("field:Command@" + w["title"])
                b.wait(3)
                b.type(c[6:])
                b.key("enter")
            elif c.startswith("@menu:") or c.startswith("@cpmenu:"):
                # A menu and its item ("@menu:Options/User interface..."),
                # in the drawing's window or the Control Panel's.
                menu, item = c.split(":", 1)[1].split("/", 1)
                where = w["title"] if c.startswith("@menu:") else "##MainMenuBar"
                b.native_click("menu:%s@%s" % (menu, where))
                b.wait(5)
                b.native_click("item:" + item)
            elif c.startswith("@click:"):
                # A control of a dialog opened by an earlier step.
                b.native_click(c[7:])
            elif c.startswith("@"):
                b.native_click(c[1:] + "@" + w["title"])
            else:
                b.exec_(c, window=w["number"])
            b.wait(8)
        new = [x for x in b.windows() if x["name"] not in before and not x["tooltip"]
               and not x["name"].startswith("##Menu")]
        names = [n["name"] for n in new]

        def dump(suffix):
            b.screenshot(os.path.join(d, "beagle%s.png" % suffix))
            # Each control's place in its dialog (for dialog_layout.py).
            wins = {x["name"]: x for x in b.windows()}
            with open(os.path.join(d, "beagle%s-pos.txt" % suffix), "w", encoding="utf-8") as fh:
                for x in b.buttons():
                    win = wins.get(x["window"])
                    if x["window"] in names and win:
                        fh.write(chr(9).join([x["window"], x["name"]] + [str(round(v)) for v in (
                            x["x"] - win["x"], x["y"] - win["y"], x["w"], x["h"])]) + chr(10))
            with open(os.path.join(d, "beagle%s.txt" % suffix), "w", encoding="utf-8") as fh:
                for x in new:
                    fh.write("WINDOW %s\n" % x["name"])
                for x in sorted(b.buttons(), key=lambda x: (x["window"], x["y"], x["x"])):
                    if x["window"] in names:
                        on = ""
                        if x["name"].startswith("check:"):
                            on = " on" if x.get("open") else " off"
                        fh.write("%s | %s%s%s%s\n" % (x["window"], x["name"], on, " disabled" if x.get("disabled") else "",
                                                      " = %r" % x["value"] if "value" in x else ""))

        dump("")
        # Each tab, as Eagle's capture does.
        tabs = [x["name"] for x in b.buttons() if x["window"] in names and x["name"].startswith("tab:")]
        for t in tabs:
            b.native_click("%s@%s" % (t, names[0]))
            b.wait(5)
            dump("-tab-" + t[4:])
        return names
    finally:
        b.close()


def main(args):
    out = tempfile.mkdtemp(prefix="beagle-dialogs-")
    if args[:1] == ["-out"]:
        out, args = args[1], args[2:]
    for name in args or sorted(CASES):
        try:
            print(name, "|", capture(name, out))
        except Exception as e:  # keep going
            print(name, "| error:", e)
    print("in", out)


if __name__ == "__main__":
    main(sys.argv[1:])
