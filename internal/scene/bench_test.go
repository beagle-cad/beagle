package scene

// Benchmarks on the largest example board (skipped without the Eagle examples).

import (
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/testfix"
)

func BenchmarkBBBScene(b *testing.B) {
	f, err := eagle.ReadFile(testfix.Data("../../eagle-9.6.1/examples/projects/examples/BeagleBoneBlue/BeagleBone_Blue.brd"))
	if err != nil {
		b.Skip(err)
	}
	for i := 0; i < b.N; i++ {
		sc := Board(f.Eagle, BoardOptions{})
		Airwires(f.Drawing.Board, sc)
	}
}
