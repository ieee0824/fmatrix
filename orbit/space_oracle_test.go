package orbit

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func spaceIsTree(p []int) bool {
	for i := 1; i < len(p); i++ {
		v := i
		for j := 1; j < len(p) && v != 0; j++ {
			v = p[v]
			if v < 0 {
				v = -v
			}
		}
		if v != 0 {
			return false
		}
	}
	return true
}

func TestSpaceArborescence(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 115))
	for n := 1; n <= 5; n++ {
		tree := newSpaceTree(n)
		k := n + 1
		c := make([]int64, k*k)
		p := make([]int, k)
		for rep := 0; rep < 80; rep++ {
			for i := range c {
				c[i] = int64(rng.IntN(5))
				if rep == 0 || rng.IntN(4) == 0 {
					c[i] = spaceInfinity
				}
			}
			best := spaceInfinity
			var brute func(int, int64)
			brute = func(v int, fee int64) {
				if fee >= best {
					return
				}
				if v == k {
					if spaceIsTree(p) {
						best = fee
					}
					return
				}
				for u := range k {
					if u != v {
						p[v] = u
						brute(v+1, fee+c[u*k+v])
					}
				}
			}
			brute(1, 0)
			copy(tree.cost, c)
			got := tree.solve()
			if got != best {
				t.Fatal(n, c, best, got)
			}
			if got != spaceInfinity {
				var check int64
				for v := 1; v <= n; v++ {
					check += c[tree.parent[v]*k+v]
				}
				if !spaceIsTree(tree.parent) || check != got {
					t.Fatal("expanded tree", n, c, tree.parent, got, check)
				}
			}
		}
	}
}

func TestSpaceOffset(t *testing.T) {
	freq := map[int64]int{}
	pool := [...]int64{-1 << 63, 1<<63 - 1, -32768, 127, 0, -128, 128, -1 << 31}
	rng := rand.New(rand.NewPCG(205, 4096))
	for _, q := range []int{1, 2, 4, 8} {
		for j := range 100 {
			x := spaceField{q, 1 << rng.IntN(3), false}
			y := spaceField{1, 1 << rng.IntN(3), false}
			d := make([]int64, 1+rng.IntN(6))
			for i := range d {
				d[i] = int64(rng.IntN(511) - 255)
				if j%2 == 0 {
					d[i] += pool[rng.IntN(len(pool))]
				}
			}
			bill := func(b int64) int64 {
				c := y.item(b)
				for _, v := range d {
					c += x.item(v - b)
					if c >= spaceInfinity {
						return spaceInfinity
					}
				}
				return c
			}
			want := spaceInfinity
			for b := int64(-128); b <= 127; b++ {
				want = min(want, bill(b))
			}
			got, b := spaceOffset(d, x, y, freq)
			if got != want || bill(b) != got {
				t.Fatal(d, x, y, want, got, b)
			}
		}
	}
	f := spaceField{1, 1, false}
	if c, b := spaceOffset([]int64{254}, f, f, freq); c != 4 || b != 127 {
		t.Fatal("unobserved center", c, b)
	}
	wide := spaceField{8, 1, false}
	// A 255-wide run straddling MaxInt64 has just one int8 center.
	wrap := []int64{1<<63 - 1 - 127, -1<<63 + 127}
	if c, b := spaceOffset(wrap, f, wide, freq); c != 13 || b != -1<<63 {
		t.Fatal("wrapped feasible interval", c, b)
	}
	wrap[0]--
	if c, _ := spaceOffset(wrap, f, wide, freq); c != spaceInfinity {
		t.Fatal("empty wrapped intersection", c)
	}
	if c, b := spaceOffset([]int64{0, 2}, wide, wide, freq); c != 3 || b != 1 {
		t.Fatal("majority is suboptimal", c, b)
	}
}

// For three columns, one group and entries in [-2,2], all residual
// observations are in [-4,4]. Beyond [-5,5] the shift and every
// residual are nonunits. Replacing such a shift by zero weakly
// reduces every support and width. Inside [-5,5] one byte suffices.
// Enumerate every signed tree and every remaining shift vector.
func spaceTiny(a []int64) int {
	best := 1 << 30
	charge := func(v int64) int {
		if v == 0 {
			return 0
		}
		if v == 1 || v == -1 {
			return 1
		}
		return 2
	}
	p := make([]int, 4)
	var b [3]int64
	var search func(int)
	search = func(j int) {
		if j < 4 {
			for u := -3; u <= 3; u++ {
				if u != j && u != -j {
					p[j] = u
					search(j + 1)
				}
			}
			return
		}
		if !spaceIsTree(p) {
			return
		}
		tax := 0
		d := slices.Clone(a)
		for c, u := range p[1:] {
			if u == 0 {
				continue
			}
			tax += 8
			for i := 0; i < len(a); i += 3 {
				if u < 0 {
					d[i+c] += a[i-u-1]
				} else {
					d[i+c] -= a[i+u-1]
				}
			}
		}
		for code := range 11 * 11 * 11 {
			t, price := code, tax
			for h := range b {
				b[h] = int64(t%11) - 5
				t /= 11
				price += charge(b[h])
			}
			if b != ([3]int64{}) {
				price += 16
			}
			rows, cols := 0, uint(0)
			for i := 0; i < len(d); i += 3 {
				active := false
				for c := range b {
					if v := d[i+c] - b[c]; v != 0 {
						price += charge(v)
						cols |= 1 << c
						active = true
					}
				}
				if active {
					rows++
				}
			}
			best = min(best, price+16*min(rows, bits.OnesCount(cols)))
		}
	}
	search(1)
	return best
}

func TestSpaceFullEnumeration(t *testing.T) {
	for _, a := range [][]int64{
		{1, 0, -1, 1, 0, -1, 1, 1, 0},
		append(slices.Repeat([]int64{2, 2, -1}, 9), 2, 0, -1, -2, 1, 0, 0, -1, 1),
		{1, -2, 1, 0, 1, 2, 1, -2, 1, 2, -2, 2, -1, 1, 0, 0, 0, 0},
	} {
		want := uint64(spaceTiny(a))
		for _, r := range []int{0, 1, 2} {
			_, st := spaceCheck(t, a, len(a)/3, 3, nil, 1, SpaceOptions{Top: r, PayloadOnly: true})
			if st.LowerBytes > want || st.Bytes < want || (st.Bytes-want)*uint64(r)*17 > 16*want {
				t.Fatal(r, a, want, st)
			}
		}
	}
}
