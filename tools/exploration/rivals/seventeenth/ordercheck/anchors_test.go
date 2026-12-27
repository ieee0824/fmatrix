package main

import (
	"bytes"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

// A table consists of adjacent difference symbols, so len(table)+1 is
// its capacity. An anchor spans [start,end) in row addresses.
type idealAnchor struct {
	cell, start, end int
}

type anchorStats struct {
	tables, links, reversed, overlap, inside, outside, paid, shared int
}

// Mark arbitrary complete copies, without forcing their physical order
// to be sorted by the smaller coordinate of the cell.
func pickAnchors(cells []idealCell, rev [][]byte, table []byte, r *rand.Rand) ([]idealAnchor, uint, int) {
	var all []idealAnchor
	var complete, covered uint
	width := 1
	for k, v := range cells {
		p := bytes.Index(table, v.word)
		q := bytes.Index(table, rev[k])
		if p < 0 && q < 0 {
			continue
		}
		pat := v.word
		if p < 0 || (q >= 0 && r.IntN(2) == 0) {
			p, pat = q, rev[k]
		}
		if r.IntN(2) != 0 {
			p = bytes.LastIndex(table, pat)
		}
		complete |= 1 << k
		covered |= v.below
		width += v.price
		all = append(all, idealAnchor{k, p, p + len(pat) + 1})
	}
	if covered&^complete != 0 {
		panic("a child word is missing")
	}
	all = slices.DeleteFunc(all, func(a idealAnchor) bool { return covered>>a.cell&1 != 0 })
	slices.SortFunc(all, func(x, y idealAnchor) int { return x.start - y.start })
	return all, complete, width
}

// Greedy matching of interval choices to distinct staircase cuts.
// Choose the earliest available cut for the pair ending soonest.
func anchorAssignment(t *testing.T, cells []idealCell, a []idealAnchor) ([]int, []idealAnchor) {
	if len(a) < 2 {
		return nil, nil
	}
	sorted := slices.Clone(a)
	slices.SortFunc(sorted, func(x, y idealAnchor) int { return cells[x.cell].i - cells[y.cell].i })
	rank := make([]int, len(cells))
	for j, m := range sorted {
		rank[m.cell] = j
	}
	type span struct{ pos, l, r int }
	var demands []span
	for i := 1; i < len(a); i++ {
		x, y := rank[a[i-1].cell], rank[a[i].cell]
		demands = append(demands, span{i - 1, min(x, y), max(x, y)})
	}
	slices.SortFunc(demands, func(x, y span) int { return x.r - y.r })
	ans := make([]int, len(demands))
	used := make([]bool, len(demands))
	for _, d := range demands {
		x := d.l
		for x < d.r && used[x] {
			x++
		}
		if x >= d.r {
			t.Fatal("interval matching", demands)
		}
		ans[d.pos], used[x] = x, true
	}
	return ans, sorted
}

// For one side of a physical separator at p, find the longest possible
// adjacent piece of a frontier block. The two directions are sampled
// independently. A one-row piece consumes an address even in a table
// whose other symbols do not match.
func anchorArm(cells []idealCell, table []byte, complete uint, p, side int) int {
	v := cells[table[p]]
	mid := 0
	if k := v.children[0]; k >= 0 {
		mid = len(cells[k].word)
	}
	best := 1
	for _, step := range []int{-1, 1} {
		i, j := p+side, mid+step
		n := 1
		for 0 <= i && i < len(table) && 0 <= j && j < len(v.word) && table[i] == v.word[j] && complete>>table[i]&1 != 0 {
			n++
			i += side
			j += step
		}
		best = max(best, n)
	}
	return best
}

func checkAnchorTable(t *testing.T, cells []idealCell, rev [][]byte, table []byte, rng *rand.Rand, stats *anchorStats) {
	a, full, width := pickAnchors(cells, rev, table, rng)
	stats.tables++
	if len(a) == 0 {
		a = []idealAnchor{{-1, 0, 1}}
	}
	at, sorted := anchorAssignment(t, cells, a)
	dir := make([]int, len(table))
	price := make([]int, len(table))
	choose := func(p, s int) {
		if dir[p] != 0 || price[p] != 0 {
			t.Fatal("duplicate boundary", p)
		}
		dir[p] = s
		price[p] = anchorArm(cells, table, full, p, s)
	}
	bound := width
	for p, d := range table {
		if full>>d&1 != 0 {
			continue
		}
		if p < a[0].start {
			choose(p, -1)
		} else if p >= a[len(a)-1].end-1 {
			choose(p, 1)
		}
		bound += price[p]
	}
	for j, k := range at {
		stats.links++
		i, b := cells[sorted[k].cell].i, cells[sorted[k+1].cell].j
		h := coverChoose(i+b, i)
		x, y := a[j], a[j+1]
		if x.start >= y.start || x.end >= y.end {
			t.Fatal("nested maxima")
		}
		var gaps []int
		for p := x.end - 1; p < y.start; p++ {
			if full>>table[p]&1 == 0 {
				gaps = append(gaps, p)
			}
		}
		direction := 1
		if cells[x.cell].i > i {
			direction = -1
			slices.Reverse(gaps)
			stats.reversed++
		}
		if x.end > y.start {
			stats.overlap++
		}
		paid, split := -1, len(gaps)
		for l, p := range gaps {
			marker := cells[table[p]]
			if marker.i > i+1 && marker.j > b+1 {
				paid = l
				break
			}
			if marker.i == i+1 && marker.j == b+1 && paid < 0 {
				paid = l
			}
			if marker.i > i+1 {
				split = min(split, l)
			}
		}
		if paid >= 0 {
			split = paid
			stats.paid++
		} else if len(gaps) != 0 {
			if split > 0 && split < len(gaps) {
				stats.inside++
			} else {
				stats.outside++
			}
		}
		sum := 0
		for l, p := range gaps {
			switch {
			case l == paid:
				price[p] = h
			case l < split:
				choose(p, direction)
			default:
				choose(p, -direction)
			}
			sum += price[p]
		}
		if sum > y.start-x.end+h {
			t.Fatal("gap budget", x, y, sum, h, table)
		}
		bound += sum
	}
	if bound > len(table)+1 {
		t.Fatal("total budget", bound, len(table)+1)
	}
	left := -1
	for p, d := range table {
		if full>>d&1 != 0 {
			continue
		}
		if price[p] == 0 {
			t.Fatal("uncovered gap", p)
		}
		if left >= 0 && dir[left] > 0 && dir[p] < 0 {
			x, y := table[left], d
			if price[p]+price[left] > p-left {
				stats.shared++
			}
			comparable := x == y || cells[x].below>>y&1 != 0 || cells[y].below>>x&1 != 0
			if comparable && min(price[left], price[p]) >= p-left {
				t.Fatal("uncut block can receive both marks", left, p)
			}
		}
		left = p
	}
}

func TestAnchorBudgets(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261227, 209))
	cells := idealCells(t, 7)
	rev := make([][]byte, len(cells))
	for k, c := range cells {
		rev[k] = slices.Clone(c.word)
		slices.Reverse(rev[k])
	}
	var stats anchorStats
	trials := 256
	if os.Getenv("FMATRIX_ORDER") == "full" {
		trials = 12000
	}
	for range trials {
		var word []byte
		for j := rng.IntN(6) + 2; j > 0; j-- {
			if len(word) != 0 {
				for l := rng.IntN(4) + 1; l > 0; l-- {
					word = append(word, byte(rng.IntN(len(cells))))
				}
			}
			k := rng.IntN(len(cells))
			part := cells[k].word
			if rng.IntN(2) == 0 {
				part = rev[k]
			}
			if rng.IntN(3) == 0 {
				part = part[rng.IntN(len(part)):]
			}
			if rng.IntN(3) == 0 {
				part = part[:1+rng.IntN(len(part))]
			}
			if len(word) != 0 && rng.IntN(3) == 0 {
				for n := min(len(word), len(part)); n > 0; n-- {
					if bytes.Equal(word[len(word)-n:], part[:n]) {
						part = part[n:]
						break
					}
				}
			}
			word = append(word, part...)
		}
		checkAnchorTable(t, cells, rev, word, rng, &stats)
	}
	t.Logf("%+v", stats)
	if min(stats.links, stats.paid, stats.reversed, stats.outside) == 0 ||
		trials > 256 && min(stats.overlap, stats.inside, stats.shared) == 0 {
		t.Fatal("case coverage")
	}
}
