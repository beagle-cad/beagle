"""Eagle 9.6.1's status bar prompts in the library editor and of PASTE
(refharness ui; prompts.py's "first" capture for the editors it does not
open): each command typed at an empty spot of a footprint, a symbol or a
device of beagle-test.lbr, then a click, a move, a second click and a move;
and PASTE in a board after CUT of a group. Output under
eagle-ui/prompts/lib-<editor>/, libprompts.md.

    python tools/refharness/uisteps/libprompts.py [-each] [pac|sym|dev|paste[:N,...]]

-each runs every command in an Eagle of its own (one session's commands
can leave things behind for the next: PAD's UNDO, TEXT's dialog, the
array dialogs' dead command line); ":N,..." captures only those commands.
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
import prompts  # noqa: E402
import tools  # noqa: E402

OUT = prompts.OUT
LBR = os.path.join(objects.BASE, "beagle-test.lbr")
CMDLINE = objects.CMDLINE
# editor: (file, window title part, setup commands, commands)
EDITORS = {
    "pac": (LBR, "beagle-test", ["EDIT R0805.pac;"],
            # The array commands' dialogs leave Eagle's command line dead
            # (as PATTERN's): they come last.
            ["PAD", "SMD", "HOLE", "POLYGON", "TEXT", "NAME", "CHANGE SHAPE OCTAGON", "CHANGE ROUNDNESS 50",
             "SMDARRAY", "PADARRAY"]),
    "sym": (LBR, "beagle-test", ["EDIT R.sym;"],
            ["PIN", "NAME", "CHANGE DIRECTION IN", "CHANGE LENGTH SHORT", "CHANGE FUNCTION DOT",
             "CHANGE VISIBLE PAD", "CHANGE SWAPLEVEL 1", "PINARRAY"]),
    "dev": (LBR, "beagle-test", ["EDIT R.dev;"],
            ["ADD", "NAME", "CHANGE ADDLEVEL MUST", "CHANGE SWAPLEVEL 1", "PREFIX", "VALUE"]),
    "paste": (prompts.WINDOWS["brd"][0], "Board", ["GROUP ALL;", "CUT (0 0);"], ["PASTE"]),
}


def capture(ed, only=None, fresh=True):
    """Capture ed's commands (only: their indexes) in one Eagle; fresh
    starts the editor's directory anew."""
    path, title, setup, cmds = EDITORS[ed]
    d = objects.outdir(path, "prompts", "lib-" + ed)
    if fresh and os.path.exists(d):
        shutil.rmtree(d)
    os.makedirs(d, exist_ok=True)
    drawing = os.path.basename(path)
    shutil.copy(path, os.path.join(d, drawing))
    steps = ["wait " + title, "activate", CMDLINE, "type GRID MM;", "key enter", "sleep 800"]
    for c in setup:
        steps += [CMDLINE, "type " + c, "key enter", "sleep 1500"]
    steps += ["wait " + title, "mark", CMDLINE, "type WINDOW FIT;", "key enter", "sleep 800"]
    for i, cmd in enumerate(cmds):
        if only is not None and i not in only:
            continue
        p = "c%02d" % i
        steps += ["mark", CMDLINE, "type " + cmd, "key enter", "sleep 900"]
        for act, acts in prompts.FIRST_ACTIONS:
            # The canvas, not the largest pane: in the library editor that
            # is the canvas with the Description under it.
            steps += [a.format(p=p).replace("largest:Custom", "canvas:Custom") for a in acts] + [
                "sleep 500", "dump %s-%s.txt" % (p, act),
                "closenew %s-%s-closed.txt" % (p, act)]
        steps += ["key esc", "key esc", "key esc", "sleep 300", "closenew", CMDLINE, "type UNDO;", "key enter",
                  "sleep 500"]
    tag = "" if only is None else "-" + "-".join("%02d" % i for i in sorted(only))
    sf = os.path.join(d, "steps%s.txt" % tag)
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "900s", "--", os.path.join(d, drawing)],
                       capture_output=True, text=True)
    open(os.path.join(d, "run%s.log" % tag), "w").write(r.stdout + r.stderr)
    print(ed + tag, "rc", r.returncode, flush=True)


def report():
    out = ["# Eagle 9.6.1 prompts in the library editor and of PASTE (tools/refharness/uisteps/libprompts.py)", ""]
    for ed, (_, _, _, cmds) in EDITORS.items():
        d = objects.find("prompts", "lib-" + ed)
        if not os.path.isdir(d):
            continue
        out += ["## " + ed, ""]
        for i, cmd in enumerate(cmds):
            parts = []
            for act, _ in prompts.FIRST_ACTIONS:
                st, _ = tools.status(os.path.join(d, "c%02d-%s.txt" % (i, act)))
                if st is None:
                    continue
                c = prompts.closed(os.path.join(d, "c%02d-%s-closed.txt" % (i, act)))
                parts.append("%s: %s%s" % (act, (st or "").strip(), " [opened: %s]" % c if c else ""))
            out.append("- %s: %s" % (cmd, " | ".join(parts)))
        out.append("")
    os.makedirs(OUT, exist_ok=True)
    open(os.path.join(OUT, "libprompts.md"), "w", encoding="utf-8").write("\n".join(out))
    print("\n".join(out))


if __name__ == "__main__":
    args = sys.argv[1:]
    each = "-each" in args
    args = [a for a in args if a != "-each"]
    for a in args or list(EDITORS):
        e, _, idx = a.partition(":")
        only = [int(n) for n in idx.split(",")] if idx else None
        if each:
            for k, i in enumerate(only if only is not None else range(len(EDITORS[e][3]))):
                capture(e, [i], fresh=only is None and k == 0)
        else:
            capture(e, only, fresh=only is None)
    report()
