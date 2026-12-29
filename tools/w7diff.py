"""What Eagle 9.6.1's WRITE 7 changes in a drawing: each file under SRC
against the copy Eagle saved for EAGLE 7.x under OUT (the same relative
path; refharness resave -write7), compared element by element (children
paired by tag in order). Prints, over all files, the attributes dropped,
added and changed and the elements dropped and added, by their path.

    python tools/w7diff.py SRC OUT [-v]
"""
import collections
import os
import sys
import xml.etree.ElementTree as ET

drop_attr = collections.Counter()
add_attr = collections.Counter()
chg_attr = collections.defaultdict(collections.Counter)
drop_el = collections.Counter()
add_el = collections.Counter()
text_chg = collections.Counter()
files_with = collections.defaultdict(set)


def short(p):
    # Paths by their last three tags.
    return "/".join(p.split("/")[-3:])


def walk(a, b, path, f):
    for k in a.attrib:
        if k not in b.attrib:
            drop_attr[short(path) + "@" + k] += 1
            files_with["drop " + short(path) + "@" + k].add(f)
        elif a.attrib[k] != b.attrib[k]:
            chg_attr[short(path) + "@" + k][(a.attrib[k][:40], b.attrib[k][:40])] += 1
            files_with["chg " + short(path) + "@" + k].add(f)
    for k in b.attrib:
        if k not in a.attrib:
            add_attr[short(path) + "@" + k + "=" + b.attrib[k][:30]] += 1
            files_with["add " + short(path) + "@" + k].add(f)
    if (a.text or "").strip() != (b.text or "").strip():
        text_chg[short(path)] += 1
    ga, gb = collections.OrderedDict(), collections.OrderedDict()
    for c in a:
        ga.setdefault(c.tag, []).append(c)
    for c in b:
        gb.setdefault(c.tag, []).append(c)
    for tag in list(ga) + [t for t in gb if t not in ga]:
        xa, xb = ga.get(tag, []), gb.get(tag, [])
        if tag in ("layer",):
            # Layers by number.
            ma = {c.get("number"): c for c in xa}
            mb = {c.get("number"): c for c in xb}
            for n in ma:
                if n in mb:
                    walk(ma[n], mb[n], path + "/" + tag, f)
                else:
                    drop_el[short(path + "/" + tag) + "#" + n] += 1
            for n in mb:
                if n not in ma:
                    add_el[short(path + "/" + tag) + "#" + n + " " + mb[n].get("name", "")] += 1
            continue
        for i in range(max(len(xa), len(xb))):
            if i < len(xa) and i < len(xb):
                walk(xa[i], xb[i], path + "/" + tag, f)
            elif i < len(xa):
                drop_el[short(path + "/" + tag)] += 1
                files_with["dropel " + short(path + "/" + tag)].add(f)
            else:
                add_el[short(path + "/" + tag)] += 1


def main():
    src, out = sys.argv[1], sys.argv[2]
    verbose = "-v" in sys.argv
    n = 0
    for root, _, fs in os.walk(src):
        for name in fs:
            if not name.lower().endswith((".brd", ".sch", ".lbr")):
                continue
            a = os.path.join(root, name)
            rel = os.path.relpath(a, src)
            b = None
            for r2, _, f2 in os.walk(out):
                q = os.path.normpath(os.path.join(r2, name))
                if name in f2 and q != os.path.normpath(a) and q.endswith(os.path.normpath(rel)):
                    b = os.path.join(r2, name)
            if b is None:
                continue
            try:
                ta, tb = ET.parse(a).getroot(), ET.parse(b).getroot()
            except ET.ParseError:
                continue  # a binary (EAGLE 5) original
            n += 1
            walk(ta, tb, "eagle", name)
    print(n, "files")
    for title, c in (("attributes dropped", drop_attr), ("elements dropped", drop_el), ("elements added", add_el),
                     ("attributes added", add_attr), ("texts changed", text_chg)):
        print("==", title)
        for k, v in c.most_common():
            nf = len(files_with.get("drop " + k, files_with.get("dropel " + k, ())))
            print("  %6d %s%s" % (v, k, "  (%d files)" % nf if nf else ""))
    print("== attributes changed")
    for k, c in sorted(chg_attr.items(), key=lambda kv: -sum(kv[1].values())):
        print("  %6d %s" % (sum(c.values()), k))
        for (x, y), m in c.most_common(6 if verbose else 3):
            print("         %5d %r -> %r" % (m, x, y))


if __name__ == "__main__":
    main()
