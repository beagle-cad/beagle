package editor

import "testing"

// SET AUTOROUTE_RETRIES (Beagle's own) holds the autorouter's extra
// attempts per variant; the default is 0, one attempt, as Eagle makes.
func TestAutorouteRetries(t *testing.T) {
	e := openBase(t, "empty.brd")
	if n := e.AutorouteRetries(); n != 0 {
		t.Fatalf("default retries %d, want 0", n)
	}
	if err := e.Exec("SET AUTOROUTE_RETRIES 5;"); err != nil {
		t.Fatal(err)
	}
	if n := e.AutorouteRetries(); n != 5 {
		t.Fatalf("retries %d after SET, want 5", n)
	}
	for _, bad := range []string{"SET AUTOROUTE_RETRIES -1;", "SET AUTOROUTE_RETRIES x;"} {
		if err := e.Exec(bad); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
	if err := e.Exec("SET AUTOROUTE_RETRIES 0;"); err != nil || e.AutorouteRetries() != 0 {
		t.Fatalf("SET AUTOROUTE_RETRIES 0: %v, retries %d", err, e.AutorouteRetries())
	}
}
