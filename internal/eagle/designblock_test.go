package eagle

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestDesignBlockRoundTrip reads the design blocks Eagle 9.6.1 ships
// (when installed beside the repository) and writes them back unchanged.
func TestDesignBlockRoundTrip(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "eagle-9.6.1", "examples", "design blocks", "examples", "*.dbl"))
	if len(files) == 0 {
		t.Skip("no Eagle examples here")
	}
	boards := 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		b, err := ReadDesignBlock(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if b.Schematic() == nil && b.Board() == nil {
			t.Errorf("%s: no drawings", f)
		}
		if b.Board() != nil {
			boards++
		}
		var out bytes.Buffer
		if err := WriteDesignBlock(&out, b); err != nil {
			t.Fatal(err)
		}
		b2, err := ReadDesignBlock(&out)
		if err != nil {
			t.Fatalf("%s: rereading: %v", f, err)
		}
		if b2.Description != b.Description || len(b2.Attributes) != len(b.Attributes) || len(b2.Drawings) != len(b.Drawings) {
			t.Errorf("%s: changed by writing", f)
		}
	}
	if boards == 0 {
		t.Error("no block with a board")
	}
}
