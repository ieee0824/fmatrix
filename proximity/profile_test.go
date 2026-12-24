package proximity

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"reflect"
	"testing"
)

func TestAllDistances(t *testing.T) {
	const k = 16
	// Each mask tries leaving the first vertex single and matching
	// it with any admissible partner, not just the next one.
	var dp [k + 1][1 << k]uint8
	row := make([]int8, k)
	for mask := 0; mask < 1<<k; mask++ {
		for i := range row {
			row[i] = int8(mask >> i & 1)
		}
		p, err := Dense(row, 1, k, Policy{k, k, 8})
		if err != nil {
			t.Fatal(err)
		}
		c, err := CompactDense(row, 1, k, Policy{k, k, 8})
		if err != nil || !reflect.DeepEqual(c, p) {
			t.Fatal("compact", mask, c, p, err)
		}
		for r := 0; r <= k; r++ {
			if mask != 0 {
				i := bits.TrailingZeros(uint(mask))
				next := mask & (mask - 1)
				n := dp[r][next] + 1
				for j := i + 1; j < k && j <= i+r; j++ {
					if next&(1<<j) != 0 {
						n = min(n, 1+dp[r][next^(1<<j)])
					}
				}
				dp[r][mask] = n
			}
			n := int64(dp[r][mask])
			want := Count{n, n / 8, n % 8}
			if p.ByRadius[r] != want {
				t.Fatalf("mask %016b radius %d: %v vs %v", mask, r, p.ByRadius[r], want)
			}
		}
	}
}

func simple(a []int8, m, k int, p Policy) Profile {
	x := Profile{ByRadius: make([]Count, p.Radius+1)}
	for i := range m {
		for j := 0; j < k; j += p.Span {
			row := a[i*k+j : i*k+min(k, j+p.Span)]
			x.Segments++
			for r := range x.ByRadius {
				n, stop := 0, -1
				for q, v := range row {
					if v == 0 {
						continue
					}
					if q <= stop {
						stop = -1
					} else {
						n++
						stop = q + r
					}
				}
				if r == 0 && n > 0 {
					x.Occupied++
				}
				y := &x.ByRadius[r]
				y.Records += int64(n)
				y.Groups += int64(n / p.Group)
				y.Tail += int64(n % p.Group)
			}
		}
	}
	return x
}

func TestProfiles(t *testing.T) {
	rng := rand.New(rand.NewPCG(8126734, 24531))
	for trial := range 1000 {
		m, k := 1+rng.IntN(14), 1+rng.IntN(305)
		a := make([]int8, m*k)
		var cols, ends []int
		for i := range m {
			for j := range k {
				if rng.IntN(trial%43+1) == 0 {
					a[i*k+j] = -7
					cols = append(cols, j)
				}
			}
			ends = append(ends, len(cols))
		}
		p := Policy{1 + rng.IntN(350), rng.IntN(38), 1 + rng.IntN(17)}
		d, err := Dense(a, m, k, p)
		if err != nil {
			t.Fatal(err)
		}
		s, err := Sparse(cols, ends, k, p)
		w := simple(a, m, k, p)
		c, ce := CompactDense(a, m, k, p)
		b, be := CompactSparse(cols, ends, k, p)
		if ce != nil || be != nil || !reflect.DeepEqual(b, w) || !reflect.DeepEqual(c, w) {
			t.Fatal("compact", trial, p, c, b, w, ce, be)
		}
		if err != nil || !reflect.DeepEqual(d, w) || !reflect.DeepEqual(w, s) {
			t.Fatal(trial, p, d, s, w, err)
		}
	}
}

func TestSparseArguments(t *testing.T) {
	p := Policy{math.MaxInt32, 6, 8}
	s, err := Sparse([]int{1, math.MaxInt32 - 2, math.MaxInt32 - 1}, []int{0, 3, 3}, math.MaxInt32, p)
	if err != nil || s.Segments != 3 || s.Occupied != 1 || s.ByRadius[1].Records != 2 {
		t.Fatal(s, err)
	}
	if _, err := Sparse(nil, []int{0, 0}, math.MaxInt32, p); err != nil {
		t.Fatal(err)
	}
	for _, cols := range [][]int{{0, 0}, {4, 0}, {-1}, {5}} {
		if _, err := Sparse(cols, []int{len(cols)}, 5, p); err != ErrShape {
			t.Fatal(cols)
		}
	}
	for _, e := range [][]int{nil, {-1, 1}, {1, 0, 1}, {1, 2}, {2, 1}} {
		if _, err := Sparse([]int{0}, e, 5, p); err != ErrShape {
			t.Fatal(e)
		}
	}
	for _, o := range []Policy{{0, 1, 1}, {1, -1, 1}, {1, 1, 0}, {1, math.MaxInt, 8}} {
		if _, err := Dense([]int8{1}, 1, 1, o); err != ErrShape {
			t.Fatal(o)
		}
	}
}

func TestTailReversal(t *testing.T) {
	p, err := Sparse([]int{0, 1, 3, 5, 7, 9, 11, 13}, []int{8}, 14, Policy{14, 1, 8})
	if err != nil || p.ByRadius[0] != (Count{8, 1, 0}) || p.ByRadius[1] != (Count{7, 0, 7}) {
		t.Fatal(p, err)
	}
}
