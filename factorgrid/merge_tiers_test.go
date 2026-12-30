package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Dense oracle: a parent may use only a cut at the highest available
// level. Price it by checking all pairs of dense row restrictions.
func denseLevelOptimum(a []int64, d int, widths []int) int {
	stage := make([]int, d)
	for span, h := 1, 0; span < d; h++ {
		span *= widths[h]
		for k := span; k < d; k += span {
			stage[k]++
		}
	}
	dp := make([]int, d*d)
	for h := 2; h <= d; h++ {
		for l := h - 2; l >= 0; l-- {
			top := slices.Max(stage[l+1 : h])
			best := len(a) + 1
			for k := l + 1; k < h; k++ {
				if stage[k] < top {
					continue
				}
				cost := dp[l*d+k-1] + dp[k*d+h-1]
				for i := 0; i < len(a); i += d {
					x, y := false, false
					for j := l; j < h; j++ {
						if a[i+j] != 0 {
							x = x || j < k
							y = y || j >= k
						}
					}
					if !x || !y {
						continue
					}
					seen := false
					for j := 0; j < i; j += d {
						if slices.Equal(a[j+l:j+h], a[i+l:i+h]) {
							seen = true
							break
						}
					}
					if !seen {
						cost++
					}
				}
				best = min(best, cost)
			}
			dp[l*d+h-1] = best
		}
	}
	return dp[d-1]
}

func testTierInput(rng *rand.Rand, d, m, trial int) ([]int64, []MergeTerm) {
	a := make([]int64, d*m)
	var e []MergeTerm
	for i := range a {
		if i >= d && rng.IntN(10) < trial%11 {
			continue
		}
		v := int64(1)
		if trial%3 == 0 {
			v = []int64{1, 1, -1, 2, -1 << 63, 1<<63 - 1}[rng.IntN(6)]
		}
		a[i] = v
		e = append(e, MergeTerm{i / d, i % d, v})
	}
	rng.Shuffle(len(e), func(i, j int) { e[i], e[j] = e[j], e[i] })
	return a, e
}

func TestMergeTierOptimum(t *testing.T) {
	rng := rand.New(rand.NewPCG(3189, 367))
	total, worse := 0, 0
	for trial := range 180 {
		d, r := 2+rng.IntN(16), 2+rng.IntN(11)
		a, e := testTierInput(rng, d, r, trial)
		exact := denseLevelOptimum(a, d, []int{d})
		for _, b := range []int{2, 3, 4, 5, 8, d} {
			if b > d {
				continue
			}
			var w []int
			for m := d; m > 1; m = 1 + (m-1)/b {
				w = append(w, min(b, m))
			}
			want := denseLevelOptimum(a, d, w)
			p, s, err := CompileMergeTiers(e, r, d, b, MergeSearchOptions{})
			if err != nil {
				t.Fatal(trial, d, b, err)
			}
			sum := 0
			for _, x := range s.ByLevel {
				sum += x
			}
			if sum != want || p.Stats().Additions != want || want < exact || want > s.Factor*exact ||
				s.Symbols > 2*len(e) || s.Rows > s.Symbols/2 || s.Active != d || s.Width != b || !slices.Equal(w, s.Degrees) {
				t.Fatal(trial, d, b, want, exact, p.Stats(), s)
			}
			total++
			if want > exact {
				worse++
			}
			checkArithmetic(t, a, r, d, rand.New(rand.NewPCG(uint64(trial), uint64(b))), p)
		}
	}
	if worse == 0 {
		t.Fatal("no loss")
	}
	t.Log("fixed hierarchies, strictly above optimum", total, worse)
}

func TestMergeTierTranspose(t *testing.T) {
	rng := rand.New(rand.NewPCG(552, 3695))
	for trial := range 120 {
		m, n := 1+rng.IntN(38), 1+rng.IntN(43)
		a := make([]int64, m*n)
		var e []MergeTerm
		for j := range a {
			if rng.IntN(10) < trial%11 {
				continue
			}
			v := int64(rng.IntN(3) - 1)
			if v != 0 {
				a[j] = v
				e = append(e, MergeTerm{j / n, j % n, v})
			}
		}
		for _, tr := range []bool{false, true} {
			exact, err := CompileMerge(a, m, n, MergeOptions{Mode: MergeIntervals, ByRows: tr})
			if err != nil {
				t.Fatal(err)
			}
			for _, b := range []int{2, 5, maxBandInt} {
				opt := MergeSearchOptions{ByRows: tr}
				p, s, e1 := CompileMergeTiers(e, m, n, b, opt)
				if e1 != nil {
					t.Fatal(e1)
				}
				add := 0
				for _, k := range s.ByLevel {
					add += k
				}
				want := exact.stats(tr)
				if add != p.stats(tr).Additions || add < want.Additions || add > s.Factor*want.Additions ||
					p.stats(tr).Multiplies != want.Multiplies || s.Active <= b && add != want.Additions {
					t.Fatal(trial, m, n, tr, b, p.stats(tr), want, s)
				}
				if len(e) > 0 {
					checkArithmetic(t, a, m, n, rand.New(rand.NewPCG(uint64(trial), uint64(b))), p)
				}
				opt.Checks = uint64(m+n+len(e)) + s.Splits
				if _, _, err := CompileMergeTiers(e, m, n, b, opt); err != nil {
					t.Fatal(err)
				}
				opt.Checks--
				if _, _, err := CompileMergeTiers(e, m, n, b, opt); err != ErrMergeLimit {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestMergeTierLongPasses(t *testing.T) {
	if testing.Short() {
		t.Skip("large sparse hierarchy")
	}
	const d = 65537
	e := make([]MergeTerm, 0, 3*d-2)
	for i := range d {
		e = append(e, MergeTerm{0, i, 1})
		if i+1 < d {
			e = append(e, MergeTerm{i + 1, i, 2}, MergeTerm{i + 1, d - 1, 1})
		}
	}
	p, s, err := CompileMergeTiers(e, d, d, 8, MergeSearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if s.Symbols-s.Rows != len(e)-d || s.Symbols > 2*(len(e)-d) || p.Stats().Additions != 2*d-2 || p.Stats().Multiplies != d-1 {
		t.Fatal(s, p.Stats())
	}
	x, y := make([]int64, d), make([]int64, d)
	sum := int64(0)
	for i := range x {
		x[i] = int64(i)*1993 + 1
		sum += x[i]
	}
	if err := p.Mul(y, x, 1, make([]int64, p.WorkLen())); err != nil {
		t.Fatal(err)
	}
	if y[0] != sum {
		t.Fatal(y[0], sum)
	}
	for i := 0; i < d-1; i++ {
		if y[i+1] != 2*x[i]+x[d-1] {
			t.Fatal(i)
		}
	}
	t.Log("leaves, records, symbols, splits, additions by tier", s.Active, s.Rows, s.Symbols, s.Splits, s.ByLevel)
}
