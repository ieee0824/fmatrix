package hierarchy

import (
	"fmatrix/internal/sumcases"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestRefit(t *testing.T) {
	rng := rand.New(rand.NewPCG(130, 5))
	for _, b := range []int{1, 3, 6, 8, 10, 36} {
		n := b * b
		var a []int64
		if b == 36 {
			if testing.Short() {
				continue
			}
			a = sumcases.HiddenHierarchy(6)
		} else if b >= 6 {
			a = sample(b, 1, rng)
		} else {
			a = make([]int64, n*n)
		}
		p, err := Compile(a, n)
		if err != nil {
			t.Fatal(err)
		}
		s := p.Stats()
		if b >= 6 && s.Levels == 0 {
			t.Fatal("no plan", s)
		}
		next := slices.Clone(a)
		for i := range next {
			if b < 6 {
				next[i] = int64(i) - 3
			} else {
				next[i] *= int64(2+i/n%5) * int64(1+i%n%4)
			}
		}
		own := slices.Clone(next)
		q, err := p.Refit(next)
		if err != nil || s.Levels != q.Stats().Levels || s.Corrections != q.Stats().Corrections || q.WorkLen() != p.WorkLen() {
			t.Fatal(b, err, s, q.Stats())
		}
		clear(next)
		check(t, own, q, 1, true)
		check(t, a, p, 1, false)
		if _, err := q.Refit(own[1:]); err != ErrShape {
			t.Fatal("shape", err)
		}
		if b >= 6 {
			own[len(a)-1]++
			if _, err := q.Refit(own); err != ErrStructure {
				t.Fatal("single edit", err)
			}
			own[len(a)-1] = 0
			if _, err := q.Refit(own); err != ErrStructure {
				t.Fatal("nonpositive", err)
			}
		}
	}
	var zero *Matrix
	if _, err := zero.Refit(nil); err != ErrShape {
		t.Fatal(err)
	}
}

func TestCheckedRestore(t *testing.T) {
	// (2^62+1)*4 wraps to 4. It must not fit a positive int64 target.
	for _, tc := range []struct {
		a, w []int64
		ok   bool
	}{
		{[]int64{1<<62 + 1, 4}, []int64{1, 4}, false},
		{[]int64{5, 6}, []int64{2, 3}, false},
		{[]int64{math.MaxInt64, 1}, []int64{math.MaxInt64, 1}, true},
		{[]int64{18, 12}, []int64{3, 2}, true},
	} {
		v := view{tc.a, 2, false}
		d := []int64{0}
		ok := v.restore(d, 0, 1, []int{0}, []int{0, 1}, tc.w)
		if ok != tc.ok || ok && (d[0]*tc.w[0] != tc.a[0] || d[0]*tc.w[1] != tc.a[1]) {
			t.Fatal(tc, ok, d)
		}
	}
}
