package scene

import (
	"beagle/internal/testfix"
	"testing"
	"time"

	"beagle/internal/eagle"
)

func TestDrawingVars(t *testing.T) {
	f, err := eagle.ReadFile(testfix.Path("../../sample/{base}.sch"))
	if err != nil {
		t.Skip("no sample drawings")
	}
	mod := time.Date(2026, 10, 24, 14, 30, 0, 0, time.Local)
	SetContext(f.Eagle, Context{Name: testfix.Name("{base}"), Modified: mod})
	v := drawingVars(f.Eagle, 0)
	for key, want := range map[string]string{
		"DRAWING_NAME": testfix.Name("{base}"), "LAST_DATE_TIME": "10/24/2026 2:30 PM",
		"SHEET": "1/1", "SHEETNR": "1", "SHEETS": "1", "SHEET_TOTAL": "1/1", "MODULE": "",
	} {
		if got, ok := v(key); !ok || got != want {
			t.Errorf("%s = %q, %v; want %q", key, got, ok, want)
		}
	}
	if _, ok := v("FOO"); ok {
		t.Error("unknown variable resolved")
	}
	if got := Substitute(">FOO", withVars(nil, v)); got != ">FOO" {
		t.Errorf("unknown variable shown as %q", got)
	}
}
