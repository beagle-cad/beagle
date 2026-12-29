package upgrade

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/testfix"
)

// TestExamplesLikeEagle upgrades Eagle's example drawings and compares them
// with Eagle's own re-saves (testdata/golden/autodesk, made by
// tools/refharness resave). Most must match byte for byte; the rest are
// logged.
func TestExamplesLikeEagle(t *testing.T) {
	const root = "../../eagle-9.6.1/examples"
	const golden = "../../testdata/golden/autodesk"
	if !testfix.Have(golden+"/eagle-9.6.1") || !testfix.Have(root) {
		t.Skip("no Eagle examples or no re-saves of them")
	}
	same, total := 0, 0
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !(strings.HasSuffix(p, ".sch") || strings.HasSuffix(p, ".brd")) {
			return nil
		}
		rel, _ := filepath.Rel("../..", p)
		want, err := os.ReadFile(testfix.Data(filepath.Join(golden, rel)))
		if err != nil {
			return nil
		}
		data, _ := os.ReadFile(p)
		f, err := eagle.Read(bytes.NewReader(data))
		if err != nil {
			return nil
		}
		total++
		Upgrade(f)
		var got bytes.Buffer
		if err := eagle.Write(&got, f.Eagle); err != nil {
			t.Errorf("%s: %v", rel, err)
			return nil
		}
		if bytes.Equal(got.Bytes(), want) {
			same++
		} else {
			t.Logf("differs: %s", rel)
		}
		return nil
	})
	t.Logf("%d of %d like Eagle", same, total)
	if same < 62 {
		t.Errorf("only %d of %d drawings upgrade like Eagle (62 did)", same, total)
	}
}
