#!/bin/sh
# kicadgerb.sh [names...]: Beagle's Gerbers against KiCad's for the same
# routed board, an independent writer: KiCad imports Eagle's routed
# golden (testdata/golden/autoroute/<board>/<board>.brd) with its own
# Eagle reader and plots copper and solder masks; Beagle's CAM processor
# plots the same board with a CAM job; tools/gerbdiff.py (an RS-274X
# interpreter apart from both) draws each pair and counts the area only
# one of them covers. KiCad's import covers every via with solder mask,
# so the board is compared with Eagle's via stop limit raised (all vias
# covered in Beagle's plot too); KiCad plots without aperture macros.
KICAD="${KICAD:-kicad-cli}"
PY=${PY:-python}
OUT=${OUT:-/tmp/kicadgerb}
names=${*:-$(cd testdata/synth && ls *.brd | sed 's/\.brd$//')}
for n in $names; do
	d=$OUT/$n
	rm -rf "$d"
	mkdir -p "$d/kicad" "$d/beagle" "$d/k" "$d/b"
	brd=$d/$n.brd
	sed 's/"mlViaStopLimit" value="[^"]*"/"mlViaStopLimit" value="1000mil"/' testdata/golden/autoroute/$n/$n.brd > "$brd"
	"$KICAD" pcb import --format eagle "$brd" -o "$d/$n.kicad_pcb" > /dev/null 2>&1
	if grep -q 'layerSetup" value="(1\*2\*15\*16)' "$brd"; then
		job=testdata/camjobs/beagle-4layer.cam
		layers=F.Cu,In1.Cu,In2.Cu,B.Cu,F.Mask,B.Mask
		set -- top:_copper_l1.GTL:F_Cu.gtl in1:_copper_l2.G1:In1_Cu.g1 in2:_copper_l3.G2:In2_Cu.g2 \
			bottom:_copper_l4.GBL:B_Cu.gbl mask-top:_Soldermask_Top.GTS:F_Mask.gts mask-bottom:_Soldermask_Bot.GBS:B_Mask.gbs
	else
		job=testdata/camjobs/beagle-2layer.cam
		layers=F.Cu,B.Cu,F.Mask,B.Mask
		set -- top:.GTL:F_Cu.gtl bottom:.GBL:B_Cu.gbl mask-top:.GTS:F_Mask.gts mask-bottom:.GBS:B_Mask.gbs
	fi
	./bin/beaglecon.exe cam -job "$job" -o "$d/beagle" "$brd" > /dev/null 2>&1
	"$KICAD" pcb export gerbers --no-x2 --no-netlist --disable-aperture-macros -l "$layers" -o "$d/kicad/" "$d/$n.kicad_pcb" > /dev/null 2>&1
	for m in "$@"; do
		name=${m%%:*}; rest=${m#*:}; bs=${rest%%:*}; ks=${rest#*:}
		[ -f "$d/beagle/$n$bs" ] && cp "$d/beagle/$n$bs" "$d/b/$name.gbr"
		[ -f "$d/kicad/$n-$ks" ] && cp "$d/kicad/$n-$ks" "$d/k/$name.gbr"
	done
	echo "== $n"
	$PY tools/gerbdiff.py -png "$d/png" "$d/k" "$d/b" | sed 's/ eagle / kicad /'
done
