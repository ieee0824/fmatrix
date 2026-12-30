package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Materialize this small control independently of the compiler.
func primitive27(a []int64) []int64 {
	b := slices.Clone(a)
	for _, stride := range []int{1, 27} {
		for i := range 27 {
			var g uint64
			for j := range 27 {
				g = gcd(g, uint64(b[i*(27/stride)+j*stride]))
			}
			for j := range 27 {
				b[i*(27/stride)+j*stride] /= int64(g)
			}
		}
	}
	return b
}

// Work directly in exponents of 2. State-specific divisors range
// independently from 0 through the minimum path exponent, inclusive.
// Check non-negativity on every edge before counting distinct tables.
func fullTransfers(b []int64, order [3]int) (best, examined, valid int) {
	const n = 27
	var code [n]int
	for i := range n {
		for _, j := range order {
			code[i] = 3*code[i] + i/[3]int{9, 3, 1}[j]%3
		}
	}
	var height, choice [4][n]int
	var prefix [4][n][n]int
	for t, w := range [4]int{27, 9, 3, 1} {
		for u := range n {
			height[t][u] = 64
			for y := range n {
				prefix[t][u][y] = 64
			}
		}
		for i, x := range code {
			for j, y := range code {
				e := bits.TrailingZeros64(uint64(b[i*n+j]))
				s := x/w*w + y%w
				height[t][s] = min(height[t][s], e)
				prefix[t][s][y] = min(prefix[t][s][y], e)
			}
		}
	}
	type label struct{ stage, id int }
	var free []label
	for t := range 4 {
		for i, d := range height[t] {
			if d > 0 {
				free = append(free, label{t, i})
			}
		}
	}
	best = 1 << 20
	var walk func(int)
	walk = func(pos int) {
		if pos < len(free) {
			f := free[pos]
			for h := 0; h <= height[f.stage][f.id]; h++ {
				choice[f.stage][f.id] = h
				walk(pos + 1)
			}
			return
		}
		examined++
		bytes := 0
		for t, w := range [3]int{9, 3, 1} {
			seen := map[[9]int]bool{}
			for u := range 9 {
				var table [9]int
				for a := range 3 {
					for j := range 3 {
						y := j*w + u%w
						s := u/w*3*w + y
						z := (u/w*3+a)*w + u%w
						left := prefix[t][s][y] - height[t][s] + choice[t][s]
						right := prefix[t+1][z][y] - height[t+1][z] + choice[t+1][z]
						if right < left {
							return
						}
						table[3*a+j] = right - left
					}
				}
				seen[table] = true
			}
			bytes += min(9*72, len(seen)*72+9)
			if len(seen) == 1 {
				bytes -= 9
			}
		}
		valid++
		best = min(best, bytes)
	}
	walk(0)
	return
}

func TestAllTransfers27(t *testing.T) {
	a := mixedMatrix()
	b := primitive27(a)
	if !slices.Equal(primitive27(b), b) {
		t.Fatal("not primitive")
	}
	all, ok := 0, 0
	for _, s := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		best, n, h := fullTransfers(b, s)
		all += n
		ok += h
		if s[1] == 1 && (best != 1035 || n != 36 || h != 20) || s[1] != 1 && (best != 1107 || n != 6 || h != 6) {
			t.Fatal(s, best, n, h)
		}
	}
	t.Log("all divisor choices", all, "legal", ok)
	transpose := func(a []int64) []int64 {
		x := make([]int64, len(a))
		for i, z := range a {
			x[i%27*27+i/27] = z
		}
		return x
	}
	for i, v := range [][]int64{a, transpose(a), b, transpose(b)} {
		p, err := CompileJoint(v, 27, 27, StorageFirst, 0)
		if err != nil {
			t.Fatal(err)
		}
		s := p.Stats()
		if 8*s.Coefficients+s.IndexBytes != []int{1035, 216, 1035, 1035}[i] {
			t.Fatal(i, s)
		}
		checkPaths(t, v, 27, 27, p)
		checkApplication(t, v, 27, 27, rand.New(rand.NewPCG(233, 1)), p)
	}
}
