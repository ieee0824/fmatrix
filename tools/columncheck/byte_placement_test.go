package main

import (
	"math/bits"
	"testing"
)

// A column i has digits 3*i,3*i+1,3*i+2. The middle digit is
// also used by its group's check column. The groups may be unequal.
type bytePlacement struct {
	groups []int
	blocks [][]int
}

func newPlacement(sizes []int) (p bytePlacement) {
	singles := []int{}
	spare := []int{}
	h, odd := 0, 0
	for _, g := range sizes {
		if g < 2 {
			panic("group size")
		}
		h += g
		odd += g % 2
	}
	// A group of three can consume one active byte instead of two.
	// This releases two outer pairs, to be placed in other odd groups.
	need := max(0, (h+odd)/2-(3*h+4)/5)
	var pairs [][2]int
	for j, g := range sizes {
		start := 3 * len(p.groups)
		for range g {
			p.groups = append(p.groups, j)
		}
		if g == 3 && need > 0 {
			p.blocks = append(p.blocks, []int{start, start + 1, start + 2, start + 4, start + 7})
			pairs = append(pairs, [2]int{start + 3, start + 5}, [2]int{start + 6, start + 8})
			need--
			continue
		}
		for i := 0; i < g/2; i++ {
			a := start + 3*i
			b := a + 3*(g/2)
			p.blocks = append(p.blocks, []int{a, a + 1, a + 2, b + 1, b + 2})
			singles = append(singles, b)
		}
		if g%2 == 1 {
			a := start + 3*(g-1)
			spare = append(spare, len(p.blocks))
			p.blocks = append(p.blocks, []int{a, a + 1, a + 2})
		}
	}
	if need != 0 || len(spare) < len(pairs) {
		panic("shortage of pairs")
	}
	for _, x := range pairs {
		j := spare[0]
		spare = spare[1:]
		p.blocks[j] = append(p.blocks[j], x[:]...)
	}
	for _, j := range spare {
		r := min(2, len(singles))
		p.blocks[j] = append(p.blocks[j], singles[:r]...)
		singles = singles[r:]
	}
	for len(singles) > 0 {
		r := min(5, len(singles))
		p.blocks = append(p.blocks, singles[:r:r])
		singles = singles[r:]
	}
	return
}

// Count incidences of actual digit positions with output forms,
// independently of the rank calculation and the construction.
func (p bytePlacement) check(t *testing.T, groups int) (adds, depth int) {
	h := len(p.groups)
	seen := make([]bool, 3*h)
	touched := make([]int, h+groups)
	last := make([]int, h+groups)
	for b, block := range p.blocks {
		if len(block) < 1 || len(block) > 5 {
			t.Fatal("byte length", block)
		}
		touch := func(i int) {
			if last[i] == b+1 {
				return
			}
			last[i] = b + 1
			touched[i]++
		}
		for _, d := range block {
			if seen[d] {
				t.Fatal("repeated digit", d)
			}
			seen[d] = true
			touch(d / 3)
			if d%3 == 1 {
				touch(h + p.groups[d/3])
			}
		}
	}
	for i, ok := range seen {
		if !ok {
			t.Fatal("missing digit", i)
		}
	}
	for _, n := range touched {
		if n == 0 {
			t.Fatal("untouched output")
		}
		adds += n - 1
		depth = max(depth, bits.Len(uint(n-1)))
	}
	return
}

func TestBytePlacementGroups(t *testing.T) {
	var count int
	var visit func(int, int, []int)
	visit = func(h, lo int, sizes []int) {
		if h > 0 {
			p := newPlacement(sizes)
			n, d := p.check(t, len(sizes))
			if len(p.blocks) != (3*h+4)/5 || n != h-len(sizes) {
				t.Fatal(sizes, n, d, len(p.blocks))
			}
			count++
		}
		// Enumerate multisets of group sizes rather than orders.
		for z := lo; h+z <= 32; z++ {
			visit(h+z, z, append(sizes, z))
		}
	}
	visit(0, 2, nil)
	t.Logf("nonempty multisets through 32 columns: %d", count)
	for j := 1; j <= 35; j++ {
		sizes := make([]int, j)
		for i := range sizes {
			sizes[i] = 8
		}
		p := newPlacement(sizes)
		n, d := p.check(t, j)
		if n != 7*j || d != 2 || len(p.blocks) != (24*j+4)/5 {
			t.Fatal("eight", j, n, d)
		}
	}
}

// Use a small integral matrix and unit outer coefficients. The rank of
// each five-column submatrix is independent of the nonzero coefficients.
// Eliminate without division. All entries stay in {-1,0,1} up to sign
// as each column is an edge with endpoints a primary and a check or
// touches just one primary.
func byteRank(mask uint, owner [5]int) (rank, bound, incidences int) {
	var a [7][5]int
	var primary, middle, outer, aligned, checks uint
	for j := 0; mask != 0; j++ {
		d := bits.TrailingZeros(mask)
		mask &= mask - 1
		i := d / 3
		primary |= 1 << i
		a[i][j] = 1
		if d%3 == 1 {
			a[5+owner[i]][j] = -1
			middle |= 1 << i
			checks |= 1 << owner[i]
		} else {
			outer |= 1 << i
		}
	}
	for u := middle & outer; u != 0; u &= u - 1 {
		aligned |= 1 << owner[bits.TrailingZeros(u)]
	}
	for j := 0; j < 5; j++ {
		pivot := rank
		for pivot < len(a) && a[pivot][j] == 0 {
			pivot++
		}
		if pivot == len(a) {
			continue
		}
		a[rank], a[pivot] = a[pivot], a[rank]
		for i := rank + 1; i < len(a); i++ {
			if a[i][j] == 0 {
				continue
			}
			s := a[i][j]
			for k := j; k < 5; k++ {
				a[i][k] = a[i][k]*a[rank][j] - s*a[rank][k]
			}
		}
		rank++
	}
	return rank, bits.OnesCount(primary) + bits.OnesCount(aligned), bits.OnesCount(primary) + bits.OnesCount(checks)
}

func TestBytePlacementRanks(t *testing.T) {
	const full = 1<<15 - 1
	for j, owner := range [][5]int{{0, 0, 0, 0, 0}, {0, 0, 0, 1, 1}} {
		var ranks, inc [full + 1]int
		for b := uint(1); b <= full; b++ {
			if bits.OnesCount(b) > 5 {
				continue
			}
			r, bound, k := byteRank(b, owner)
			if r != bound {
				t.Fatal("rank", b, r, bound)
			}
			ranks[b], inc[b] = r, k
		}
		// Partition the 15 positions into three unlabelled 5-trit bytes.
		// The first two bytes must contain the respective first free bit.
		count, minRank, minInc := 0, 99, 99
		for a := uint(1); a <= full; a += 2 {
			if bits.OnesCount(a) != 5 {
				continue
			}
			rest := full ^ a
			for b := rest; b != 0; b = (b - 1) & rest {
				if b&(rest&-rest) == 0 || bits.OnesCount(b) != 5 {
					continue
				}
				c := rest ^ b
				minRank = min(minRank, ranks[a]+ranks[b]+ranks[c])
				minInc = min(minInc, inc[a]+inc[b]+inc[c])
				count++
			}
		}
		if count != 126126 || minRank != 10 || minInc != 10 {
			t.Fatal(j, count, minRank, minInc)
		}
	}
}

// Place an eight-triple group so that each of its nine outputs
// depends on at most two bytes. "whole" is the total number of
// triples stored entirely in one byte across all groups.
func flatPlacement(groups, whole int) (p bytePlacement) {
	var pairs [][2]int
	var singles []int
	for j := range groups {
		a := 24 * j
		for range 8 {
			p.groups = append(p.groups, j)
		}
		if j < whole {
			p.blocks = append(p.blocks, []int{a, a + 1, a + 2, a + 4, a + 7}, []int{a + 10, a + 13, a + 16, a + 19, a + 22})
			for i := 1; i < 8; i++ {
				pairs = append(pairs, [2]int{a + 3*i, a + 3*i + 2})
			}
		} else {
			for _, u := range []int{a, a + 12} {
				p.blocks = append(p.blocks, []int{u, u + 1, u + 4, u + 7, u + 10})
				singles = append(singles, u+2)
				for i := 1; i < 4; i++ {
					pairs = append(pairs, [2]int{u + 3*i, u + 3*i + 2})
				}
			}
		}
	}
	for len(pairs) > 0 {
		block := []int{}
		for range min(2, len(pairs)) {
			block = append(block, pairs[0][:]...)
			pairs = pairs[1:]
		}
		for len(singles) > 0 && len(block) < 5 {
			block = append(block, singles[0])
			singles = singles[1:]
		}
		p.blocks = append(p.blocks, block)
	}
	if len(singles) > 0 {
		panic("missing slots")
	}
	return
}

// Exhaust the depth-one choices. A histogram stores byte capacities.
// While handling one check, keep the two bytes supplying that check
// distinct from the others. No restrictions on sharing across checks.
type flatSpace [6]uint8
type flatState struct {
	spare flatSpace
	x, y  uint8
}

func flatMinimum(groups, bytes int) int {
	var all flatSpace
	all[5] = uint8(bytes)
	board := map[flatSpace]int{all: 0}
	for range groups {
		work := map[flatState]int{}
		offer := func(m map[flatState]int, s flatState, n int) {
			if prev, ok := m[s]; !ok || prev > n {
				m[s] = n
			}
		}
		for w, cost := range board {
			for i := 3; i <= 5; i++ {
				if w[i] == 0 {
					continue
				}
				for j := i; j <= 5; j++ {
					if i+j < 8 || w[j] == 0 || i == j && w[i] < 2 {
						continue
					}
					v := w
					v[i]--
					v[j]--
					offer(work, flatState{v, uint8(i), uint8(j)}, cost+1)
				}
			}
		}
		for step := range 8 {
			next := map[flatState]int{}
			for s, cost := range work {
				for range 2 {
					// Place the middle trit with zero, one or two of
					// its outer partners. The remaining outer trits must
					// use a single other byte, possibly the second check byte.
					s.x, s.y = s.y, s.x
					for a := uint8(1); a <= 3 && a <= s.x; a++ {
						if int(s.x+s.y-a) < 7-step {
							continue
						}
						v := s
						v.x -= a
						left := 3 - a
						if left == 0 {
							offer(next, v, cost)
							continue
						}
						if left <= v.y {
							other := v
							other.y -= left
							offer(next, other, cost+1)
						}
						for i := left; i <= 5; i++ {
							if v.spare[i] == 0 {
								continue
							}
							u := v
							u.spare[i]--
							u.spare[i-left]++
							offer(next, u, cost+1)
						}
					}
				}
			}
			work = next
		}
		board = map[flatSpace]int{}
		for s, cost := range work {
			v := s.spare
			v[s.x]++
			v[s.y]++
			if prev, ok := board[v]; !ok || prev > cost {
				board[v] = cost
			}
		}
	}
	best := 0
	for _, n := range board {
		if best == 0 || n < best {
			best = n
		}
	}
	return best
}

func TestBytePlacementOneLayer(t *testing.T) {
	for j := 1; j <= 32; j++ {
		for extra := 0; extra <= (j+1)/2; extra++ {
			full := min(j, 2*extra)
			p := flatPlacement(j, full)
			n, d := p.check(t, j)
			if len(p.blocks) != 5*j+extra || n != 9*j-full || d != 1 {
				t.Fatal(j, extra, n, d)
			}
		}
	}
	for j := 1; j <= 6; j++ {
		for b := 5*j - 1; b <= 5*j+(j+1)/2; b++ {
			want := 0
			if b >= 5*j {
				want = 9*j - min(j, 2*(b-5*j))
			}
			if got := flatMinimum(j, b); got != want {
				t.Fatal("independent enumeration", j, b, got, want)
			}
		}
	}
}
