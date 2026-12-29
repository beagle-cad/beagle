# Tests, and the autorouter benchmarks: Beagle's router against Eagle's
# results on the same boards, summarized in a markdown report. Run with GNU
# make from a POSIX shell (Git Bash with mingw32-make on Windows), e.g.
#
#   make test                      # go vet and go test on the synthetic data
#   make test-private              # the same with a validation folder (BEAGLE_PRIVATE)
#   make dist                      # the release archive (dist/)
#   make autoroute-bench-quick     # a few minutes
#   make autoroute-bench           # every board
#   make autoroute-bench BOARDS="synth-crossover synth-sensor-hub"
#
# Reports and logs go to $(OUT) (out/autoroute/<date-time>/ by default):
# report.md (both tables), variants.md and variants.log (the boards' Eagle
# variants, tools/arvar), random.md and random.log (the random test boards,
# tools/arcmp), busses.log (the Busses pass against Eagle's runs alone).
#
# Eagle's results are kept under testdata/golden: refresh them (Eagle runs
# hidden through tools/refharness, on settings of its own) with
# autoroute-eagle and autoroute-random-boards. Boards with ground pours on
# the outer layers are routed without them (tools/noplanes.sh); 4-layer
# boards keep their inner planes. TopRouter is off throughout.
#
# BEAGLE_PRIVATE names a validation folder of designs that are not in the
# repository (see internal/testfix). Its private.mk, when there is one, may
# set BOARDS and QUICK_BOARDS and add targets of its own.

SHELL := sh
GO ?= go
PYTHON ?= python
EFFORT ?= low
JOBS ?= 8
# Extra tools/arvar flags, e.g. ARVAR_FLAGS=-drc to check each result with
# Beagle's DRC (new errors beyond the input board's, in the log).
ARVAR_FLAGS ?=
# (one timestamp for the whole run)
ifndef OUT
OUT := out/autoroute/$(shell date +%Y%m%d-%H%M%S)
endif

# The default target, also when private.mk has targets.
.PHONY: test
test:

ifneq ($(BEAGLE_PRIVATE),)
-include $(BEAGLE_PRIVATE)/private.mk
endif

# Boards by name in testdata/golden/autoroute (there or in the validation
# folder), with Eagle's variants under testdata/golden/autoroute-variants
# where autoroute-eagle was run for them.
BOARDS ?= synth-single-sided synth-crossover synth-sensor-hub synth-power-control \
	synth-mcu-periph synth-led-matrix synth-passive-array synth-bga-fanout \
	synth-qfp-memory synth-logic-grid
QUICK_BOARDS ?= synth-single-sided synth-crossover synth-sensor-hub
RANDOM_DIRS =$(wildcard testdata/golden/autoroute-passes/r1l*/all-* \
	testdata/golden/autoroute-passes/r2l*/all-* \
	testdata/golden/autoroute-passes/random*/all-*)

.PHONY: test-private autoroute-tools autoroute-bench autoroute-bench-quick autoroute-variants \
	autoroute-random autoroute-busses autoroute-synth autoroute-eagle autoroute-random-boards \
	autoroute-exhaustive

# Without BEAGLE_PRIVATE, whatever the environment says: what anybody sees
# who has only the repository.
test:
	env -u BEAGLE_PRIVATE -u BEAGLE_TESTDATA $(GO) vet ./...
	env -u BEAGLE_PRIVATE -u BEAGLE_TESTDATA $(GO) test ./...

# With the validation folder's drawings and test files.
test-private:
	@test -n "$(BEAGLE_PRIVATE)" || { echo "set BEAGLE_PRIVATE to the validation folder"; exit 1; }
	BEAGLE_PRIVATE="$(BEAGLE_PRIVATE)" "$(PYTHON)" tools/privtest.py vet ./...
	BEAGLE_PRIVATE="$(BEAGLE_PRIVATE)" "$(PYTHON)" tools/privtest.py test ./...

autoroute-tools:
	$(GO) build -o bin/arvar.exe ./tools/arvar
	$(GO) build -o bin/arcmp.exe ./tools/arcmp

# Every board's variants, the random boards and the Busses check.
autoroute-bench: autoroute-tools
	$(MAKE) --no-print-directory autoroute-variants autoroute-random autoroute-busses OUT=$(OUT) BOARDS="$(BOARDS)"
	cat $(OUT)/variants.md $(OUT)/random.md > $(OUT)/report.md
	@echo "Report: $(OUT)/report.md"

# The small boards only and the random ones.
autoroute-bench-quick: autoroute-tools
	$(MAKE) --no-print-directory autoroute-variants autoroute-random autoroute-busses OUT=$(OUT) BOARDS="$(QUICK_BOARDS)"
	cat $(OUT)/variants.md $(OUT)/random.md > $(OUT)/report.md
	@echo "Report: $(OUT)/report.md"

autoroute-variants:
	mkdir -p $(OUT)
	./bin/arvar.exe -brief -effort $(EFFORT) -j $(JOBS) $(ARVAR_FLAGS) -md $(OUT)/variants.md $(BOARDS) 2>&1 | tee $(OUT)/variants.log | grep -v '^ripup'

autoroute-random:
	mkdir -p $(OUT)
	./bin/arcmp.exe -j $(JOBS) -md $(OUT)/random.md $(RANDOM_DIRS) 2>&1 | tee $(OUT)/random.log | grep -v '^ripup' | tail -1

# The Busses pass alone against Eagle's (testdata/golden/autoroute-passes/
# */busses-*: tools/arboard.py's test boards, and the validation folder's).
autoroute-busses:
	mkdir -p $(OUT)
	"$(PYTHON)" tools/privtest.py test ./internal/autoroute -run TestBussesParity -v -count=1 2>&1 | tee $(OUT)/busses.log | grep ' differ ' || true

# The synthetic boards against testdata/synth/baseline.txt: fails when one
# is left with more airwires than the baseline.
autoroute-synth:
	$(GO) build -o bin/beaglecon.exe ./cmd/beaglecon
	$(GO) build -o bin/routestat.exe ./tools/routestat
	sh tools/synthboards/check.sh

# Refresh Eagle's variants for BOARDS (slow).
autoroute-eagle:
	. tools/datapath.sh; for b in $(BOARDS); do \
		echo "### $$b"; \
		"$(PYTHON)" tools/refharness/uisteps/variants.py $$b "$$(data testdata/golden/autoroute/$$b/$$b.b#1)" $(EFFORT) 2400; \
	done

# Does Beagle route each board Eagle routes? For a folder of your own boards
# (SRC=dir; default the validation folder's): Eagle's variants and then
# Beagle's, finest grid first, stopping at the first that routes everything;
# results resume from out/exhaustive/ (delete a board's folder there to redo
# it). Report: out/exhaustive/report.md. Many boards take hours: several Eagles
# run at once (a large board can take Eagle half an hour a variant).
autoroute-exhaustive:
	$(GO) build -o bin/arfirst.exe ./tools/arfirst
	"$(PYTHON)" tools/exhaustive.py run $(if $(SRC),-src "$(SRC)") -eagle 8 -beagle 8

# The release archive, dist/beagle-$(VERSION)-windows-amd64.zip: both
# executables (built without local paths, symbols or version control
# stamps), LICENSE, README.md and the third-party notices (tools/dist).
# Needs the build environment of env.sh.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
.PHONY: dist
dist:
	$(GO) run ./tools/dist -version "$(VERSION)" -o dist

# Remake the random test boards and Eagle's results for them.
autoroute-random-boards:
	PYTHON="$(PYTHON)" sh tools/arrandom.sh all
