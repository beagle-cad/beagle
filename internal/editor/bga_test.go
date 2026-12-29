package editor

import "testing"

// TestBGASettings: the BGA attribute's values as Eagle writes them.
func TestBGASettings(t *testing.T) {
	s := parseBGASettings("(LAYERS (-16 S1))(MICROVIAS OFF)")
	if s.microVias || s.allowed("S1", 16) || !s.allowed("S2", 16) || !s.allowed("S1", 1) {
		t.Errorf("S1 settings: %+v", s)
	}
	if got := s.format(); got != "(LAYERS (-16 S1))(MICROVIAS OFF)" {
		t.Errorf("format = %q", got)
	}
	s = parseBGASettings("(LAYERS (2)(15))")
	if !s.microVias || s.allowed("X", 2) || s.allowed("X", 15) || !s.allowed("X", 16) {
		t.Errorf("example settings: %+v", s)
	}
	if got := s.layersText("X", []int{1, 2, 15, 16}); got != "1 16 " {
		t.Errorf("layers = %q", got)
	}
	if got := s.format(); got != "(LAYERS (2)(15))" {
		t.Errorf("format = %q", got)
	}
	s = parseBGASettings("")
	s.setExcluded("S1", []int{16})
	s.microVias = false
	if got := s.format(); got != "(LAYERS (-16 S1))(MICROVIAS OFF)" {
		t.Errorf("edited = %q", got)
	}
	s.setExcluded("S1", nil)
	if got := s.format(); got != "(MICROVIAS OFF)" {
		t.Errorf("cleared = %q", got)
	}
}
