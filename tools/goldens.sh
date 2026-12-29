#!/bin/sh
# Regenerates golden outputs used by Beagle's comparison tests by running
# an Eagle 9.6.1 installation (invisibly, via refharness).
#
#   sh tools/goldens.sh            # everything
#   sh tools/goldens.sh synth      # images of the synthetic pair (testdata/golden/synth)
#   sh tools/goldens.sh calib      # the schematic calibration (testdata/calib)
#   sh tools/goldens.sh pair       # images of the validation folder's pair
#   sh tools/goldens.sh resave     # Eagle's re-saves of its own libraries and examples, and of that pair
#   sh tools/goldens.sh pour       # polygon pours of some of Eagle's examples
#
# The last three are made from drawings that are not in this repository:
# they write to the validation folder (BEAGLE_PRIVATE, see internal/testfix)
# and are skipped without one.
#
# Requires bin/refharness.exe (go build -o bin/refharness.exe ./tools/refharness).
set -e
cd "$(dirname "$0")/.."
H=./bin/refharness.exe
what=${1:-all}

# wants NAME [validation]: whether NAME is to be made.
wants() {
	[ "$what" = all ] || [ "$what" = "$1" ] || return 1
	if [ -n "$2" ] && [ -z "$BEAGLE_PRIVATE" ]; then
		echo "$1: skipped, needs a validation folder (BEAGLE_PRIVATE)"
		return 1
	fi
}

# private_name base|lib: the names of the validation folder's pair.
private_name() {
	sed -n "s/.*\"$1\": *\"\([^\"]*\)\".*/\1/p" "$BEAGLE_PRIVATE/testfix.json"
}

# images BOARD SCHEMATIC OUTDIR: an image a layer, for internal/raster.
images() {
	mkdir -p "$3"
	rm -f "$3"/*.png
	G=$(cd "$3" && cygpath -m "$PWD")
	b=$(basename "$1" .brd)
	W=$(mktemp -d)
	cp "$1" "$2" "$W/"
	WM=$(cygpath -m "$W")
	$H eagle -timeout 120s -- -C "SET PAD_NAMES OFF; DISPLAY NONE 1 17 18; EXPORT IMAGE '$G/$b.top.png' MONOCHROME 300; DISPLAY NONE 16 17 18; EXPORT IMAGE '$G/$b.bottom.png' MONOCHROME 300; DISPLAY NONE 20; EXPORT IMAGE '$G/$b.dimension.png' MONOCHROME 300; WRITE; QUIT;" "$WM/$b.brd"
	cmd="SET PAD_NAMES OFF;"
	for L in 91 94 95 96 97; do
		cmd="$cmd DISPLAY NONE $L; EXPORT IMAGE '$G/$b.sch.$L.png' MONOCHROME 300;"
	done
	$H eagle -timeout 120s -- -C "$cmd WRITE; QUIT;" "$WM/$b.sch"
	rm -rf "$W"
}

if wants resave validation; then
	# Eagle's own 9.6.1 re-saves of the corpus (writer fidelity tests).
	$H resave -out "$BEAGLE_PRIVATE/autodesk/testdata/golden/autodesk" eagle-9.6.1/cache/lbr eagle-9.6.1/examples
	# The outputs are laid out by the paths given: run from owner/.
	R=$(cygpath -m "$PWD")
	(cd "$BEAGLE_PRIVATE/owner" && BEAGLE_EAGLE_DIR=${BEAGLE_EAGLE_DIR:-$R/eagle-9.6.1} \
		"$R/bin/refharness.exe" resave -out testdata/golden/autodesk "sample/$(private_name lib).lbr" "sample/$(private_name base).sch")
fi

if wants pair validation; then
	S=$BEAGLE_PRIVATE/owner/sample/$(private_name base)
	images "$S.brd" "$S.sch" "$BEAGLE_PRIVATE/owner/testdata/golden/sample"
fi

if wants synth; then
	# The synthetic pair (tools/synthboards/genpair.py).
	images testdata/parity/base/synth-base.brd testdata/parity/base/synth-base.sch testdata/golden/synth
fi

if wants pour validation; then
	P=$BEAGLE_PRIVATE/autodesk/testdata/golden/autodesk/pour
	mkdir -p "$P"
	PM=$(cygpath -m "$P")
	for f in seeed/Base-Shield-V2/Base-Shield-v2 arduino/Arduino_MEGA2560_ref seeed/SeeeduinoV4.2/Seeeduino-v4.2; do
		b=$(basename "$f")
		cp "eagle-9.6.1/examples/projects/examples/$f.brd" "$P/$b.brd"
		rm -f "$P/$b.L1.png" "$P/$b.L16.png" "$P/$b.poured.brd"
		$H eagle -timeout 180s -- -C "SET PAD_NAMES OFF; RATSNEST; DISPLAY NONE 1; EXPORT IMAGE '$PM/$b.L1.png' MONOCHROME 300; DISPLAY NONE 16; EXPORT IMAGE '$PM/$b.L16.png' MONOCHROME 300; WRITE '$PM/$b.poured.brd'; QUIT;" "$PM/$b.brd" || true
	done
fi

if wants calib; then
	go run ./tools/calib gen -dir testdata/calib
	go run ./tools/calib run -dir testdata/calib
fi
