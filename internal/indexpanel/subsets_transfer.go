//go:build !armprobe

package indexpanel

import (
	"math"
	"math/bits"
)

// TransferOptions controls the local dictionaries and the fallback
// budget. NoMove keeps each column outside the pivot in exactly one
// part. UsedOnly compacts the tables after encoding the actual rows.
type TransferOptions struct {
	MaxRewrites      int
	NoMove, UsedOnly bool
}

type transferLayout struct {
	width, pivot, moving int
	blocks               [3][]int
}

func transferPattern(n int) transferLayout {
	var l transferLayout
	switch n {
	case 32:
		l.width, l.pivot, l.moving = 4, 11, 8
		l.blocks = [3][]int{
			{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10},
			{12, 13, 14, 15, 16, 17, 18, 19, 28, 29},
			{20, 21, 22, 23, 24, 25, 26, 27, 30, 31},
		}
	case 36:
		l.width, l.pivot, l.moving = 6, 11, 6
		l.blocks = [3][]int{
			{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10},
			{12, 13, 14, 15, 16, 17, 24, 25, 26, 27, 28, 29},
			{18, 19, 20, 21, 22, 23, 30, 31, 32, 33, 34, 35},
		}
	case 40:
		l.width, l.pivot, l.moving = 5, 29, -1
		l.blocks = [3][]int{
			{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12},
			{15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27},
			{30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 13, 14, 28},
		}
	}
	return l
}

type transferCodes struct {
	plain, extra []uint16
}

// A row with one exchanged column can exceed at most one group upper
// bound and miss at most one lower bound in a part. The same test may
// accept further masks; the recipes always name the original columns.
func (l transferLayout) build(i int, part *subsetPart, order []byte, bit *[256]uint64) transferCodes {
	type window struct{ selects, lo, hi int }
	var windows [8]window
	block := l.blocks[i]
	for j, col := range block {
		windows[col/l.width].selects |= 1 << j
		part.cols = append(part.cols, order[col])
		bit[order[col]] = 1 << ((16 * i) + j)
	}
	for j := range windows {
		w := &windows[j]
		t := bits.OnesCount(uint(w.selects))
		d := 2
		if l.width == 6 && j < 4 {
			d = 3
		}
		w.lo, w.hi = max(0, d+t-l.width), min(d, t)
	}
	n := 1 << len(block)
	class := make([]byte, n)
	for mask := range n {
		above, below := 0, 0
		for _, w := range windows {
			k := bits.OnesCount(uint(mask & w.selects))
			above += max(0, k-w.hi)
			below += max(0, w.lo-k)
		}
		if above+below == 0 {
			class[mask] = 2
		} else if above <= 1 && below <= 1 {
			class[mask] = 1
		}
	}
	take := l.moving >= 0 && i != 0
	if take {
		part.cols = append(part.cols, order[l.moving])
	}
	ids := transferCodes{plain: make([]uint16, n)}
	for mask, c := range class {
		if c == 0 {
			continue
		}
		// The moving point has its original local number in block 0.
		if c == 1 && i == 0 && l.moving >= 0 && mask&(1<<l.moving) != 0 && class[mask^(1<<l.moving)] != 0 {
			continue
		}
		part.recipes = append(part.recipes, halfRecipe(mask, len(part.cols)))
		ids.plain[mask] = uint16(len(part.recipes))
	}
	if take {
		ids.extra = make([]uint16, n)
		for mask, c := range class {
			if c != 2 {
				continue
			}
			part.recipes = append(part.recipes, halfRecipe(mask+n, len(part.cols)))
			ids.extra[mask] = uint16(len(part.recipes))
		}
	}
	return ids
}

func (l transferLayout) assign(table *[3]transferCodes, row uint64) ([3]uint16, bool) {
	a, b, c := uint16(row), uint16(row>>16), uint16(row>>32)
	i, j, k := table[0].plain[a], table[1].plain[b], table[2].plain[c]
	if i == 0 && l.moving >= 0 && a&(1<<l.moving) != 0 {
		i = table[0].plain[a^(1<<l.moving)]
		if x := table[1].extra[b]; x != 0 {
			j = x
		} else {
			k = table[2].extra[c]
		}
	}
	if i == 0 || j == 0 || k == 0 {
		return [3]uint16{}, false
	}
	return [3]uint16{i - 1, j - 1, k - 1}, true
}

// Reassign the row codes, discarding any recipes that no row reads.
func (p *SubsetTables) trim(ids [][3]uint16) {
	for j, part := range p.parts {
		mapping := make([]uint16, len(part.recipes))
		var recipes []uint16
		for i, row := range ids {
			x := row[j]
			if mapping[x] == 0 {
				recipes = append(recipes, part.recipes[x])
				mapping[x] = uint16(len(recipes))
			}
			ids[i][j] = mapping[x] - 1
		}
		p.parts[j].recipes = recipes
	}
}

// TryTransferSubsets infers group membership from sampled rows, then
// encodes all rows exactly or declines. An unsuccessful guess can
// affect the payload size or the fallback rate, never the product.
func TryTransferSubsets(cols []byte, m, k int, o TransferOptions) (*SubsetTables, bool) {
	if o.MaxRewrites < 0 || o.MaxRewrites > m || uint64(m) > math.MaxUint32 || projectionBytes(m, 40) < 0 {
		return nil, false
	}
	live, index, err := activeMap(cols, m, k, 16, 40)
	if err != nil {
		return nil, false
	}
	l := transferPattern(len(live))
	if l.width == 0 {
		return nil, false
	}
	a := projectionInput{cols: cols, m: m, k: k, d: 16}
	order, _ := detectSubsetGroups(a, live, &index)
	if order == nil {
		return nil, false
	}
	if o.NoMove {
		l.moving = -1
	}
	p := &SubsetTables{m: m, k: k, degree: 16, pivot: order[l.pivot]}
	var table [3]transferCodes
	var bit [256]uint64
	for j := range 3 {
		table[j] = l.build(j, &p.parts[j], order, &bit)
	}
	ids, ok := l.mapAll(a, p, &table, &bit, o.MaxRewrites)
	if !ok {
		return nil, false
	}
	if o.UsedOnly {
		p.trim(ids)
	}
	p.encode(ids)
	return p, true
}

func (l transferLayout) mapAll(a projectionInput, p *SubsetTables, table *[3]transferCodes, bit *[256]uint64, maxRewrites int) ([][3]uint16, bool) {
	m := p.m
	ids := make([][3]uint16, m)
	for i := range m {
		row := a.row(i)
		var x uint64
		for _, col := range row {
			x |= bit[col]
		}
		v, ok := l.assign(table, x)
		if !ok {
			if len(p.rows) >= maxRewrites {
				return nil, false
			}
			p.rows = append(p.rows, uint32(i))
			p.raw = append(p.raw, row...)
		}
		ids[i] = v
	}
	return ids, true
}

// TryGroupedSubsets uses the same detected ordering, pivot and cuts as
// a transfer template, but admits every observed mask. It has no
// exceptions and never moves a point between the three parts.
func TryGroupedSubsets(cols []byte, m, k int) (*SubsetTables, bool) {
	if m < 64 || uint64(m) > math.MaxUint32 || projectionBytes(m, 40) < 0 {
		return nil, false
	}
	live, index, err := activeMap(cols, m, k, 16, 40)
	if err != nil {
		return nil, false
	}
	l := transferPattern(len(live))
	if l.width == 0 {
		return nil, false
	}
	order, _ := detectSubsetGroups(projectionInput{cols: cols, m: m, k: k, d: 16}, live, &index)
	if order == nil {
		return nil, false
	}
	p := &SubsetTables{m: m, k: k, degree: 16, pivot: order[l.pivot]}
	for j, block := range l.blocks {
		for _, x := range block {
			p.parts[j].cols = append(p.parts[j].cols, order[x])
		}
	}
	p.observe(cols)
	return p, true
}
