//go:build !armprobe || paintprobe

package indexpanel

import (
	"math"
	"math/bits"
	"slices"
	"testing"
)

func makePaintRows(k int, rows ...[]int) []int8 {
	a := make([]int8, len(rows)*k)
	for i, row := range rows {
		for _, j := range row {
			a[i*k+j] = 1
		}
	}
	return a
}

// All 64-by-56 pairs, with an additional row for each inclusion.
func makePaintExample() []int8 {
	var left, right []int
	for mask := range 256 {
		switch bits.OnesCount(uint(mask)) {
		case 3:
			right = append(right, mask)
		case 4:
			switch mask {
			case 0x33, 0xc3, 0x3c, 0xcc, 0x55, 0xaa:
				continue
			}
			left = append(left, mask)
		}
	}
	a := make([]int8, 0, 3840*128)
	for i, x := range left {
		for j, y := range right {
			var row [128]int8
			row[i], row[64+j] = 1, 1
			a = append(a, row[:]...)
			if x&y == y {
				row[120+bits.TrailingZeros(uint(x^y))] = 1
				a = append(a, row[:]...)
			}
		}
	}
	return a
}

// Reconstruct the complete coefficient of every input column at each
// address. This oracle never runs the multiplication kernel and decodes
// compact selectors one bit at a time, including an unpaired last row.
func checkPaintCoefficients(t *testing.T, p *PaintPlan, a []int8) {
	t.Helper()
	n := p.left + p.right
	if len(a) != p.Rows()*p.k || len(p.tree)%3 != 0 || p.Slots() > 253 {
		t.Fatal("shape", p.Rows(), p.k, len(p.tree), p.Slots())
	}
	coeff := make([][128]int16, p.Slots())
	used := make([]bool, p.Slots())
	for i := range n {
		coeff[i][i], used[i] = 1, true
	}
	var corrected [128]bool
	nextL, nextR := n, n+p.active
	for j := 0; j < len(p.tree); j += 3 {
		v, parent, color := int(p.tree[j]), int(p.tree[j+1]), int(p.tree[j+2])
		if v >= n || corrected[v] || color < n || color >= p.k {
			t.Fatal("operation", j, v, parent, color)
		}
		dst := nextL
		if v < p.left {
			nextL++
		} else {
			dst = nextR
			nextR++
		}
		if dst >= len(used) || used[dst] {
			t.Fatal("destination", dst)
		}
		coeff[dst][v] = 1
		if parent != 255 {
			if parent < n || parent >= len(used) || !used[parent] ||
				(parent < n+p.active) == (v < p.left) {
				t.Fatal("parent", j, v, parent)
			}
			for c := n; c < p.k; c++ {
				coeff[dst][c] = -coeff[parent][c]
			}
		} else if v >= p.left {
			t.Fatal("right child of right root", v)
		}
		coeff[dst][color]++
		norm := 0
		for _, x := range coeff[dst] {
			norm += max(int(x), -int(x))
		}
		if norm > n {
			t.Fatal("word coefficient norm", dst, norm, n)
		}
		corrected[v], used[dst] = true, true
	}
	if nextL != n+p.active || nextR != p.Slots() {
		t.Fatal("word counts", nextL, nextR)
	}
	if p.compact {
		if len(p.rows) != (12*p.m+7)/8 || len(p.lookup) != p.active*p.degree ||
			p.m%2 != 0 && p.rows[len(p.rows)-1]&0xf0 != 0 {
			t.Fatal("packed lengths or padding")
		}
	} else if len(p.rows) != 2*p.m || len(p.lookup) != 0 {
		t.Fatal("plain lengths")
	}
	for row := range p.m {
		var x, y int
		if p.compact {
			code := 0
			for bit := range 12 {
				at := 12*row + bit
				code |= int(p.rows[at/8]>>(at%8)&1) << bit
			}
			x, y = code&63, code>>6
			if y < p.right {
				if x >= p.left {
					t.Fatal("raw selector", row, x, y)
				}
				y += p.left
			} else {
				if x >= p.active || y-p.right >= p.degree {
					t.Fatal("colored selector", row, x, y)
				}
				y = int(p.lookup[x*p.degree+y-p.right])
				x += n
			}
		} else {
			x, y = int(p.rows[2*row]), int(p.rows[2*row+1])
		}
		if x >= len(used) || y >= len(used) || !used[x] || !used[y] {
			t.Fatal("uninitialized word", row, x, y)
		}
		for c, want := range a[row*p.k : (row+1)*p.k] {
			if got := coeff[x][c] + coeff[y][c]; got != int16(want) {
				t.Fatalf("row %d column %d, words %d+%d: got %d want %d", row, c, x, y, got, want)
			}
		}
	}
}

func TestPackPaintExample(t *testing.T) {
	a := makePaintExample()
	for _, compact := range []bool{false, true} {
		p, err := PackPaint(a, 3840, 128, 64, 56, compact)
		if err != nil {
			t.Fatal(err)
		}
		size := 8037
		if compact {
			size = 6373
		}
		if p.Compact() != compact || p.Bytes() != size || p.Slots() != 239 ||
			p.WorkLen4() != 478 || p.WorkspaceBytes() != 1912 ||
			p.active != 64 || p.degree != 4 || len(p.tree) != 357 {
			t.Fatal("example", compact, p.Bytes(), p.Slots(), p.active, p.degree)
		}
		direct := 0
		for i := 1; i < len(p.tree); i += 3 {
			if p.tree[i] == 255 {
				direct++
			}
		}
		if direct != 5 {
			t.Fatal("root degree", direct)
		}
		checkPaintCoefficients(t, p, a)
	}
}

func TestPackPaintForest(t *testing.T) {
	// Roots 6 and 7, with holes in both parts. First colored left
	// vertex discovered is 5; its selector must use ordinal zero.
	a := makePaintRows(14,
		[]int{5, 6, 11}, []int{5, 9, 12}, []int{2, 9, 11},
		[]int{1, 7, 12}, []int{4, 7, 11}, []int{1, 10, 13},
		[]int{5, 6}, []int{5, 6, 11}, []int{1, 10, 13})
	for _, compact := range []bool{false, true} {
		input := slices.Clone(a)
		p, err := PackPaint(input, 9, 14, 6, 5, compact)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(input, a) || p.active != 4 || p.degree != 2 || p.Slots() != 17 {
			t.Fatal("forest", p.active, p.degree, p.Slots())
		}
		clear(input)
		checkPaintCoefficients(t, p, a)
		if compact && p.rows[0]&63 != 0 {
			t.Fatal("first left ordinal", p.rows[0]&63)
		}
	}
	// A consistent four-cycle. The second right vertex also has zero
	// correction, reached through a non-root edge.
	a = makePaintRows(6, []int{0, 2, 4}, []int{0, 3, 4}, []int{1, 2, 5}, []int{1, 3, 5})
	p, err := PackPaint(a, 4, 6, 2, 2, true)
	if err != nil {
		t.Fatal(err)
	}
	checkPaintCoefficients(t, p, a)
}

func TestPackPaintLimits(t *testing.T) {
	// No colors and both compact fields at their upper limits.
	a := makePaintRows(128, []int{63, 127})
	p, err := PackPaint(a, 1, 128, 64, 64, true)
	if err != nil || !slices.Equal(p.rows, []byte{255, 15}) || p.Bytes() != 2 || p.Slots() != 128 {
		t.Fatal("raw", err)
	}
	checkPaintCoefficients(t, p, a)

	// Equal colors on several neighbors still need separate addresses.
	for _, right := range []int{32, 33, 126} {
		k := right + 2
		var rows [][]int
		for j := range min(32, right) {
			rows = append(rows, []int{0, 1 + j, k - 1})
		}
		if right == 126 {
			for j := 32; j < right; j++ {
				rows = append(rows, []int{0, 1 + j, k - 1})
			}
		}
		a = makePaintRows(k, rows...)
		p, err = PackPaint(a, len(rows), k, 1, right, false)
		if err != nil || p.Slots() != right+1+len(rows) {
			t.Fatal("full", right, err)
		}
		checkPaintCoefficients(t, p, a)
		p, err = PackPaint(a, len(rows), k, 1, right, true)
		if right > 32 {
			if err != ErrPaintCompact || p != nil {
				t.Fatal("compact range", right, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		checkPaintCoefficients(t, p, a)
	}
	// 125 edges, alternating two colors to keep all path terms.
	var path [][]int
	for i := range 63 {
		path = append(path, []int{i, 63 + i, 126})
		if i < 62 {
			path = append(path, []int{i, 64 + i, 127})
		}
	}
	a = makePaintRows(128, path...)
	p, err = PackPaint(a, len(path), 128, 63, 63, false)
	if err != nil || p.Slots() != 251 {
		t.Fatal("long path", err)
	}
	checkPaintCoefficients(t, p, a)
}

func TestPackPaintReject(t *testing.T) {
	for _, tc := range []struct {
		a                 []int8
		m, k, left, right int
		want              error
	}{
		{nil, 0, 2, 1, 1, ErrShape},
		{nil, math.MaxInt, 2, 1, 1, ErrShape},
		{nil, 1, 0, 1, 1, ErrShape},
		{make([]int8, 129), 1, 129, 1, 1, ErrShape},
		{[]int8{1, 1}, 1, 2, 0, 1, ErrShape},
		{[]int8{1, 1}, 1, 2, 1, 0, ErrShape},
		{[]int8{1, 1}, 1, 2, 1, math.MaxInt, ErrShape},
		{[]int8{1}, 1, 2, 1, 1, ErrShape},
		{[]int8{1, 1, 0}, 1, 2, 1, 1, ErrShape},
		{[]int8{-1, 1}, 1, 2, 1, 1, ErrShape},
		{[]int8{1, 2}, 1, 2, 1, 1, ErrShape},
		{[]int8{0, 1}, 1, 2, 1, 1, ErrShape},
		{[]int8{1, 0}, 1, 2, 1, 1, ErrShape},
		{[]int8{1, 1, 1}, 1, 3, 2, 1, ErrShape},
		{[]int8{1, 1, 1}, 1, 3, 1, 2, ErrShape},
		{[]int8{1, 1, 1, 1}, 1, 4, 1, 1, ErrShape},
		{makePaintRows(4, []int{0, 1, 2}, []int{0, 1, 3}), 2, 4, 1, 1, ErrPaintCycle},
		// Zero discrepancy modulo two, but not over the integers.
		{makePaintRows(6, []int{0, 2, 4}, []int{0, 3, 5}, []int{1, 2, 5}, []int{1, 3, 4}), 4, 6, 2, 2, ErrPaintCycle},
	} {
		for _, compact := range []bool{false, true} {
			if p, err := PackPaint(tc.a, tc.m, tc.k, tc.left, tc.right, compact); p != nil || err != tc.want {
				t.Fatal("unexpected result", tc.a, compact, err, tc.want)
			}
		}
	}
	if p, err := PackPaint(makePaintRows(66, []int{64, 65}), 1, 66, 65, 1, true); p != nil || err != ErrPaintCompact {
		t.Fatal("left overflow", err)
	}
}
