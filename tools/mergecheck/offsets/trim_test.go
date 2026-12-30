package main

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

// The dense reference uses all cells, maps and exact cross-products.
// It never calls labels, order, weightedModes or trimCutoff.
func trimExactCutoff(total, nonzero uint64) uint64 {
	x := new(big.Int).SetUint64(total)
	y := new(big.Int).SetUint64(nonzero)
	x.Mul(x, big.NewInt(41))
	y.Mul(y, big.NewInt(86))
	x.Add(x, y)
	return x.Quo(x, big.NewInt(82)).Uint64()
}

func trimDenseMode(f fixture, transposed bool, w []uint64, shift []int64) ([]int64, []uint64) {
	a, b := len(f.left), len(f.right)
	if transposed {
		a, b = b, a
	}
	mode := make([]int64, a)
	high := make([]uint64, a)
	for i := range a {
		h := make(map[int64]uint64)
		for j := range b {
			pos := i*b + j
			if transposed {
				pos = j*a + i
			}
			h[f.dense[pos]-shift[j]] += w[j]
		}
		for x, mass := range h {
			if mass > high[i] || mass == high[i] && x < mode[i] {
				mode[i], high[i] = x, mass
			}
		}
	}
	return mode, high
}

func trimCheckPass(t *testing.T, f fixture, p *problem, transposed bool) {
	t.Helper()
	start := p.candidate("keep")
	limit := trimExactCutoff(p.total, start.weight)
	left, right, l := f.left, f.right, p.l
	if transposed {
		left, right, l = right, left, p.r
	}
	var seed trimSeed
	x, mass := trimDenseMode(f, transposed, right, make([]int64, len(right)))
	plain, _, calls := p.trimPass(transposed, false, &seed, limit)
	if calls != 2 || !slices.Equal(seed.mode, x) || !slices.Equal(seed.freq, mass) {
		t.Fatal(f.name, transposed, x, mass, seed)
	}
	y, _ := trimDenseMode(f, !transposed, left, x)
	if !slices.Equal(seed.opposite, y) {
		t.Fatal(f.name, transposed, y, seed)
	}
	checkCandidate(t, f, p, plain)
	keep := slices.Clone(left)
	drop := 0
	for i, h := range mass {
		if h*l <= limit {
			keep[i] = 0
			drop++
		}
	}
	if drop == len(keep) {
		t.Fatal("no positive retained weight", f.name, transposed)
	}
	y, _ = trimDenseMode(f, !transposed, keep, x)
	x, _ = trimDenseMode(f, transposed, right, y)
	if transposed {
		x, y = y, x
	}
	got, dropped, calls := p.trimPass(transposed, true, &seed, trimCutoff(p.total, start.weight))
	if drop != dropped || (drop == 0 && calls != 1) || (drop > 0 && calls != 2) ||
		!slices.Equal(x, got.u) || !slices.Equal(y, got.v) {
		t.Fatal(f.name, transposed, x, y, got, drop, dropped, calls)
	}
	checkCandidate(t, f, p, got)
}

func TestTrimCutoff(t *testing.T) {
	const maxMass = uint64(1<<63 - 1)
	for _, w := range []uint64{1, 7, 8, 9, 2968, 1<<57 + 1, maxMass - 1, maxMass} {
		for _, v := range []uint64{0, w / 10, w / 8, w/8 + 1, w} {
			if x, y := trimCutoff(w, v), trimExactCutoff(w, v); x != y {
				t.Fatal(w, v, x, y)
			}
		}
	}
	// The first row is exactly on the threshold, including at large
	// masses where both sides of the inequality exceed a 64-bit word.
	for _, k := range []uint64{1, maxMass / 2968} {
		f := fixture{name: "equality", left: []uint64{1, 7}, right: []uint64{164 * k, 207 * k}, dense: []int64{1, 0, 0, 0}}
		p, err := denseProblem(f.left, f.right, f.dense)
		if err != nil {
			t.Fatal(err)
		}
		if trimCutoff(p.total, 164*k) != 8*207*k {
			t.Fatal(k)
		}
		trimCheckPass(t, f, p, false)
		trimCheckPass(t, f, p, true)
		var seed trimSeed
		p.trimPass(false, false, &seed, 0)
		_, dropped, _ := p.trimPass(false, true, &seed, trimCutoff(p.total, 164*k))
		if dropped != 1 {
			t.Fatal("equality must be excluded", k, dropped)
		}
	}
}

func TestTrimDensityBoundary(t *testing.T) {
	for _, w := range []uint64{2, 3, 4} {
		p, err := denseProblem([]uint64{1, w}, ones(2), []int64{1, 0, 0, 0})
		if err != nil {
			t.Fatal(err)
		}
		run := p.trimSolve(false)
		// W = 6, 8, 10 respectively, with one unit of error and
		// no certificate allowing the sweeps to stop early.
		if run.weight != 1 || (run.droppedRows >= 0) != (w >= 3) {
			t.Fatal(w, run)
		}
	}
}

func TestTrimDenseReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(839, 45))
	values := []int64{1, -1, 2, -2, -1 << 63, 1<<63 - 1}
	rare := 0
	for trial := range 260 {
		a, b := 1+rng.IntN(16), 1+rng.IntN(21)
		f := fixture{name: "random", left: ones(a), right: ones(b), dense: make([]int64, a*b)}
		for i := range a {
			f.left[i] = uint64(1 + rng.IntN(13))
		}
		for j := range b {
			f.right[j] = uint64(1 + rng.IntN(11))
		}
		for pos := range f.dense {
			if rng.IntN(100) < 3+trial%20 {
				z := values[rng.IntN(len(values))]
				f.dense[pos] = z
				f.sparse = append(f.sparse, entry{pos / b, pos % b, z})
			}
		}
		slices.Reverse(f.sparse)
		p, err := sparseProblem(f.left, f.right, f.sparse)
		if err != nil {
			t.Fatal(err)
		}
		old := p.balanced(p.choose(true))
		eight, twelve := p.trimSolve(false), p.trimSolve(true)
		if eight.calls > 8 || twelve.calls > 12 || twelve.weight > min(eight.weight, old.weight) {
			t.Fatal(trial, old, eight, twelve)
		}
		checkCandidate(t, f, p, eight.result)
		checkCandidate(t, f, p, twelve.result)
		if eight.nonzero > p.total/8 {
			if old.weight != eight.weight || old.work != eight.work || old.work != twelve.work ||
				old.method != eight.method || old.method != twelve.method {
				t.Fatal("dense fallback", trial, old, eight, twelve)
			}
			continue
		}
		rare++
		trimCheckPass(t, f, p, false)
		trimCheckPass(t, f, p, true)
		if eight.work.terms > 38*uint64(p.nnz) || eight.work.keys > uint64(10*a+14*b+14*p.nnz) ||
			eight.work.ring > uint64(3*a+7*b+14*p.nnz) {
			t.Fatal("work bound", trial, p.nnz, eight.work)
		}
	}
	if rare == 0 {
		t.Fatal("no eligible tables")
	}
}

func TestTrimSparseExpansion(t *testing.T) {
	// One large row turns a single entry into a column offset.
	// The new exception weight drops even though its support grows.
	left, right := ones(1300), ones(1700)
	left[0] = 1600
	p, err := sparseProblem(left, right, []entry{{0, 0, -1}})
	if err != nil {
		t.Fatal(err)
	}
	run := p.trimSolve(false)
	if run.nonzero != 1600 || run.weight != 1299 || run.calls != 2 ||
		run.certificate(p.total) != "unique" || run.work.keys > 30*uint64(len(left)+len(right)+1) {
		t.Fatal(run.nonzero, run.weight, run.calls, run.work)
	}
	seen := make([]bool, len(left))
	count := 0
	p.emit(run.result, func(e entry) {
		if e.i == 0 || e.j != 0 || e.z != 1 || seen[e.i] {
			t.Fatal(e)
		}
		seen[e.i] = true
		count++
	})
	if count != len(left)-1 {
		t.Fatal(count)
	}
}
