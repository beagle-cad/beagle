package cmdline

import "testing"

func TestParse(t *testing.T) {
	o := Parse([]string{"-Cwindow (1 1) (2 2);", "-U", "my.rc", "-N-", "-ec-f+", "-X", "-dCAMJOB", "-j", "job.cam", "board.brd"})
	if v, _ := o.Value('C'); v != "window (1 1) (2 2);" {
		t.Errorf("C = %q", v)
	}
	if v, _ := o.Value('U'); v != "my.rc" {
		t.Errorf("U = %q", v)
	}
	if v, _ := o.Value('d'); v != "CAMJOB" {
		t.Errorf("d = %q", v)
	}
	if v, _ := o.Value('j'); v != "job.cam" {
		t.Errorf("j = %q", v)
	}
	if o.Flag('N', true) || !o.Flag('e', false) || o.Flag('c', true) || !o.Flag('f', false) || !o.Flag('X', false) {
		t.Errorf("flags %v", o.flags)
	}
	if len(o.Files) != 1 || o.Files[0] != "board.brd" {
		t.Errorf("files %v", o.Files)
	}
	// An explicitly empty command.
	o = Parse([]string{"-C", ""})
	if v, ok := o.Value('C'); !ok || v != "" {
		t.Errorf("empty C: %q %v", v, ok)
	}
}
