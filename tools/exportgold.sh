#!/bin/sh
# exportgold.sh file...: runs Eagle's EXPORT commands on a copy of each
# drawing on the hidden desktop, keeping the copy and the outputs in
# testdata/golden/export/NAME.EXT/ ($OUT/NAME.EXT/ when OUT is set), or for
# a drawing that is not under testdata/ in the same place of the validation
# folder (tools/eaglefiles.py): netlist, partlist, pinlist, netscript
# and spice netlist for drawings; script and directory for libraries.
# PYTHON names the Python to use.
PY=${PYTHON:-python}
T=$(dirname "$0")
for f in "$@"; do
	base=$(basename "$f"); ext=${base##*.}
	O=${OUT:-$("$PY" "$T/eaglefiles.py" results "$f" testdata/golden/export)}
	[ -n "$O" ] || exit 1
	G=$O/$base
	rm -rf "$G"; mkdir -p "$G"
	cp "$f" "$G/$base"; chmod u+w "$G/$base"
	case $ext in
	sch) cmds="EXPORT NETLIST netlist.txt; EXPORT PARTLIST partlist.txt; EXPORT PINLIST pinlist.txt; EXPORT NETSCRIPT netscript.scr; EXPORT SPICENETLIST spice.cir;" ;;
	brd) cmds="EXPORT NETLIST netlist.txt; EXPORT PARTLIST partlist.txt; EXPORT PINLIST pinlist.txt;" ;;
	lbr) cmds="EXPORT SCRIPT script.scr; EXPORT DIRECTORY directory.txt;" ;;
	esac
	RC=$("$PY" "$T/eaglefiles.py" settings) || exit 1
	# EXPORT writes relative names into the project directory: give full paths.
	W=$(cd "$G" && cygpath -m "$PWD")
	cmds=$(echo "$cmds" | sed -E "s#EXPORT ([A-Z]+) #EXPORT \1 $W/#g")
	./bin/refharness.exe eagle -timeout 300s -- -U "$RC" -C "$cmds QUIT;" "$W/$base" | tail -1
	ls "$G"
done
