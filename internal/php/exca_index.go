package php

// yyExcaIndex maps each LR parser state with yyDef[state] == -2 to the index
// of its (-1, state) header inside yyExca, avoiding an O(len(yyExca)) linear
// scan on every exception-table reduction.
var yyExcaIndex [len(yyDef)]int16

func init() {
	for i := range yyExcaIndex {
		yyExcaIndex[i] = -1
	}
	for xi := 0; xi+1 < len(yyExca); xi += 2 {
		if yyExca[xi] == -1 {
			state := int(yyExca[xi+1])
			if state >= 0 && state < len(yyExcaIndex) && yyExcaIndex[state] < 0 {
				yyExcaIndex[state] = int16(xi)
			}
		}
	}
}
