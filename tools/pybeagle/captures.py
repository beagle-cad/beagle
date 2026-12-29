"""Where captures of Eagle's UI are written and found
(tools/refharness/uisteps makes them, the comparison tools here read them).

They are pictures and texts of Autodesk's program, so none is ever kept in
the repository. With a validation folder (BEAGLE_PRIVATE, see testfix.py)
they go into it: those made on the validation pair under
owner/docs/ref/eagle-ui, those on the synthetic pair
(BEAGLE_TESTDATA=synth) under autodesk/docs/ref/eagle-ui-synth, those that
show neither (an empty drawing, the library fixtures, Eagle's examples)
under autodesk/docs/ref/eagle-ui. Without one they go under out/ref/."""
import os

import testfix

REPO = testfix.REPO


def _dirs():
    if not testfix.PRIVATE:
        ref = os.path.join(REPO, "out", "ref")
        return os.path.join(ref, "eagle-ui-synth"), os.path.join(ref, "eagle-ui")
    shared = os.path.join(testfix.PRIVATE, "autodesk", "docs", "ref")
    pair = (os.path.join(shared, "eagle-ui-synth") if testfix.SYNTH else
            os.path.join(testfix.PRIVATE, "owner", "docs", "ref", "eagle-ui"))
    return os.path.normpath(pair), os.path.normpath(os.path.join(shared, "eagle-ui"))


# Captures on the schematic and board pair, and those without it.
PAIR, COMMON = _dirs()


def find(*p):
    """A capture by its path under eagle-ui: the pair's, else the common
    one; its place among the pair's when there is none. (Ask for files: a
    folder may be in two places, part of its files in each.)"""
    p = os.path.join(*p)
    for q in (os.path.join(PAIR, p), testfix.ui(os.path.join(REPO, "docs", "ref", "eagle-ui", p)),
              os.path.join(COMMON, p)):
        if os.path.exists(q):
            return q
    return os.path.join(PAIR, p)


def outdir(drawing, *p):
    """Where captures on a drawing go (p: the path under eagle-ui): with
    the pair's when it is of the pair (named "{base}", or found), is
    another private drawing, or there is none (the Control Panel, which
    lists the folders of the settings in use), else with the common ones."""
    if not drawing:
        return os.path.join(PAIR, *p)
    d = drawing
    private = testfix.PRIVATE and os.path.abspath(d).startswith(
        os.path.abspath(os.path.join(testfix.PRIVATE, "owner")) + os.sep)
    ofpair = "{" in d or os.path.basename(d).startswith(testfix.NAME)
    return os.path.join(PAIR if ofpair or private else COMMON, *p)
