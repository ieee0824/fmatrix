//go:build chainbench

package blockdot

import (
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Independent of the sparse class updates: expand every candidate
// interval backwards into per-group 256-bit masks and count equal
// nonempty keys exactly. Invoked by tools/cut_common.py only.
type cutMask [4]uint64

func (x cutMask) weight() int {
	return bits.OnesCount64(x[0]) + bits.OnesCount64(x[1]) + bits.OnesCount64(x[2]) + bits.OnesCount64(x[3])
}

type maskBill struct {
	pieces, d, terms, refs int
}

func (x maskBill) plus(y maskBill) maskBill {
	return maskBill{x.pieces + y.pieces, x.d + y.d, x.terms + y.terms, x.refs + y.refs}
}
func (x maskBill) cost() int {
	return 5*x.d + x.terms + x.refs
}
func (x maskBill) betterOrLonger(y maskBill) bool {
	return y.pieces == 0 || x.cost() < y.cost() || x.cost() == y.cost() && x.pieces <= y.pieces
}

func maskColumns(a []int8, m, k int) ([][]int, int) {
	cols := make([][]int, k)
	groups := 0
	for i := range m {
		byValue := map[int8]int{}
		for j, v := range a[i*k : (i+1)*k] {
			if v != 0 {
				id, seen := byValue[v]
				if !seen {
					id = groups
					byValue[v] = id
					groups++
				}
				cols[j] = append(cols[j], id)
			}
		}
		if len(byValue) == 0 {
			groups++
		}
	}
	for _, c := range cols {
		slices.Reverse(c)
	}
	return cols, groups
}

func maskPricing(cols [][]int, groups int) (small, large maskBill) {
	k := len(cols)
	a, b := make([]maskBill, k+1), make([]maskBill, k+1)
	mask := make([]cutMask, groups)
	epoch := make([]int, groups)
	count := make(map[cutMask]int)
	for end := 1; end <= k; end++ {
		clear(count)
		c := maskBill{pieces: 1}
		for j := end - 1; j >= max(0, end-256); j-- {
			bit := end - 1 - j
			for _, g := range cols[j] {
				if epoch[g] != end {
					mask[g] = cutMask{}
					epoch[g] = end
					c.refs++
				} else {
					x := mask[g]
					count[x]--
					if count[x] == 0 {
						c.d--
						c.terms -= x.weight()
					}
				}
				mask[g][bit/64] |= uint64(1) << (bit % 64)
				x := mask[g]
				if count[x] == 0 {
					c.d++
					c.terms += x.weight()
				}
				count[x]++
			}
			if end-j <= 64 {
				if v := a[j].plus(c); v.betterOrLonger(a[end]) {
					a[end] = v
				}
			}
			if v := b[j].plus(c); v.betterOrLonger(b[end]) {
				b[end] = v
			}
		}
	}
	return a[k], b[k]
}

func maskFixed(cols [][]int, limit int) (total maskBill) {
	for start := 0; start < len(cols); start += limit {
		rows := make(map[int]cutMask)
		for j, c := range cols[start:min(len(cols), start+limit)] {
			for _, g := range c {
				x := rows[g]
				x[j/64] |= uint64(1) << (j % 64)
				rows[g] = x
			}
		}
		total.pieces++
		total.refs += len(rows)
		distinct := make(map[cutMask]bool)
		for _, x := range rows {
			if !distinct[x] {
				total.d++
				total.terms += x.weight()
				distinct[x] = true
			}
		}
	}
	return
}

func maskOrder(cols [][]int) (sorted [][]int, inc maskBill) {
	for _, v := range cols {
		if len(v) != 0 {
			sorted = append(sorted, v)
		}
	}
	slices.SortFunc(sorted, slices.Compare[[]int])
	for start := 0; start < len(sorted); {
		end := start + 1
		for end < len(sorted) && slices.Equal(sorted[end], sorted[start]) {
			end++
		}
		n := (end - start + 255) / 256
		inc = inc.plus(maskBill{n, n, end - start, n * len(sorted[start])})
		start = end
	}
	return
}

func verifyMasks(t *testing.T, name string, a []int8, m, k int) (int, []maskBill) {
	t.Helper()
	cols, g := maskColumns(a, m, k)
	order, inc := maskOrder(cols)
	dp64, dp256 := maskPricing(cols, g)
	_, ordered := maskPricing(order, g)
	bills := []maskBill{inc, maskFixed(cols, 4), maskFixed(cols, 16), maskFixed(cols, 64),
		maskFixed(cols, 256), dp64, dp256, ordered}
	for i, x := range bills {
		var p *Cut4
		switch {
		case i == 0 || i == 7:
			p = TryOrderedCut4(a, m, k, i == 7)
		default:
			p = TryCut4(a, m, k, []int{0, 4, 16, 64, 256, 64, 256}[i], i >= 5)
		}
		if x.d > 65536 {
			if p != nil {
				t.Fatal(name, "reference overflow", x)
			}
			continue
		}
		if p == nil || len(p.headers) != g || len(p.size) != x.d || len(p.positions) != x.terms ||
			len(p.refs) != x.refs || p.Bytes()+4*p.WorkLen4() != 4*g+2*x.cost() {
			t.Fatal(name, "pricing discrepancy", i, x)
		}
	}
	return g, bills
}

func TestCutArchive(t *testing.T) {
	path := os.Getenv("FMATRIX_CUT_MANIFEST")
	if path == "" {
		t.Skip("optional local PMM1 fixtures")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	items, err := csv.NewReader(f).ReadAll()
	if err != nil || len(items) != 48 {
		t.Fatal(err, len(items))
	}
	for _, line := range items[1:] {
		name := line[1]
		if name != filepath.Base(name) {
			t.Fatal("case")
		}
		buf, err := os.ReadFile(filepath.Join("..", "..", "build", "factor-inputs", name+".pmm1"))
		if err != nil || len(buf) < 64 {
			t.Fatal(name, err)
		}
		word := func(i int) int { return int(binary.LittleEndian.Uint32(buf[i : i+4])) }
		m, k := word(36), word(40)
		if !panelShape(m, k) || k%4 != 0 || word(44) != 4 || word(4) != len(buf) || m > (len(buf)-64)/k {
			t.Fatal("size")
		}
		a := make([]int8, m*k)
		for i := range a {
			a[i] = int8(buf[64+i])
		}
		mode, err := PackJoint4(a, m, k, JointMode)
		if err != nil {
			t.Fatal(name, err)
		}
		exact, err := PackJoint4(a, m, k, JointAuto)
		if err != nil {
			t.Fatal(name, err)
		}
		var z jointEvidence
		z.verify(t, name, a, exact)
		g, bills := verifyMasks(t, name, a, m, k)
		fmt.Printf("cut,%s,%d,%d,%d", name, mode.Bytes(), exact.Bytes(), g)
		for _, x := range bills {
			fmt.Printf(",%d,%d,%d,%d", x.pieces, x.d, x.terms, x.refs)
		}
		fmt.Println()
	}
}
