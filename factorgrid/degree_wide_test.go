package factorgrid

import (
	"math/bits"
	"testing"
)

// Counts only. The largest shapes below cannot be materialized.
func TestBandWidePrefix(t *testing.T) {
	a := 15
	if bits.UintSize == 64 {
		a = 30
	}
	k := 2 * a
	weights := make([]int64, a+1)
	weights[0] = 1
	p, err := CompileBanded(k, a, a, weights)
	if err != nil || p.WorkLen() != p.Rows() || p.Stats().Additions != 0 || p.TransposeStats().Additions != 0 {
		t.Fatal("identity", err, p)
	}
	for i := range weights {
		weights[i] = 3
	}
	p, err = CompileBanded(k, a, a, weights)
	if err != nil || p.WorkLen() != 1 || p.Stats().Additions != p.Rows()-1 {
		t.Fatal("constant", err, p)
	}
	seen, nontrivial, rejected := 0, 0, 0
	for k := 2; k <= 2*a+4; k++ {
		for h := 1; h <= min(k/2, bits.UintSize/2); h++ {
			if _, ok := bandChoose(k, h); !ok {
				continue
			}
			for top := 0; top <= h; top++ {
				for lo := 0; lo <= top; lo++ {
					mask := (uint64(2) << top) - (uint64(1) << lo)
					full, valid := planHoleLayout(k, h, mask, false)
					b, ok := planBand(k, h, lo, top)
					// planBand keeps a longer control array for bands ending
					// at the identity, except for the identity itself.
					control := 0
					if lo < h && top > 0 {
						control = 3*(h+1) + 2*(top+1)
					}
					want := valid && full.values+full.spare+control <= maxBandWords
					if ok != want || ok && (b.downAdds != full.downAdds || b.upAdds != full.upAdds || b.values != full.values || b.spare != full.spare || b.control != control) {
						t.Fatal(k, h, lo, top, full, valid, b, ok)
					}
					if !ok {
						rejected++
					} else {
						seen++
						if k == 2*a && h == a && top > 0 && lo < h && lo > 0 {
							nontrivial++
						}
					}
				}
			}
		}
	}
	if rejected == 0 || nontrivial == 0 {
		t.Fatal(seen, rejected, nontrivial)
	}
	t.Log("fitting", seen, "rejected", rejected, "nontrivial at the regression shape", nontrivial)
}
