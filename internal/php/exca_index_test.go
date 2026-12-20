package php

import "testing"

func TestYYExcaIndexMatchesLinearScan(t *testing.T) {
	for state, def := range yyDef {
		if def != -2 {
			continue
		}
		want := -1
		for xi := 0; xi+1 < len(yyExca); xi += 2 {
			if yyExca[xi] == -1 && int(yyExca[xi+1]) == state {
				want = xi
				break
			}
		}
		if want < 0 {
			t.Fatalf("state %d has yyDef == -2 but is absent from yyExca", state)
		}
		if got := int(yyExcaIndex[state]); got != want {
			t.Fatalf("yyExcaIndex[%d] = %d, want %d", state, got, want)
		}
	}
}
