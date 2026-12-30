package orbit

// UnitOptions applies the indicated search to the exact arithmetic
// of Packed: a coefficient of either sign and magnitude one costs
// one update. Independent nonunit terms cost two operations.
// SparseExact uses the unweighted histogram and is not supported.
type UnitOptions struct {
	Search  Search
	Passes  int
	Seed    uint64
	NoSigns bool
}

// CompileUnits has the grouping rules of CompileGroups. With Exact it
// minimizes products plus additions of the packed implementation over
// all signed rooted column trees and arbitrary group offsets. Refit
// optimizes the same cost over the reduced graph of candidate edges.
func CompileUnits(a []int64, m, n int, labels []int, g int, opt UnitOptions) (*Packed, error) {
	if opt.Search >= SparseExact {
		return nil, ErrShape
	}
	w, err := prepare(a, m, n, labels, g, Options{
		Search: opt.Search, Passes: opt.Passes, Seed: opt.Seed,
		NoSigns: opt.NoSigns, Objective: Arithmetic,
	})
	if err != nil {
		return nil, err
	}
	w.unit = true
	raw := w.emit(w.selectTree())
	p := raw.Pack()
	mul, add := p.Operations()
	if mul+add != raw.stat.Price {
		panic("orbit: unit arithmetic mismatch")
	}
	return p, nil
}

func unitCost(x int64) int {
	if x == 0 {
		return 0
	}
	if x == 1 || x == -1 {
		return 1
	}
	return 2
}

func (w *compiler) unitLoss(u, v int, sign int64, offsets []int64) int {
	total := 0
	if w.g == 0 {
		for j := 0; j < len(w.a); j += w.n {
			total += unitCost(w.at(j, v) - sign*w.at(j, u))
		}
		return total
	}
	for g := range w.g {
		group := w.rows[w.ends[g]:w.ends[g+1]]
		for i, base := range group {
			w.keys[i] = uint64(w.at(base, v) - sign*w.at(base, u))
		}
		// The virtual zero pays for the actual bias coefficient.
		w.keys[len(group)] = 0
		c, loss := w.unitMode(len(group) + 1)
		total += loss
		if offsets != nil {
			offsets[g] = c
		}
	}
	return total
}

// The contribution saved by using c rather than charging two for
// every entry is 2*f[c]+f[c-1]+f[c+1]. If c is absent, one of its
// neighbors attains at least that score. A strict majority is optimal
// by the triangle inequality. At equal scores prefer fewer terms,
// then the smallest unsigned key. Handle adjacency across the word
// boundary by wrapping the scan, never by signed ordering.
func (w *compiler) unitMode(count int) (int64, int) {
	keys := w.keys[:count]
	var candidate uint64
	votes := 0
	for _, x := range keys {
		if votes == 0 {
			candidate = x
			votes = 1
		} else if x == candidate {
			votes++
		} else {
			votes--
		}
	}
	if votes == count {
		return int64(candidate), 0
	}
	if votes > 0 {
		hits, loss := 0, 0
		for _, x := range keys {
			if x == candidate {
				hits++
			}
			loss += unitCost(int64(x - candidate))
		}
		if 2*hits > count {
			return int64(candidate), loss
		}
	}
	ids := w.modeIDs[:count]
	for i := range ids {
		ids[i] = i
	}
	w.sort(ids)
	best, hits := 0, 0
	for a := 0; a < count; {
		c := keys[ids[a]]
		b := a + 1
		for b < count && keys[ids[b]] == c {
			b++
		}
		score := 2 * (b - a)
		prev := a - 1
		if a == 0 {
			prev = count - 1
		}
		for prev >= 0 && keys[ids[prev]] == c-1 {
			score++
			prev--
		}
		next := b
		if b == count {
			next = 0
		}
		for next < count && keys[ids[next]] == c+1 {
			score++
			next++
		}
		if score > best || score == best && b-a > hits {
			best = score
			hits = b - a
			candidate = c
		}
		a = b
	}
	return int64(candidate), 2*count - best
}
