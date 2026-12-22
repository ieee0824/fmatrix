package blockquant

import (
	"fmatrix/lowbit"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Enumerate the cuts of one tree without pruning by cost or budget.
func cuts(start, w, k int) [][]int {
	if w == 16 {
		return [][]int{{16}}
	}
	if start+w/2 >= k {
		return cuts(start, w/2, k)
	}
	out := [][]int{{w}}
	left, right := cuts(start, w/2, k), cuts(start+w/2, w/2, k)
	for _, a := range left {
		for _, b := range right {
			out = append(out, append(slices.Clone(a), b...))
		}
	}
	return out
}

// Directly rescan the logical input with no DP state.
func scoreCut(x []float32, m, k int, widths []int, fit Fit) float64 {
	var total float64
	for i := range m {
		start := 0
		for _, w := range widths {
			end := min(start+w, k)
			_, score := fitScale(x[i*k+start:i*k+end], fit, make([]float32, end-start))
			total += score
			start = end
		}
	}
	return total
}

func TestAllCuts(t *testing.T) {
	rng := rand.New(rand.NewPCG(2383, 6639))
	for _, k := range []int{107, 128} {
		const m = 13
		x := make([]float32, m*k)
		for h := range x {
			x[h] = float32(rng.NormFloat64())
			if h%91 == 0 {
				x[h] *= 10
			}
		}
		all := cuts(0, 128, k)
		if k == 128 && len(all) != 26 {
			t.Fatal(len(all))
		}
		for _, fit := range []Fit{MaxAbs, LeastSquares, Chord} {
			costs := make([][2]float64, len(all))
			for i, w := range all {
				costs[i][0] = scoreCut(x, 8, k, w, fit)
				costs[i][1] = scoreCut(x[8*k:], m-8, k, w, fit)
			}
			for b := 2; b <= 17; b++ {
				best := math.Inf(1)
				for i, v := range all {
					for j, w := range all {
						if len(v)+len(w) <= b {
							best = min(best, costs[i][0]+costs[j][1])
						}
					}
				}
				p, err := Partition(x, m, k, 16, b, fit)
				if err != nil || len(p.Segments) > b || math.Abs(best-p.SquaredError) > 1e-12*best {
					t.Fatal(k, fit, b, best, p, err)
				}
			}
		}
	}
}

// The first strip has equal halves, hence no initial gain, but a
// second split makes one half exact. The second strip offers a
// strictly positive small initial gain and no further improvement.
func TestGreedyMissesOptimum(t *testing.T) {
	x := make([]float32, 16*64)
	for i := range x {
		if i < 8*64 {
			x[i] = []float32{7, 1.49, 7, 1.49}[i%64/16]
		} else {
			x[i] = []float32{7, 7, 6.95, 6.95}[i%64/16]
		}
	}
	p, err := Partition(x, 16, 64, 16, 4, MaxAbs)
	if err != nil || len(p.Segments) != 4 || p.Segments[3].Width != 64 {
		t.Fatal("missed optimum")
	}
	greedy := scoreCut(x, 8, 64, []int{32, 32}, MaxAbs) + scoreCut(x[8*64:], 8, 64, []int{32, 32}, MaxAbs)
	if !(p.SquaredError < 0.52*greedy) {
		t.Fatal(p.SquaredError, greedy)
	}
}

func TestUniformBoundAndPacking(t *testing.T) {
	rng := rand.New(rand.NewPCG(7115, 647))
	for _, d := range [][2]int{{3, 1}, {8, 16}, {13, 127}, {16, 1280}, {24, 4480}} {
		m, k := d[0], d[1]
		w, x := make([]float32, m*k), make([]int8, k)
		for i := range w {
			w[i] = rng.Float32()*5 - 2
		}
		for i := range x {
			x[i] = int8(rng.Uint32())
		}
		for _, fit := range []Fit{MaxAbs, LeastSquares, Chord} {
			u, err := Uniform(w, m, k, 512, fit)
			if err != nil {
				t.Fatal(err)
			}
			p, err := Partition(w, m, k, 16, len(u.Segments), fit)
			if err != nil || p.SquaredError > u.SquaredError*(1+1e-12) || len(p.Segments) > len(u.Segments) {
				t.Fatal("uniform candidate", err)
			}
			a, err := p.Pack()
			if err != nil {
				t.Fatal(err)
			}
			want, got := make([]float32, m), make([]float32, m)
			row, start := 0, 0
			for _, s := range p.Segments {
				end := min(start+s.Width, k)
				for i := range min(8, m-row) {
					var dot int64
					for j := start; j < end; j++ {
						dot += int64(p.Digits[(row+i)*k+j]) * int64(x[j])
					}
					want[row+i] += float32(float32(dot) * s.Scale[i])
				}
				start = end
				if end == k {
					row += 8
					start = 0
				}
			}
			if a.MulVec(got, x) != nil || !slices.Equal(want, got) {
				t.Fatal(m, k, fit)
			}
		}
	}
}

func TestInvalid(t *testing.T) {
	x := make([]float32, 16*16)
	for _, n := range []int{-1, 0, 1} {
		if _, err := Partition(x, 16, 16, 16, n, MaxAbs); err != lowbit.ErrShape {
			t.Fatal(n, err)
		}
	}
	for _, w := range []int{0, 8, 24, 1 << 20} {
		if _, err := Uniform(x, 16, 16, w, MaxAbs); err != lowbit.ErrShape {
			t.Fatal(w, err)
		}
	}
	if _, err := Uniform(x, 16, 16, 16, Fit(8)); err != lowbit.ErrScale {
		t.Fatal(err)
	}
	x[3] = float32(math.Inf(1))
	if _, err := Uniform(x, 16, 16, 16, MaxAbs); err != lowbit.ErrValue {
		t.Fatal(err)
	}
}

func TestFrontier(t *testing.T) {
	const m, k = 28, 528
	x := make([]float32, m*k)
	rng := rand.New(rand.NewPCG(3792, 47))
	for i := range x {
		x[i] = rng.Float32() * 30
	}
	budgets := []int{9, 4, 14, 199, 14, 5, 6}
	table, err := Frontier(x, m, k, 32, budgets, MaxAbs)
	if err != nil {
		t.Fatal(err)
	}
	for j, b := range budgets {
		p, err := Partition(x, m, k, 32, b, MaxAbs)
		v := table[j]
		if err != nil || !slices.Equal(p.Digits, v.Digits) || !slices.Equal(p.Segments, v.Segments) || p.SquaredError != v.SquaredError {
			t.Fatal(b, err)
		}
	}
	table[2].Digits[0]++
	if table[2].Digits[0] == table[4].Digits[0] {
		t.Fatal("shared result")
	}
	if _, err := Frontier(x, m, k, 32, nil, MaxAbs); err != lowbit.ErrShape {
		t.Fatal(err)
	}
}

func TestWithinBound(t *testing.T) {
	const m, k = 16, 128
	x := make([]float32, m*k)
	rng := rand.New(rand.NewPCG(987, 71))
	for i := range x {
		x[i] = float32(rng.NormFloat64())
		if i%43 == 0 {
			x[i] *= 10
		}
	}
	for _, fit := range []Fit{LeastSquares, MaxAbs, Chord} {
		c, err := Analyze(x, m, k, 16, 16, fit)
		if err != nil {
			t.Fatal(err)
		}
		best := math.Inf(1)
		for b := 2; b <= 16; b++ {
			p, err := c.AtMost(b)
			if err != nil {
				t.Fatal(err)
			}
			if p.SquaredError >= best {
				continue
			}
			best = p.SquaredError
			match, err := c.Within(best)
			if err != nil || len(match.Segments) != b || match.SquaredError > best {
				t.Fatal(b, fit, err)
			}
			strict, err := c.Within(math.Nextafter(best, 0))
			if err == nil && (len(strict.Segments) <= b || strict.SquaredError >= best) {
				t.Fatal("accepted an excess")
			}
		}
		for _, u := range []float64{-1, 0, math.NaN(), math.Inf(1)} {
			if _, err := c.Within(u); err != ErrUnattainable {
				t.Fatal("target", u, err)
			}
		}
		for _, b := range []int{1, 17} {
			if _, err := c.AtMost(b); err != lowbit.ErrShape {
				t.Fatal("budget", b, err)
			}
		}
	}
	clear(x)
	c, _ := Analyze(x, m, k, 16, 16, LeastSquares)
	p, err := c.Within(0)
	if err != nil || len(p.Segments) != 2 {
		t.Fatal("exact zeros")
	}
}
