package rankpack

// GapWitness specifies 2k points in increasing order. With zero-based
// indices, x[i] = i for i < k+Rank and x[i] = i+Skip thereafter. The
// first free group takes indices 0..k-2 and k+Take. The other group
// takes the rest. The width is a difference of positions, not a count.
type GapWitness struct {
	Rank, Take  int
	Skip, Width uint64
}

// FirstGap returns a minimum-width example on which arbitrary disjoint
// groups beat consecutive groups from the left. False certifies that
// the two optima agree on ALL inputs. Coordinates here are mathematical
// integers and the witness width is allowed to exceed MaxUint32.
// See RANK_GAP.md. Linear time and constant additional space.
func FirstGap(limits []uint32) (GapWitness, bool) {
	k := uint64(len(limits)) + 1
	possible := len(limits) >= 2
	var w GapWitness
	for i, d := range limits {
		if i > 0 && d < limits[i-1] {
			panic("rankpack: decreasing distance limit")
		}
		if uint64(d) <= uint64(i) {
			possible = false
		}
		if possible {
			if e := uint64(d) - uint64(i); i == 0 || e <= w.Skip {
				w.Rank, w.Skip = i+1, e
			}
		}
	}
	if !possible {
		return GapWitness{}, false
	}
	for i := len(limits) - 1; i >= 0; i-- {
		if uint64(limits[i])-uint64(i) <= w.Skip+1 {
			w.Take = i + 1
			break
		}
	}
	if uint64(limits[len(limits)-1]) < k+uint64(w.Take)+w.Skip {
		return GapWitness{}, false
	}
	w.Width = 2*k - 1 + w.Skip
	return w, true
}

// ConsecutiveGap returns the exact maximum R-C over integer point sets
// of width at most width, under the density condition of RANK_GAP.md.
// A true second result also certifies R <= 2*C independently of width.
// False means the density test is inconclusive. It does not imply that
// either bound fails. The test is linear and needs no position array.
func ConsecutiveGap(limits []uint32, width uint32) (uint64, bool) {
	w, possible := FirstGap(limits)
	if !possible {
		return 0, true
	}
	k := uint64(len(limits)) + 1
	a, b := w.Skip+1, uint64(limits[len(limits)-1])+1
	h := (b + a - 1) / a
	if k >= 2*(h+1) {
		return 0, false
	}
	for i, d := range limits {
		if l := uint64(d) + 1; l < b && uint64(i+1)*(h+1) > k*(l/a) {
			return 0, false
		}
	}
	if uint64(width) < w.Width {
		return 0, true
	}
	return 1 + (uint64(width)-w.Width)/(a+b+k), true
}
