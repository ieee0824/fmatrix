package hierarchy

import (
	"fmatrix/internal/sumcases"
	"math/rand/v2"
	"slices"
	"testing"
)

// Each row except the first uses a perfect matching on the b
// columns. Across rows every unordered pair gets matched once.
// Thus against row zero every heavy class in the correct half
// has at least 2m members. No single peer reveals a q-class.
func pairedChildren(b int, seed uint32) []int64 {
	n, m := b*b, b/2
	random := func() int64 { seed = 1664525*seed + 1013904223; return 7 + int64((seed>>2)%10000) }
	d := make([]int64, 2*b*n)
	for t := range 2 * b {
		rows, cols := make([]int64, b), make([]int64, b)
		for i := range b {
			rows[i] = random()
		}
		for i := range b {
			cols[i] = random()
		}
		for p := range b {
			w := make([]int64, b)
			for q := range b {
				v := int64(1)
				if p != 0 {
					g := p - 1
					partner := (2*g - q + 2*b - 2) % (b - 1)
					if q == b-1 {
						partner = g
					} else if q == g {
						partner = b - 1
					}
					k := min(q, partner)
					if w[k] == 0 {
						w[k] = random()
					}
					v = w[k]
				}
				d[t*n+p*b+q] = rows[p] * cols[q] * v
			}
		}
	}
	tr := func(i, j int) int64 {
		v := int64(2*(j%m) + 1)
		if i%m == j%m {
			v += 3
		}
		return v
	}
	a := make([]int64, n*n)
	for r := range n {
		i, p := r/b, r%b
		for c := range n {
			j, q := c/b, c%b
			if i/m == j/m {
				a[r*n+c] = d[i*n+p*b+q] * tr(i, j)
			} else {
				a[r*n+c] = 2 * d[(b+j)*n+q*b+p] * tr(j, i)
			}
		}
	}
	return a
}

// An early ratio of six occurs twice on unrelated axes, below
// threshold three in either direction. The complete U table holds.
func accidentalPair() []int64 {
	seed := uint32(1986)
	d := make([]int64, 12*36)
	for k := range d {
		seed = 1664525*seed + 1013904223
		d[k] = 200003 + int64(seed%2000000)
	}
	d[42], d[43] = 1000013, 5000215
	d[0], d[1] = 3*d[42], 66*(d[43]/5)
	tr := func(i, j int) int64 {
		if i%3 == j%3 {
			return []int64{2, 11, 13}[j%3]
		}
		return []int64{1, 5, 7}[j%3]
	}
	a := make([]int64, 36*36)
	for r := range 36 {
		for c := range 36 {
			i, j, k := r/6, c/6, r%6*6+c%6
			if i/3 == j/3 {
				a[r*36+c] = d[36*i+k] * tr(i, j)
			} else {
				a[r*36+c] = d[36*(6+j)+k] * tr(j, i)
			}
		}
	}
	return a
}

func nonsingular65521(a []int64, n int) bool {
	a = slices.Clone(a)
	for k := range a {
		a[k] %= 65521
	}
	for j := range n {
		i := j
		for i < n && a[i*n+j] == 0 {
			i++
		}
		if i == n {
			return false
		}
		for q := j; q < n; q++ {
			a[j*n+q], a[i*n+q] = a[i*n+q], a[j*n+q]
		}
		for r := j + 1; r < n; r++ {
			for q := n - 1; q >= j; q-- {
				a[r*n+q] = (a[r*n+q]*a[j*n+j] - a[r*n+j]*a[j*n+q]) % 65521
			}
		}
	}
	return true
}

func TestRefineWeakTable(t *testing.T) {
	for _, b := range []int{6, 8, 10} {
		n, m := b*b, b/2
		var a []int64
		if b == 6 {
			a = accidentalPair()
		} else {
			a = pairedChildren(b, uint32(430+m))
		}
		tmp := slices.Clone(a)
		slices.Sort(tmp)
		if tmp[0] <= 0 || len(slices.Compact(tmp)) != n*n || !nonsingular65521(a, n) {
			t.Fatal("bad fixture", b)
		}
		v := view{a, n, false}
		all := serial(n)
		for side := range 2 {
			for r := range n {
				for s := range n {
					if r == s {
						continue
					}
					var want []int
					g := r/(n/2) ^ side
					if r/b == s/b {
						want = all[g*n/2:][:n/2]
					} else if r/(n/2) == s/(n/2) && r%b == s%b {
						want = all[(1-g)*n/2:][:n/2]
					}
					h := v.sweep(r, s, m, all)
					if !slices.Equal(h.heavy, want) {
						t.Fatal("mask", b, side, r, s)
					}
					if r == 0 && s < b && b != 6 && len(h.least) != b {
						t.Fatal("unexpected singleton", b, side, s)
					}
				}
			}
			v = v.transpose()
		}
		rng := rand.New(rand.NewPCG(139, uint64(b)))
		for j := range 24 {
			rows, cols := rng.Perm(n), rng.Perm(n)
			if j == 0 {
				rows, cols = serial(n), serial(n)
				if b == 6 {
					rows[1], rows[7] = 7, 1
					cols[1], cols[7] = 7, 1
				}
			}
			for i, r := range rows {
				for k, c := range cols {
					tmp[i*n+k] = a[r*n+c]
				}
			}
			for _, mode := range []Search{Auto, Votes, Refine, Minors} {
				p, err := CompileWith(tmp, n, Options{Search: mode, Seed: uint64(j)})
				if err != nil {
					t.Fatal(err)
				}
				if mode == Minors {
					if j == 0 && p.Stats().Levels != 0 {
						t.Fatal("expected miss", b)
					}
				} else if p.Stats().Levels != 1 {
					t.Fatal(b, j, mode, p.Stats())
				}
				check(t, tmp, p, 2, true)
			}
		}
	}
}

func TestRefineSubproblems(t *testing.T) {
	for _, b := range []int{6, 8, 10, 18, 24} {
		n := b * b
		a := sumcases.HiddenRandom(b, (b/2-1)/2, 9)
		for seed := range 5 {
			opt := Options{Search: Refine, Seed: uint64(seed)}
			p, err := CompileWith(a, n, opt)
			if err != nil || p.Stats().Levels != 1 {
				t.Fatal(n, seed, err, p.Stats())
			}
			check(t, a, p, 1, false)
		}
		a[n*n-1]++
		p, err := CompileWith(a, n, Options{Search: Refine})
		if err != nil || p.Stats().Levels != 0 {
			t.Fatal("single edit", n, err)
		}
		check(t, a, p, 1, false)
	}
	if testing.Short() {
		return
	}
	a := sumcases.SignedHierarchy(6)
	p, err := CompileWith(a, 1296, Options{Search: Refine})
	if err != nil || p.Stats().Levels != 2 || p.Stats().Multiplies != 44784 {
		t.Fatal("nested", err, p.Stats())
	}
	check(t, a, p, 1, true)
}
