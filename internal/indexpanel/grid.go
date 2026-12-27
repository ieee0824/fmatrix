//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe)

package indexpanel

import "math/bits"

// These controls know the two constructions in MIXED_LINEAR_SPLIT.
// The generic PackPeel does not receive their labels or factorization.
type gridLegend struct {
	parity      bool
	left, right [256]peelMask
	inverse     [256]byte
	groups      [4]peelMask
}

var gridShort = [...]byte{1, 2, 4, 8, 16, 32, 64, 15, 51, 85}
var gridGeneral = [...]byte{133, 161, 235, 249, 173, 13, 199, 152, 228, 227, 77, 101, 1, 104, 23, 118, 148, 41, 70, 160, 8, 53, 139, 154, 128, 90, 224, 47, 223, 155}
var gridParity = [...]byte{66, 2, 130, 6, 26, 35, 89, 182, 42, 59, 202, 61, 9, 36, 62, 254, 191, 255, 53, 155, 136, 232, 138, 153, 231, 100, 4, 32, 217, 195, 119, 209, 123, 106, 34, 167, 229, 221, 84, 133, 21, 3, 92, 52, 76, 243, 154, 112, 170, 247, 131, 96, 121, 145, 249, 205, 143, 124, 194}

// Pure marker columns and the twenty mixed columns.
var gridPairs = [...][2]int{
	{1, 2}, {2, 3}, {3, 4}, {4, 5}, {5, 6}, {6, 7}, {7, 8}, {8, 9}, {9, 10},
	{10, 11}, {11, 12}, {12, 13}, {13, 14}, {14, 15}, {15, 16}, {16, 17}, {17, 1},
	{1, 3}, {2, 4}, {3, 5}, {4, 6}, {5, 7}, {6, 8}, {7, 9},
}
var gridMixed = [...][2]int{
	{1, 1}, {2, 2}, {3, 3}, {4, 4}, {9, 12}, {9, 13}, {10, 14}, {10, 15}, {11, 16}, {11, 17},
	{5, 5}, {6, 6}, {7, 7}, {8, 8}, {12, 9}, {13, 9}, {14, 10}, {15, 10}, {16, 11}, {17, 11},
}

func gridBits(dst *peelMask, t, offset int, labels []byte) {
	for j, c := range labels {
		if bits.OnesCount8(byte(t)&c)&1 != 0 {
			dst.set(offset + j)
		}
	}
}

func makeGrid(g *gridLegend, parity bool) {
	*g = gridLegend{parity: parity}
	if parity {
		for j := range 10 {
			g.groups[0].set(j)
		}
		for j, r := range gridParity {
			g.groups[1].set(10 + j)
			g.groups[2+int(r&1)].set(69 + j)
		}
		for t := range 256 {
			x, y := &g.left[t], &g.right[t]
			gridBits(x, t, 0, gridShort[:])
			if t >= 128 {
				for j := range 59 {
					x.set(69 + j)
				}
			}
			gridBits(y, t, 10, gridParity[:])
			gridBits(y, t, 69, gridParity[:])
			g.inverse[byte(y[0]>>10)] = byte(t)
		}
		return
	}
	for j := range 54 {
		g.groups[0].set(j)
		g.groups[1].set(j + 54)
	}
	for j := range 20 {
		g.groups[2+j/10].set(108 + j)
	}
	for t := range 256 {
		x, y := &g.left[t], &g.right[t]
		gridBits(x, t, 0, gridGeneral[:])
		gridBits(y, t, 54, gridGeneral[:])
		for j, v := range gridPairs {
			if t == v[0] || t == v[1] {
				x.set(30 + j)
				y.set(84 + j)
			}
		}
		for j, e := range gridMixed {
			if t == e[0] {
				x.set(108 + j)
			}
			if t == e[1] {
				y.set(108 + j)
			}
		}
		g.inverse[byte(x[0])] = byte(t)
	}
}

// In both examples the first eight pure parity coordinates of a
// full-rank axis identify its key. Every remaining bit is verified.
// In the parity example the high left bit is mixed[0] XOR pureY[0].
func (g *gridLegend) parse(rows []peelMask, codes []byte) bool {
	for i, r := range rows {
		a, b := g.inverse[byte(r[0])], g.inverse[byte(r[1]>>22)]
		if g.parity {
			a = byte(r[0]&127) | byte((r.bit(69)^r.bit(10))<<7)
			b = g.inverse[byte(r[0]>>10)]
		}
		x, y := &g.left[a], &g.right[b]
		for j := range r {
			if x[j]&y[j] != 0 || x[j]|y[j] != r[j] {
				return false
			}
		}
		codes[2*i], codes[2*i+1] = a, b
	}
	return true
}

func readGrid(a []int8, m int) (*gridLegend, []peelMask, []byte, error) {
	rows, _, err := peelRows(a, m, 128)
	if err != nil {
		return nil, nil, nil, err
	}
	codes := make([]byte, m*2)
	g := new(gridLegend)
	makeGrid(g, false)
	if !g.parse(rows, codes) {
		makeGrid(g, true)
		if !g.parse(rows, codes) {
			return nil, nil, nil, ErrShape
		}
	}
	return g, rows, codes, nil
}

// The supplied four-table grouping of the original columns.
// Hash matches are checked on the whole mask before reusing a code.
func gridRaw(rows []peelMask, mask peelMask) (peelTable, bool) {
	var slots [512]uint16
	p := peelTable{make([]peelMask, 0, 256), make([]byte, len(rows))}
	for i, v := range rows {
		var h uint32
		for j := range v {
			v[j] &= mask[j]
			h = (h ^ v[j]) * 0x9e3779b1
		}
		h >>= 23
		for {
			d := int(slots[h]) - 1
			if d < 0 {
				d = len(p.terms)
				if d == 256 {
					return peelTable{}, false
				}
				p.terms = append(p.terms, v)
				slots[h] = uint16(len(p.terms))
			} else if p.terms[d] != v {
				h = (h + 1) & 511
				continue
			}
			p.code[i] = byte(d)
			break
		}
	}
	return p, true
}

// PackGrid is a control with known structure. The same ordinary table
// maker and row scan evaluate both the raw and two-factor variants.
func PackGrid(a []int8, m int, raw bool) (*BitCutPlan, error) {
	g, rows, codes, err := readGrid(a, m)
	if err != nil {
		return nil, err
	}
	if raw {
		var table [4]peelTable
		for j, mask := range g.groups {
			p, ok := gridRaw(rows, mask)
			if !ok {
				return nil, ErrShape
			}
			table[j] = p
		}
		return emitPeel(table[:], m, 128)
	}
	ids := make([]byte, 2*m)
	for i := range m {
		ids[i], ids[m+i] = codes[2*i], codes[2*i+1]
	}
	return emitPeel([]peelTable{{g.left[:], ids[:m]}, {g.right[:], ids[m:]}}, m, 128)
}
