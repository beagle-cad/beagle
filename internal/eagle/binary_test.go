package eagle

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/testfix"
)

// Drawings in Eagle's binary format (5.x) read as Eagle 9.6.1 converts
// them: written back, byte for byte the file Eagle writes after opening
// them (testdata/golden/binconv, made with tools/refharness resave; only
// in the validation folder).
func TestBinaryMatchesEagle(t *testing.T) {
	root := "../.."
	list, err := os.ReadFile(testfix.Data(filepath.Join(root, "testdata/golden/binconv/files.txt")))
	if err != nil {
		t.Skip("no binary conversions")
	}
	n := 0
	for _, f := range strings.Fields(string(list)) {
		want, err := os.ReadFile(testfix.Data(filepath.Join(root, "testdata/golden/binconv", f)))
		if err != nil {
			continue
		}
		ef, err := ReadFile(testfix.Data(filepath.Join(root, f)))
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		var got bytes.Buffer
		if err := Write(&got, ef.Eagle); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(got.Bytes(), []byte("\r\n"), []byte("\n"))) {
			t.Errorf("%s: differs from Eagle's conversion (go run ./tools/bincmp -v %s)", f, f)
		}
		n++
	}
	t.Logf("%d binary drawings", n)
}

func TestIsBinary(t *testing.T) {
	if IsBinary([]byte("<?xml version=\"1.0\"?><eagle/>")) {
		t.Error("XML taken for binary")
	}
	b := make([]byte, 48)
	b[0], b[4], b[8] = brStart, 2, 5
	if !IsBinary(b) {
		t.Error("binary header not recognised")
	}
}
