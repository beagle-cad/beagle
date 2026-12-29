# FreeCAD check of a STEP file Beagle wrote (run by FreeCADCmd): each solid
# read back valid and closed, with its volume, and the whole's bounds.
#
#   FreeCADCmd tools/stepcheck.py file.step
import sys
import Part

path = sys.argv[-1]
shape = Part.Shape()
shape.read(path)
bad = 0
solids = shape.Solids
for i, s in enumerate(solids):
    ok = s.isValid() and s.Volume > 0 and s.Shells[0].isClosed()
    if not ok:
        bad += 1
    if not ok or i == 0:
        print("solid %d: valid %s closed %s volume %.3f faces %d" % (i, s.isValid(), s.Shells[0].isClosed(), s.Volume, len(s.Faces)))
b = shape.BoundBox
print("%d solids, %d bad; bounds x %.2f..%.2f y %.2f..%.2f z %.2f..%.2f" % (len(solids), bad, b.XMin, b.XMax, b.YMin, b.YMax, b.ZMin, b.ZMax))
