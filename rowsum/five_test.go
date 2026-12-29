//go:build exhaustive

package rowsum

import (
	"math/bits"
	"testing"
)

// Different oracle from small(): enumerate all 2^26 libraries of
// two-or-more-input gates. A library suffices to build itself iff every
// member has a disjoint split using only the library and singletons.
// The subset size gives a valid build order. Minimize over all supersets
// of a requested family with a Boolean lattice transform (64 MiB).
type family5 struct {
	bit  [32]uint32
	mask []int
	cost []uint8
}

func libraries() family5 {
	var o family5
	for i := 1; i < 32; i++ {
		if i&(i-1) == 0 {
			continue
		}
		o.bit[i] = 1 << len(o.mask)
		o.mask = append(o.mask, i)
	}
	var ways [26][]uint32
	high := uint32(0)
	for i, v := range o.mask {
		if bits.OnesCount(uint(v)) == 2 {
			continue
		}
		high |= 1 << i
		for a := (v - 1) & v; a != 0; a = (a - 1) & v {
			b := v ^ a
			if a < b {
				break
			}
			ways[i] = append(ways[i], o.bit[a]|o.bit[b])
		}
	}
	o.cost = make([]uint8, 1<<26)
	for j := range o.cost {
		set := uint32(j)
		value := uint8(bits.OnesCount32(set))
		for rem := set & high; rem != 0; rem &= rem - 1 {
			ok := false
			for _, need := range ways[bits.TrailingZeros32(rem)] {
				if need&^set == 0 {
					ok = true
					break
				}
			}
			if !ok {
				value = 255
				break
			}
		}
		o.cost[j] = value
	}
	for step := 1; step < len(o.cost); step *= 2 {
		for j := 0; j < len(o.cost); j += 2 * step {
			lo, hi := o.cost[j:j+step], o.cost[j+step:j+2*step]
			for i, x := range hi {
				lo[i] = min(lo[i], x)
			}
		}
	}
	return o
}

// Tabulate relabeling by each permutation of the five atom labels.
// Split the 26 bits into two chunks only to limit table size.
type perm5 [2][1 << 13]uint32

func (o *family5) perms() []*perm5 {
	var all []*perm5
	var walk func(int)
	order := []int{0, 1, 2, 3, 4}
	walk = func(x int) {
		if x < 5 {
			for y := x; y < 5; y++ {
				order[x], order[y] = order[y], order[x]
				walk(x + 1)
				order[x], order[y] = order[y], order[x]
			}
			return
		}
		p := new(perm5)
		for h := range 2 {
			for i := 1; i < 1<<13; i++ {
				mask := o.mask[13*h+bits.TrailingZeros(uint(i))]
				z := 0
				for r := mask; r != 0; r &= r - 1 {
					z |= 1 << order[bits.TrailingZeros(uint(r))]
				}
				p[h][i] = p[h][i&(i-1)] | o.bit[z]
			}
		}
		all = append(all, p)
	}
	walk(0)
	return all
}

func TestFiveAllFamilies(t *testing.T) {
	o := libraries()
	perm := o.perms()
	if len(perm) != 120 {
		t.Fatal(len(perm))
	}
	t.Log("independent gate library table ready")
	checkSortedFive(t, &o)
	var projected, rankTight int
	classes, total, split := 0, 0, 0
	var hist, weighted [27]int
	for j, d := range o.cost {
		hist[d]++
		x := uint32(j)
		lo, hi := x&8191, x>>13
		same := 0
		for _, p := range perm {
			y := p[0][lo] | p[1][hi]
			if y < x {
				same = 0
				break
			}
			if y == x {
				same++
			}
		}
		if same == 0 {
			continue
		}
		classes++
		total += 120 / same
		weighted[d] += 120 / same
		var rows []int
		for v := x; v != 0; v &= v - 1 {
			rows = append(rows, o.mask[bits.TrailingZeros32(v)])
		}
		f, changed := testCells5(t, &o, rows, int(d))
		if changed {
			projected += 120 / same
		}
		if f == 0 {
			rankTight += 120 / same
		}
		a := fromMasks(rows, 5)
		budget := int64(1 << 20)
		var s Stats
		c := solve(a, &budget, &s)
		if s.Parts > 1 {
			split++
		}
		checkCircuit(t, c, 5, rows, int(d))
		if c.lower != int(d) || len(c.sums) != int(d) {
			t.Fatal("family", j, rows, d, c)
		}
		if classes%100000 == 0 {
			t.Log("certified classes", classes)
		}
	}
	t.Log("families", total, "classes", classes, "split", split, "optimal additions", hist)
	t.Log("projected to strictly fewer cells", projected, "gap zero", rankTight)
	if hist != weighted || classes != 612032 || total != 1<<26 {
		t.Fatal(hist, weighted, classes, total)
	}
}
