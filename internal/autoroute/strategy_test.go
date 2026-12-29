package autoroute

import "testing"

func TestParseStrategy(t *testing.T) {
	s, err := ParseStrategy("x:Seed=3,Retry=2,Hug=true,PadImpact=1.5,Order=long,SoftBase=7")
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "x" || s.Seed != 3 || s.Retry != 2 || !s.Hug || s.PadImpact != 1.5 || s.Order != "long" || s.SoftBase != 7 {
		t.Fatalf("%+v", s)
	}
	if _, err := ParseStrategy("x:Nope=1"); err == nil {
		t.Fatal("unknown field accepted")
	}
}
