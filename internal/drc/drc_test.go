package drc

import (
	"beagle/internal/testfix"
	"testing"

	"beagle/internal/eagle"
)

func BenchmarkPair(b *testing.B) {
	f, err := eagle.ReadFile(testfix.Path("../../testdata/parity/base/{base}.brd"))
	if err != nil {
		b.Skip()
	}
	for i := 0; i < b.N; i++ {
		Check(f)
	}
}

func BenchmarkBeagleBone(b *testing.B) {
	f, err := eagle.ReadFile(testfix.Data("../../eagle-9.6.1/examples/projects/examples/BeagleBoneBlue/BeagleBone_Blue.brd"))
	if err != nil {
		b.Skip()
	}
	for i := 0; i < b.N; i++ {
		Check(f)
	}
}
