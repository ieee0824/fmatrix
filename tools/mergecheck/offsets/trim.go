package main

import "math/bits"

// trimCutoff is floor((41 W + 86 V) / 82). W is the total weight,
// V the weight of nonzeros. Both are <= 2^63-1. The numerator can
// exceed 64 bits, but its high word is below the divisor.
func trimCutoff(total, nonzero uint64) uint64 {
	ah, al := bits.Mul64(41, total)
	bh, bl := bits.Mul64(86, nonzero)
	lo, carry := bits.Add64(al, bl, 0)
	hi := ah + bh + carry
	bound, _ := bits.Div64(hi, lo, 82)
	return bound
}

// trimInitial specializes weightedModes for an unshifted input.
// Explicit entries are nonzero, and their input weights are positive.
// The missing weight in each row is exactly the frequency of zero.
func trimInitial(rows [][]term, weights []uint64, total uint64, nnz int, c *cost) ([]int64, []uint64) {
	values := make([]int64, 0, nnz)
	for _, row := range rows {
		for _, e := range row {
			values = append(values, e.z)
			c.terms++
		}
	}
	id, dict := labels(values, c)
	hist := make([]uint64, len(dict))
	mode := make([]int64, len(rows))
	freq := make([]uint64, len(rows))
	var touched []int
	at := 0
	for i, row := range rows {
		zero := total
		touched = touched[:0]
		for _, e := range row {
			j := id[at]
			at++
			if hist[j] == 0 {
				touched = append(touched, j)
			}
			w := weights[e.j]
			hist[j] += w
			zero -= w
			c.terms++
			c.updates += 2
		}
		freq[i] = zero
		for _, j := range touched {
			c.probes++
			if hist[j] > freq[i] || hist[j] == freq[i] && dict[j] < mode[i] {
				freq[i], mode[i] = hist[j], dict[j]
			}
			hist[j] = 0
			c.updates++
		}
	}
	return mode, freq
}

// The two sweeps starting in the same direction share this state.
type trimSeed struct {
	mode, opposite []int64
	freq           []uint64
}

// trimPass runs a plain sweep first and, on a second call with the
// same seed, a filtered sweep. Filtering affects just one estimation
// step. The last update and the score always use the complete input.
// The returned integers count dropped groups (-1 if not filtered)
// and actual calls to the weighted mode routines.
func (p *problem) trimPass(transposed, filtered bool, seed *trimSeed, cutoff uint64) (result, int, int) {
	rows, cols := p.rows, p.cols
	left, right := p.left, p.right
	l, r := p.l, p.r
	if transposed {
		rows, cols = cols, rows
		left, right = right, left
		l, r = r, l
	}
	var t result
	var u, v []int64
	dropped, calls := -1, 2
	if !filtered {
		seed.mode, seed.freq = trimInitial(rows, right, r, p.nnz, &t.work)
		seed.opposite = weightedModes(cols, left, seed.mode, &t.work)
		u, v = seed.mode, seed.opposite
		t.method = "row-then-column"
		if transposed {
			t.method = "column-then-row"
		}
	} else {
		dropped = 0
		var kept []uint64
		for i, f := range seed.freq {
			t.work.probes++
			// f <= r, so f*l <= W and the product is exact.
			if f*l <= cutoff {
				if kept == nil {
					kept = append([]uint64(nil), left...)
				}
				kept[i] = 0
				dropped++
			}
		}
		// Density <= 1/8 guarantees a positive retained mass.
		if dropped == 0 {
			v = seed.opposite
			calls--
		} else {
			v = weightedModes(cols, kept, seed.mode, &t.work)
		}
		u = weightedModes(rows, right, v, &t.work)
		t.method = "trim-rows"
		if transposed {
			t.method = "trim-columns"
		}
	}
	if transposed {
		u, v = v, u
	}
	t.u, t.v = u, v
	p.score(&t)
	return t, dropped, calls
}

type trimRun struct {
	result
	nonzero                  uint64
	calls, scored            int
	droppedRows, droppedCols int
}

func (run *trimRun) consider(t result, calls int, total uint64) bool {
	work := run.work
	work.add(t.work)
	run.calls += calls
	run.scored++
	if t.weight < run.weight || t.weight == run.weight && t.edgeMax < run.edgeMax {
		run.result = t
	}
	run.work = work
	return run.edgeMax <= total/2
}

// trimSolve returns an exact representation with a bounded weighted
// residual cost. keepAnchors retains the original shortest-row and
// shortest-column controls. Above density 1/8 both variants use the
// original balanced algorithm, without charging the keep score twice.
func (p *problem) trimSolve(keepAnchors bool) trimRun {
	base := p.candidate("keep")
	run := trimRun{
		result: base, nonzero: base.weight, scored: 1,
		droppedRows: -1, droppedCols: -1,
	}
	if base.edgeMax <= p.total/2 {
		return run
	}
	dense := base.weight > p.total/8
	if keepAnchors || dense {
		for _, name := range []string{"row-anchor", "column-anchor"} {
			if run.consider(p.candidate(name), 2, p.total) {
				return run
			}
		}
	}
	if dense {
		for _, name := range []string{"row-then-column", "column-then-row"} {
			if run.consider(p.candidate(name), 2, p.total) {
				break
			}
		}
		return run
	}
	var seeds [2]trimSeed
	cutoff := trimCutoff(p.total, base.weight)
	for pass := range 2 {
		for side := range 2 {
			t, dropped, calls := p.trimPass(side == 1, pass == 1, &seeds[side], cutoff)
			if side == 0 {
				run.droppedRows = dropped
			} else {
				run.droppedCols = dropped
			}
			if run.consider(t, calls, p.total) {
				return run
			}
		}
	}
	return run
}
