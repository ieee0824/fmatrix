package rowtrie

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// No row ordering, divergence indices or state merging in the oracle.
// Record the actual set of nonzero transitions by raw byte strings.
type charge struct {
	Block
	edges, adds uint64
}

func explicit(a []int8, m, k, lo, hi int) charge {
	names := make(map[string]bool)
	steps := make(map[string]bool)
	c := charge{Block: Block{First: lo, End: hi}}
	for i := range m {
		s := make([]byte, 0, hi-lo)
		nonempty := false
		for j := lo; j < hi; j++ {
			x := byte(a[i*k+j])
			s = append(s, x)
			if x == 0 {
				continue
			}
			if !steps[string(s)] {
				if nonempty {
					c.adds++
				}
				steps[string(s)] = true
			}
			nonempty = true
		}
		if nonempty {
			names[string(s)] = true
			c.Active++
		}
	}
	c.Patterns = len(names)
	c.edges = uint64(len(steps))
	return c
}

func brute(a []int8, m, k int, opt Options) (Layout, bool) {
	table := make([][]charge, k)
	var direct, scaled uint64
	for i := range m {
		seen := false
		for _, x := range a[i*k : (i+1)*k] {
			if x == 0 {
				continue
			}
			if seen {
				direct++
			}
			seen = true
		}
	}
	for j := range k {
		coeff := map[int8]bool{}
		for i := range m {
			if x := a[i*k+j]; x != 0 && x != 1 {
				coeff[x] = true
			}
		}
		scaled += uint64(len(coeff))
		table[j] = make([]charge, k+1)
		for r := j + 1; r <= k; r++ {
			table[j][r] = explicit(a, m, k, j, r)
		}
	}
	var best Layout
	found := false
	for cuts := 0; cuts < 1<<(k-1); cuts++ {
		p := Layout{DirectAdditions: direct, Multiplies: scaled}
		first := 0
		valid := true
		for r := 1; r <= k; r++ {
			if r < k && cuts&(1<<(r-1)) == 0 {
				continue
			}
			t := table[first][r]
			if opt.MaxPatterns != 0 && t.Patterns > opt.MaxPatterns {
				valid = false
				break
			}
			p.PeakPatterns = max(p.PeakPatterns, t.Patterns)
			p.Blocks = append(p.Blocks, t.Block)
			size := 0
			if t.Patterns > 0 {
				size = 1
			}
			if t.Patterns >= 256 {
				size = 2
			}
			if t.Patterns >= 65536 {
				size = 4
			}
			p.IndexBytes += uint64(m * size)
			p.Additions += t.adds
			p.Steps += t.edges
			first = r
		}
		if !valid {
			continue
		}
		for i := range m {
			used := false
			for _, b := range p.Blocks {
				for _, x := range a[i*k+b.First : i*k+b.End] {
					if x != 0 {
						if used {
							p.Additions++
						}
						used = true
						break
					}
				}
			}
		}
		p.Score = p.Additions + uint64(opt.PerBlock)*uint64(len(p.Blocks)) +
			uint64(opt.PerIndexByte)*p.IndexBytes + uint64(opt.PerStep)*p.Steps
		// Increasing cut masks prefer the smaller last start recursively.
		if !found || beats(p, best) {
			found = true
			best = p
		}
	}
	return best, found
}

func beats(x, y Layout) bool {
	if x.Score != y.Score {
		return x.Score < y.Score
	}
	if x.Additions != y.Additions {
		return x.Additions < y.Additions
	}
	if x.Steps != y.Steps {
		return x.Steps < y.Steps
	}
	if x.IndexBytes != y.IndexBytes {
		return x.IndexBytes < y.IndexBytes
	}
	return len(x.Blocks) < len(y.Blocks)
}

func checkAll(t *testing.T, a []int8, m, k int, opt Options) {
	t.Helper()
	want, ok := brute(a, m, k, opt)
	got, err := Optimize(a, m, k, opt)
	if !ok && err == ErrLimit {
		return
	}
	if err != nil || !ok || !slices.Equal(got.Blocks, want.Blocks) ||
		got.Score != want.Score || got.Additions != want.Additions || got.DirectAdditions != want.DirectAdditions ||
		got.Steps != want.Steps || got.IndexBytes != want.IndexBytes ||
		got.PeakPatterns != want.PeakPatterns || got.Multiplies != want.Multiplies {
		t.Fatalf("%dx%d %+v: got %+v (%v), want %+v (feasible=%v); A=%v", m, k, opt, got, err, want, ok, a[:min(70, len(a))])
	}
}

func TestExhaustivePartitions(t *testing.T) {
	for _, spec := range [][3]int{{3, 4, 2}, {2, 4, 3}} {
		m, k, alphabet := spec[0], spec[1], spec[2]
		a := make([]int8, m*k)
		for {
			for _, opt := range []Options{{}, {MaxPatterns: 1}, {MaxPatterns: 2, PerIndexByte: 1, PerStep: 2}, {PerBlock: 2}} {
				checkAll(t, a, m, k, opt)
			}
			at := 0
			for ; at < len(a); at++ {
				if int(a[at])+1 < alphabet {
					a[at]++
					break
				}
				a[at] = 0
			}
			if at == len(a) {
				break
			}
		}
	}
}

func TestSignedAndLargeAlphabets(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 807))
	for trial := range 420 {
		m, k := rng.IntN(14)+1, rng.IntN(8)+1
		if trial < 12 {
			m = 65 + trial*52
			k = 5
		}
		a := make([]int8, m*k)
		for i := range a {
			if rng.IntN(3) != 0 {
				a[i] = int8(rng.IntN(11) - 5)
			}
		}
		checkAll(t, a, m, k, Options{MaxPatterns: rng.IntN(m + 1), PerStep: uint32(rng.IntN(4)),
			PerIndexByte: uint32(rng.IntN(2)), PerBlock: uint32(rng.IntN(2))})
	}
	for _, n := range []int{255, 256, 65535, 65536} {
		a := make([]int, n)
		for i := range a {
			a[i] = i + 1
		}
		p, err := Optimize(a, n, 1, Options{MaxPatterns: n})
		want := map[int]int{255: 1, 256: 2, 65535: 2, 65536: 4}[n]
		if err != nil || p.Additions != 0 || p.IndexBytes != uint64(n*want) ||
			p.Steps != uint64(n) || p.Multiplies != uint64(n-1) || p.PeakPatterns != n {
			t.Fatal(n, p, err)
		}
		if _, err = Optimize(a, n, 1, Options{MaxPatterns: n - 1}); err != ErrLimit {
			t.Fatal("pattern limit", n, err)
		}
	}
}

func TestLongAndInvalid(t *testing.T) {
	for _, dims := range [][2]int{{0, 0}, {1, -1}, {0, 3}, {4, 1}, {math.MaxInt, 2}} {
		if _, err := Optimize([]int8{1}, dims[0], dims[1], Options{}); err != ErrShape {
			t.Fatal(dims, err)
		}
	}
	if _, err := Optimize([]int{1}, 1, 1, Options{MaxPatterns: -1}); err != ErrShape {
		t.Fatal(err)
	}
	const k = 20001
	a := make([]int8, 4*k)
	for j := range k {
		a[j] = 1
		a[k+j] = 1
	}
	got, err := Optimize(a, 4, k, Options{MaxPatterns: 1})
	if err != nil || len(got.Blocks) != 1 || got.Additions != k-1 || got.Steps != k {
		t.Fatal(got, err)
	}
}
