//go:build armprobe || chainbench

package blockdot

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

type latticeCase struct {
	ptr, ids []int
	groups   int
}

func (a latticeCase) pick(l, mode int, thin bool) ([]int, int64) {
	if mode == 0 {
		if thin {
			return cutLattice(a.ptr, a.ids, a.groups, l)
		}
		return cutSearch(a.ptr, a.ids, a.groups, l)
	}
	p := shareStorage()
	if mode == 2 {
		p = shareAccess()
	}
	if thin {
		return shareLattice(a.ptr, a.ids, a.groups, l, p)
	}
	return sharePlan(a.ptr, a.ids, a.groups, l, p)
}

// Check the mathematical boundary even when adjacent lists are
// permutations, which the planner may keep as an extra candidate.
func (a latticeCase) boundary(x int) bool {
	if x == 0 || x == len(a.ptr)-1 {
		return true
	}
	left := a.ids[a.ptr[x-1]:a.ptr[x]]
	right := a.ids[a.ptr[x]:a.ptr[x+1]]
	if len(left) != len(right) {
		return true
	}
	for _, v := range left {
		if !slices.Contains(right, v) {
			return true
		}
	}
	return false
}

func (a latticeCase) check(t *testing.T, limit, mode int) ([]int, int64) {
	got, cost := a.pick(limit, mode, true)
	want, ref := a.pick(limit, mode, false)
	if cost != ref || !slices.Equal(got, want) {
		t.Fatal("different partition", len(a.ptr)-1, a.groups, limit, mode, cost, ref, got, want)
	}
	// A stronger condition than matching residues. Every maximal chain
	// joined by full-width blocks must include a real boundary.
	anchored, last := true, 0
	for _, x := range got {
		if x-last != limit {
			if !anchored {
				t.Fatal("unanchored chain", got, last, limit)
			}
			anchored = false
		}
		anchored = anchored || a.boundary(x)
		last = x
	}
	return got, cost
}

func latticeFromMasks(rows []uint16, k int) latticeCase {
	a := latticeCase{ptr: make([]int, k+1), groups: len(rows)}
	for j := range k {
		for i, row := range rows {
			if row>>j&1 != 0 {
				a.ids = append(a.ids, i)
			}
		}
		a.ptr[j+1] = len(a.ids)
	}
	return a
}

// Independent direct cost from exact bit masks. All three columns of
// the answer use actual record counts, not the marginal class updates.
func latticeScore(rows []uint16, i, j int) [3]int64 {
	var masks [12]uint16
	var counts [12]int64
	n := 0
	for _, row := range rows {
		v := (row >> i) & ((1 << (j - i)) - 1)
		if v == 0 {
			continue
		}
		id := slices.Index(masks[:n], v)
		if id < 0 {
			id = n
			masks[id] = v
			n++
		}
		counts[id]++
	}
	var sum [3]int64
	for id, f := range counts[:n] {
		t := int64(bits.OnesCount16(masks[id]))
		sum[0] += f + t + 5
		sum[1] += min(f*t, f+t+5)
		sum[2] += min(3*f*t, 5*f+3*t+5)
	}
	return sum
}

type latticeCoverage struct {
	inputs, partitions, checks int
	one, dense, sparse         int
}

func (c *latticeCoverage) verify(t *testing.T, rows []uint16, k int) {
	var cost [9][9][3]int64
	for i := range k {
		for j := i + 1; j <= k; j++ {
			cost[i][j] = latticeScore(rows, i, j)
		}
	}
	var best [9][3]struct {
		v            int64
		pieces, mask int
	}
	for mask := 0; mask < 1<<(k-1); mask++ {
		var sum [3]int64
		last, longest := 0, 0
		for j := 1; j <= k; j++ {
			if j < k && mask>>(j-1)&1 == 0 {
				continue
			}
			for m, x := range cost[last][j] {
				sum[m] += x
			}
			longest = max(longest, j-last)
			last = j
		}
		pieces := 1 + bits.OnesCount(uint(mask))
		for l := longest; l <= k; l++ {
			for m, x := range sum {
				b := &best[l][m]
				// Numeric mask order prefers the longer last block
				// at the rightmost differing boundary.
				if b.pieces == 0 || x < b.v || x == b.v && pieces < b.pieces {
					b.v, b.pieces, b.mask = x, pieces, mask
				}
			}
		}
		c.partitions++
	}
	a := latticeFromMasks(rows, k)
	for l := 1; l <= k; l++ {
		var g cutLatticeGrid
		g.prepare(a.ptr, a.ids, l)
		switch {
		case g.n == 1:
			c.one++
		case g.n == l:
			c.dense++
		default:
			c.sparse++
		}
		for mode := range 3 {
			ends, n := a.check(t, l, mode)
			b := best[l][mode]
			mask := 0
			for _, x := range ends[:len(ends)-1] {
				mask |= 1 << (x - 1)
			}
			if n != b.v || len(ends) != b.pieces || mask != b.mask {
				t.Fatal("oracle", rows, k, l, mode, b, n, ends)
			}
			c.checks++
		}
	}
	c.inputs++
}

func TestCutLatticeExhaustive(t *testing.T) {
	var c latticeCoverage
	for m := 1; m <= 3; m++ {
		for k := 1; k <= 5; k++ {
			for data := 0; data < 1<<(m*k); data++ {
				var rows [12]uint16
				for i := range rows[:4*m] {
					rows[i] = uint16((data >> ((i % m) * k)) & ((1 << k) - 1))
				}
				c.verify(t, rows[:m], k)
				c.verify(t, rows[:4*m], k)
			}
		}
	}
	for a := 0; a < 256; a++ {
		for b := a; b < 256; b++ {
			c.verify(t, []uint16{uint16(a), uint16(b)}, 8)
		}
	}
	t.Logf("%+v", c)
	if c.inputs != 110644 || c.partitions != 5367980 || c.checks != 1920660 ||
		c.one != 111073 || c.dense != 387497 || c.sparse != 141650 {
		t.Fatal(c)
	}
}

func TestCutLatticeTwoDirections(t *testing.T) {
	// Only boundaries 0,4,5. The optimal interior cut 3 is forced
	// by the left boundary, not by any boundary to its right.
	for _, left := range []bool{true, false} {
		first, cut := uint16(15), 3
		if !left {
			first, cut = 30, 2
		}
		a := latticeFromMasks([]uint16{first, 31, 31, 31, 31}, 5)
		for mode, price := range []int64{31, 22, 66} {
			ends, n := a.check(t, 3, mode)
			if n != price || !slices.Equal(ends, []int{cut, 5}) {
				t.Fatal(left, mode, ends, n)
			}
		}
	}
}

func TestCutLatticeLong(t *testing.T) {
	for _, shape := range [][3]int{{65536, 256, 4}, {4096, 256, 1}, {513, 256, 255}} {
		k, limit, h := shape[0], shape[1], shape[2]
		a := latticeCase{ptr: make([]int, k+1), groups: 6}
		for j := range k {
			switch h {
			case 4:
				if j < 3 || j >= 65531 {
					a.ids = append(a.ids, 0, 2, 4, 5)
				}
				if j >= 128 && j < 259 {
					a.ids = append(a.ids, 1, 3)
				}
			case 1:
				a.ids = append(a.ids, 5, 3)
			case 255:
				a.ids = append(a.ids, 4)
				if j%2 == 0 || j%256 == 255 {
					a.ids = append(a.ids, 0, 2)
				}
			}
			a.ptr[j+1] = len(a.ids)
		}
		var grid cutLatticeGrid
		grid.prepare(a.ptr, a.ids, limit)
		if grid.n != h {
			t.Fatal("residue count", h, grid.n)
		}
		t.Log(k, limit, h, grid.last)
		ptr0, ids0 := slices.Clone(a.ptr), slices.Clone(a.ids)
		for mode := range 3 {
			a.check(t, limit, mode)
		}
		if !slices.Equal(ptr0, a.ptr) || !slices.Equal(ids0, a.ids) {
			t.Fatal("input changed")
		}
	}
}

func TestCutLatticeRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(31982, 465))
	for trial := range 256 {
		k := 2 + rng.IntN(640)
		limit := 1 + rng.IntN(256)
		a := latticeCase{ptr: make([]int, k+1), groups: 1 + rng.IntN(24)}
		var column []int
		for j := range k {
			if j == 0 || rng.IntN(32) == 0 {
				column = column[:0]
				for i := range a.groups {
					if rng.IntN(3) != 0 {
						column = append(column, i)
					}
				}
			}
			if trial%8 == 0 && rng.IntN(2) == 0 {
				slices.Reverse(column)
			}
			a.ids = append(a.ids, column...)
			a.ptr[j+1] = len(a.ids)
		}
		for mode := range 3 {
			a.check(t, limit, mode)
		}
	}
}

func TestCutLatticeSpace(t *testing.T) {
	for _, h := range []int{1, 4, 64} {
		a := latticeCase{ptr: make([]int, 4097), groups: 256}
		for j := range len(a.ptr) - 1 {
			if h == 1 {
				a.ids = append(a.ids, 9)
			} else if j%64 < h && j%2 == 0 {
				a.ids = append(a.ids, 0, 1, 2, 3, 4, 5, 6, 7)
			}
			a.ptr[j+1] = len(a.ids)
		}
		var g cutLatticeGrid
		g.prepare(a.ptr, a.ids, 64)
		if g.n != h {
			t.Fatal(h, g.n)
		}
		for mode := range 3 {
			n := testing.AllocsPerRun(3, func() { a.pick(64, mode, true) })
			if n > 4 || h == 1 && n > 1 {
				t.Fatal("allocations", mode, h, n)
			}
		}
	}
}
