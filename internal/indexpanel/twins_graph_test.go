//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe)

package indexpanel

import (
	"math/bits"
	"testing"
)

// One vertex represents 8 columns. Coinciding zeros realize pair savings.
// A positive multiplicity is an edge. Counts at a vertex sum to at most 16.
type twinGraph [16][16]byte

func (g *twinGraph) connect(i, j int, mult byte) {
	g[i][j], g[j][i] = mult, mult
}

func (g *twinGraph) uniform() []byte {
	const m = 257
	var zero [16][m]bool
	var used [16]int
	next := 1
	for i := range 16 {
		zero[i][0] = true
		for j := i + 1; j < 16; j++ {
			for range g[i][j] {
				zero[i][next], zero[j][next] = true, true
				used[i]++
				used[j]++
				next++
			}
		}
	}
	rows := make([]byte, 16*m)
	for i := range 16 {
		for z := used[i]; z < 16; z++ {
			zero[i][next] = true
			next++
		}
		v := byte(0)
		for x := range m {
			if !zero[i][x] {
				v++
				rows[16*x+i] = v
			}
		}
	}
	return rows
}

// Multiplication of coordinates in F16 with t^4=t+1.
func planeProduct(a, b int) (s int) {
	for b > 0 {
		if b&1 != 0 {
			s ^= a
		}
		b >>= 1
		a <<= 1
		if a >= 16 {
			a ^= 19
		}
	}
	return s
}

func (g *twinGraph) plane(clique uint16) []byte {
	// The labels include every unit bit. Changing names cannot change
	// cardinalities or create constant bit positions.
	labels := [17]byte{0, 1, 2, 4, 8, 16, 32, 64, 128, 3, 5, 6, 7, 9, 10, 11, 12}
	rows := make([]byte, 257*16)
	for a, row := range g {
		isolated := true
		for _, w := range row {
			isolated = isolated && w == 0
		}
		for x := range 16 {
			for y := range 16 {
				v := y ^ planeProduct(a, x^a)
				if v == 0 && clique>>a&1 == 0 {
					// On the zero line the other root is b=x+a.
					// Its only private point has x=0.
					if x == 0 && !isolated || x != 0 && g[a][x^a] == 0 {
						v = 16
					}
				}
				rows[16*(16*x+y)+a] = labels[v]
			}
		}
	}
	// Row 256 is still zero in every column.
	return rows
}

func (g *twinGraph) check(t *testing.T, rows []byte, common int, clique uint16) {
	t.Helper()
	var seen twinSet
	for i := range 16 {
		want := common - int(clique>>i&1)
		if q := seen.fill(rows, i, i); q != want {
			t.Fatal("singleton", i, q, want)
		}
		var histogram [256]int
		for x := range 257 {
			histogram[rows[16*x+i]]++
		}
		if histogram[0] == 0 {
			t.Fatal("missing zero")
		}
		for b := range 8 {
			if histogram[1<<b] == 0 {
				t.Fatal("unused column")
			}
		}
		if common == 241 {
			if histogram[0] != 17 {
				t.Fatal("zeros")
			}
			for _, n := range histogram[1:241] {
				if n != 1 {
					t.Fatal("degree")
				}
			}
		}
		for j := i + 1; j < 16; j++ {
			if q := seen.fill(rows, i, j); q != 257-int(g[i][j]) {
				t.Fatal("pair", i, j, q, g[i][j])
			}
		}
	}
}

// Test all labelled five-vertex graphs as induced subgraphs, both with
// isolated padding and with 11 universal vertices.
func TestTwinGraphRealization(t *testing.T) {
	for mask := range 1 << 10 {
		var g twinGraph
		b := 0
		for j := 1; j < 5; j++ {
			for i := range j {
				g.connect(i, j, byte(mask>>b&1))
				b++
			}
		}
		g.check(t, g.uniform(), 241, 0)
		g.check(t, g.plane(0), 17, 0)
		for j := 5; j < 16; j++ {
			for i := range j {
				g.connect(i, j, 1)
			}
		}
		g.check(t, g.uniform(), 241, 0)
		g.check(t, g.plane(0), 17, 0)
		const universal = 0xffe0
		g.check(t, g.plane(universal|1), 17, universal|1)
	}
}

func TestTwinGraphTrap(t *testing.T) {
	// Greedy takes the middle edge first in each four-vertex path.
	// It is also the unique cheapest edge in its connected component.
	var g twinGraph
	for i := 0; i < 16; i += 4 {
		g.connect(i, i+1, 2)
		g.connect(i, i+2, 1)
		g.connect(i+1, i+3, 1)
	}
	rows := g.uniform()
	g.check(t, rows, 241, 0)
	a := make([]int8, 8*len(rows))
	for i, v := range rows {
		for v != 0 {
			a[8*i+bits.TrailingZeros8(v)] = 1
			v &= v - 1
		}
	}
	for mode, want := range map[TwinMode]int{TwinGreedy: 12, TwinMatch: 8, TwinRent: 8, TwinBound: 16, TwinPair: 16} {
		p, err := PackTwins(a, 257, 128, mode)
		if err != nil || p.Groups() != want {
			t.Fatal(mode, want, err)
		}
		checkTwin(t, p, a)
	}
}
