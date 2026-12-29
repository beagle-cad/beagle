package cam

import (
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/testfix"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJobRoundTrip(t *testing.T) {
	files := testfix.Glob("../../eagle-9.6.1/examples/cam/examples/*.cam")
	if len(files) == 0 {
		t.Skip("no Eagle CAM jobs")
	}
	for _, f := range files {
		data, _ := os.ReadFile(f)
		j, err := ParseJob(data)
		if err != nil {
			t.Fatal(f, err)
		}
		out, _ := j.Marshal()
		if string(out) != string(data) {
			t.Errorf("%s: round trip differs", filepath.Base(f))
			os.WriteFile(filepath.Join(t.TempDir(), "x"), out, 0o644)
		}
	}
}

// TestDefaultJob runs Beagle's default job on a four-layer board.
func TestDefaultJob(t *testing.T) {
	// Synthetic: a four-layer board Eagle routed.
	board := testfix.Pick("TestDefaultJob/board", "../../testdata/golden/autoroute/synth-logic-grid-4l/synth-logic-grid-4l.brd")
	f, err := eagle.ReadFile(testfix.Data(board))
	if err != nil {
		t.Skip("no test board")
	}
	in := Input{Board: f, Name: strings.TrimSuffix(filepath.Base(board), ".brd")}
	files, err := Run(DefaultJob(CopperLayers(in)), in, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"CAMOutputs/GerberFiles/copper_inner_l2.gbr": true, "CAMOutputs/DrillFiles/drill_1_16.xln": true}
	for _, f := range files {
		delete(want, f)
	}
	if len(want) > 0 || len(files) < 14 {
		t.Errorf("files %v", files)
	}
}

// TestGerberVersions checks the header of each Gerber output type against
// Eagle 9.6.1's (the same job run with each type).
func TestGerberVersions(t *testing.T) {
	for _, c := range []struct {
		version string
		want    []string
		not     []string
	}{
		{"X2", []string{"G04 Beagle Gerber X2 export*", "%TF.Part,Single*%", "%TF.FilePolarity,Positive*%"}, []string{"%IPPOS*%", "#@!"}},
		{"RS274X", []string{"G04 Beagle Gerber RS-274X export*", "%IPPOS*%"}, []string{"%TF.", "#@!"}},
		{"RS274X_X2COMMENTS", []string{"G04 Beagle Gerber RS-274X export*", "G04 #@! %TF.Part,Single*", "%IPPOS*%"}, []string{"%TF.Part,Single*%"}},
	} {
		g := newGerber(3, 4, geom.Identity)
		out := string(g.bytes(fileAttributes{function: "Copper,L1,Top", polarity: "Positive", version: c.version}, false, geom.Rect{}))
		for _, w := range c.want {
			if !strings.Contains(out, w+"\n") {
				t.Errorf("%s: no %q in\n%s", c.version, w, out)
			}
		}
		for _, n := range c.not {
			if strings.Contains(out, n) {
				t.Errorf("%s: %q in\n%s", c.version, n, out)
			}
		}
	}
}
