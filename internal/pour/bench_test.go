package pour

// Benchmarks on the largest example board (skipped without the Eagle examples).

import (
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/scene"
	"beagle/internal/testfix"
)

func BenchmarkBBBPour(b *testing.B) {
	f, err := eagle.ReadFile(testfix.Data("../../eagle-9.6.1/examples/projects/examples/BeagleBoneBlue/BeagleBone_Blue.brd"))
	if err != nil {
		b.Skip(err)
	}
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Board(f.Drawing.Board, sc, nil)
	}
}
