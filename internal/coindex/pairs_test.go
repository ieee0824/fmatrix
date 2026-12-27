package coindex

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

func TestDenseReachability(t *testing.T) {
	for n := 1; n <= 16; n++ {
		f, g := 1, 1
		for range n {
			f, g = g, f+g
		}
		s := solver{n: n}
		if s.prepare() != g {
			t.Fatal("state count", n, g)
		}
		visited, used := make([]bool, 1<<n), make([]bool, g)
		var search func(uint16)
		search = func(u uint16) {
			if visited[u] {
				return
			}
			visited[u] = true
			k := s.rank(u)
			if k >= g || used[k] {
				t.Fatal("collision", n, u, k)
			}
			used[k] = true
			if u == 0 {
				return
			}
			v := u & (u - 1)
			search(v)
			for z := v; z != 0; z &= z - 1 {
				search(v &^ (z & -z))
			}
		}
		search(uint16(1)<<n - 1)
		for u, ok := range visited {
			possible := 2*bits.TrailingZeros16(uint16(u)) >= n-bits.OnesCount16(uint16(u))
			if ok != possible {
				t.Fatal(n, u, possible)
			}
		}
		for k, v := range used {
			if !v {
				t.Fatal("hole", n, k)
			}
		}
	}
}

// Independent full-mask DP, removing the highest bit. Check both the
// objective and the lexicographically preferred matching.
func check(t *testing.T, c *Costs, n, price int) {
	t.Helper()
	out, ok := Solve(c, n, price)
	if ring, valid := SolveRing(c, n, price); valid != ok || ring != out {
		t.Fatal("ring disagrees with full reconstruction", n, price, ring, out)
	}
	if !ok {
		t.Fatal("rejected")
	}
	all := make([]int, 1<<n)
	for j := 1; j < len(all); j++ {
		x := bits.Len(uint(j)) - 1
		lo := j ^ (1 << x)
		all[j] = all[lo] + price + int(c[x][x])
		for y := range x {
			if v := int(c[y][x]); lo&(1<<y) != 0 && v > 0 && v <= 256 {
				all[j] = min(all[j], all[lo^(1<<y)]+price+v)
			}
		}
	}
	mask := len(all) - 1
	if out.Count*price+out.Entries != all[mask] {
		t.Fatal(n, price, out, all[mask])
	}
	for _, g := range out.Groups[:out.Count] {
		i := bits.TrailingZeros(uint(mask))
		if int(g.A) != i || int(g.B) < i || mask&(1<<g.B) == 0 {
			t.Fatal("partition", n, mask, g)
		}
		for j := i; j <= int(g.B); j++ {
			if mask&(1<<j) == 0 || c[i][j] == 0 || c[i][j] > 256 {
				continue
			}
			next := mask &^ (1<<i | 1<<j)
			if (all[next]+price+int(c[i][j]) == all[mask]) != (j == int(g.B)) {
				t.Fatal("tie break", n, g, j)
			}
		}
		mask &^= 1<<g.A | 1<<g.B
	}
	if mask != 0 {
		t.Fatal("missing vertex")
	}
}

func TestAllFiveVertexGraphs(t *testing.T) {
	for graph := range 1 << 10 {
		var c Costs
		bit := 1
		for i := range 5 {
			c[i][i] = uint16(i + 3)
			for j := i + 1; j < 5; j++ {
				if graph&bit != 0 {
					c[i][j] = uint16(10 + i*j)
				}
				bit <<= 1
			}
		}
		for _, p := range []int{0, 5, 16, MinGroups} {
			check(t, &c, 5, p)
		}
	}
}

func TestAgainstFullTables(t *testing.T) {
	rng := rand.New(rand.NewPCG(16, 2584))
	for n := 1; n <= 16; n++ {
		for j := range 5 {
			var c Costs
			for i := range n {
				c[i][i] = uint16(1 + rng.IntN(256))
				for k := i + 1; k < n; k++ {
					c[i][k] = uint16(1 + rng.IntN(265+40*j))
				}
			}
			for _, p := range []int{0, 64, 512, MinGroups} {
				check(t, &c, n, p)
			}
		}
	}
	var c Costs
	if _, ok := Solve(&c, 16, 0); ok {
		t.Fatal("missing diagonal")
	}
	for i := range 16 {
		for j := i; j < 16; j++ {
			c[i][j] = 256
		}
	}
	check(t, &c, 16, MinGroups)
	if testing.AllocsPerRun(5, func() { SolveRing(&c, 16, MinGroups) }) != 0 {
		t.Fatal("ring allocated")
	}
	if testing.AllocsPerRun(5, func() { Solve(&c, 16, MinGroups) }) != 0 {
		t.Fatal("allocated")
	}
	for _, x := range [][2]int{{0, 1}, {17, 1}, {16, -1}, {16, MinGroups + 1}} {
		if _, ok := Solve(&c, x[0], x[1]); ok {
			t.Fatal("invalid", x)
		}
	}
}
