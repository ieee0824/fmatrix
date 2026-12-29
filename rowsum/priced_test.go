package rowsum

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func maskMatrix(rows []int, k int) []int8 {
	a := make([]int8, len(rows)*k)
	for i, r := range rows {
		for j := range k {
			a[i*k+j] = int8((r >> j) & 1)
		}
	}
	return a
}

func checkPriced[T Integer](t *testing.T, a []T, m, k int, opt PricedOptions) PricedStats {
	t.Helper()
	p, s, err := CompilePriced(a, m, k, opt)
	if err != nil {
		t.Fatal(err, m, k, opt)
	}
	b, base, err := CompileStream(a, m, k, opt.Base)
	if err != nil || base != s.Base {
		t.Fatal("base", base, s, err)
	}
	v := counts{s.Additions, s.Shared}
	if s.Rejected != 0 || p.References() != s.Additions+s.Shared+base.ActiveRows || p.Shared() != s.Shared ||
		p.References() > base.Nonzeros || s.Cost != opt.Prices.total(v) || s.Bound > s.Cost ||
		s.Cost > opt.Prices.total(counts{base.Additions, b.Shared()}) ||
		s.Cost > opt.Prices.total(counts{adds: base.DirectAdditions}) ||
		s.Work < 0 || s.Work > opt.Budget || s.TiesCertified && !s.Optimal() {
		t.Fatal("accounting", s, opt, m, k, p.References(), p.Shared())
	}
	for _, n := range []int{1, 3} {
		rhs := make([]int64, n*k)
		for j := range rhs {
			rhs[j] = int64(j+11) * 0x710f8397ad09
		}
		out := make([]int64, m*n)
		work := make([]int64, p.WorkLen(1))
		if err := p.Mul(out, rhs, n, work); err != nil ||
			!slices.Equal(out, direct(a, m, k, rhs, n)) {
			t.Fatal("product", m, k, n, s, opt, err)
		}
	}
	return s
}

func TestPricedFour(t *testing.T) {
	lib := dictionaries4()
	rng := rand.New(rand.NewPCG(20261229, 8802))
	var rows [4]int
	count, exact, reduced, closed := 0, 0, 0, 0
	var walk func(int, int)
	walk = func(i, low int) {
		if i < 4 {
			for x := low; x < 16; x++ {
				rows[i] = x
				walk(i+1, x)
			}
			return
		}
		a := maskMatrix(rows[:], 4)
		tab := frontier4(lib, rows[:])
		for _, p := range []Prices{{1, 0}, {2, 1}, {1, 1}, {2, 3}, {1, 2}, {1, 4}, {math.MaxUint32, math.MaxUint32 - 1}} {
			want := minimum4(tab, p)
			for _, budget := range []int64{int64(rng.IntN(400)), 1 << 23} {
				opt := PricedOptions{Prices: p, Budget: budget}
				prog, s, err := CompilePriced(a, 4, 4, opt)
				count++
				if err != nil || s.Rejected != 0 || s.Bound > p.total(want) || s.Cost < p.total(want) ||
					s.Work > budget || prog.Shared() != s.Shared || prog.References() != s.Additions+s.Shared+s.Base.ActiveRows {
					t.Fatal("bounds", err, rows, opt, s, want)
				}
				if s.Optimal() {
					closed++
				}
				if s.TiesCertified {
					exact++
				}
				if s.Expanded > 0 {
					reduced++
				}
				if budget > 1000 && !s.TiesCertified || s.TiesCertified && want != (counts{s.Additions, s.Shared}) {
					t.Fatal("incorrect certificate", rows, opt, s, want)
				}
			}
		}
	}
	walk(0, 0)
	t.Log("programs", count, "cost certified", closed, "ties certified", exact, "plans tried with expansion", reduced)
}

func TestPriceContract(t *testing.T) {
	a := []int8{1}
	for _, opt := range []PricedOptions{{}, {Prices: Prices{1, 0}, Budget: -1}} {
		if _, _, err := CompilePriced(a, 1, 1, opt); err != ErrPrice {
			t.Fatal(opt, err)
		}
	}
	if _, _, err := CompilePriced(a, 2, 1, PricedOptions{Prices: Prices{1, 1}}); err != ErrShape {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(20261229, 8803))
	var work int64
	for trial := range 600 {
		m, k := 1+rng.IntN(21), 1+rng.IntN(18)
		a := make([]int8, m*k)
		for i := range a {
			if rng.IntN(5) == 0 {
				continue
			}
			switch trial % 5 {
			case 0:
				a[i] = int8(rng.IntN(2))
			case 1:
				a[i] = int8(rng.IntN(5) - 2)
			case 2:
				a[i] = int8(rng.IntN(256) - 128)
			case 3:
				if i%k < 5 {
					a[i] = 1
				}
			}
		}
		p := Prices{uint32(1 + rng.IntN(8)), uint32(rng.IntN(20))}
		if trial%7 == 0 {
			p = Prices{1, math.MaxUint32}
		}
		opt := PricedOptions{Prices: p, Budget: int64(rng.IntN(10000))}
		if trial%3 == 1 {
			opt.Base.OverlapBudget = 2000
		}
		if trial%6 == 0 {
			opt.Budget = 0
		}
		s := checkPriced(t, a, m, k, opt)
		work += s.Work
		if trial%11 == 0 && s != checkPriced(t, a, m, k, opt) {
			t.Fatal("nondeterministic", trial)
		}
	}
	if work == 0 {
		t.Fatal("no work")
	}
}
