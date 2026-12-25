//go:build chainbench

package blockdot

import (
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Use actual 256-bit set keys, with independent full class prices in
// halfwords. Extend to the left, unlike the production refinement.
type splitBill struct{ parts, d, t, r, u int }

func (x splitBill) plus(y splitBill) splitBill {
	return splitBill{x.parts + y.parts, x.d + y.d, x.t + y.t, x.r + y.r, x.u + y.u}
}
func (x splitBill) price(traffic bool) int {
	if traffic {
		return 5*(x.d+x.r) + 3*(x.t+x.u)
	}
	return 5*x.d + x.r + x.t + x.u
}
func (x *splitBill) addClass(f, t, sign int, traffic bool) {
	if f == 0 {
		return
	}
	raw, shared := f*t, f+t+5
	if traffic {
		raw *= 3
		shared = 5*f + 3*t + 5
	}
	if shared < raw {
		x.d += sign
		x.t += sign * t
		x.r += sign * f
	} else {
		x.u += sign * t * f
	}
}

type splitPrefix struct {
	score int
	bill  splitBill
}

func (s *splitPrefix) offer(prefix splitPrefix, bill splitBill, cost int) {
	value := prefix.score + cost
	// In this backwards scan an exact tie has a longer last interval.
	if s.bill.parts == 0 || value < s.score || value == s.score && prefix.bill.parts+1 <= s.bill.parts {
		s.score = value
		s.bill = prefix.bill.plus(bill)
	}
}

func splitOracle(cols [][]int, groups int) (fixed, after, small, large, traffic splitBill) {
	k := len(cols)
	a, b, c, d := make([]splitPrefix, k+1), make([]splitPrefix, k+1), make([]splitPrefix, k+1), make([]splitPrefix, k+1)
	mask, epoch := make([]cutMask, groups), make([]int, groups)
	count := make(map[cutMask]int)
	for end := 1; end <= k; end++ {
		clear(count)
		dict := 0
		x, y := splitBill{parts: 1}, splitBill{parts: 1}
		for j := end - 1; j >= max(0, end-256); j-- {
			bit := end - 1 - j
			for _, g := range cols[j] {
				if epoch[g] != end {
					mask[g] = cutMask{}
					epoch[g] = end
					dict++
				} else {
					key := mask[g]
					f, t := count[key], key.weight()
					x.addClass(f, t, -1, false)
					y.addClass(f, t, -1, true)
					x.addClass(f-1, t, 1, false)
					y.addClass(f-1, t, 1, true)
					if f == 1 {
						dict -= 5 + t
					}
					count[key] = f - 1
				}
				mask[g][bit/64] |= uint64(1) << (bit % 64)
				key := mask[g]
				f, t := count[key], key.weight()
				x.addClass(f, t, -1, false)
				y.addClass(f, t, -1, true)
				x.addClass(f+1, t, 1, false)
				y.addClass(f+1, t, 1, true)
				if f == 0 {
					dict += 5 + t
				}
				count[key] = f + 1
			}
			if end%4 == 0 && j == end-4 {
				fixed = fixed.plus(x)
			}
			a[end].offer(a[j], x, dict)
			if end-j <= 64 {
				b[end].offer(b[j], x, x.price(false))
			}
			c[end].offer(c[j], x, x.price(false))
			d[end].offer(d[j], y, y.price(true))
		}
	}
	return fixed, a[k].bill, b[k].bill, c[k].bill, d[k].bill
}

func verifyShared(t *testing.T, name string, a []int8, m, k int) (int, []splitBill) {
	t.Helper()
	cols, g := maskColumns(a, m, k)
	size := make([]int, g)
	raw := splitBill{}
	for _, col := range cols {
		raw.u += len(col)
		for _, i := range col {
			size[i]++
		}
	}
	h := 0
	for _, n := range size {
		h += max(1, (n+4093)/4094)
	}
	order, _ := maskOrder(cols)
	fixed, after, small, large, traffic := splitOracle(cols, g)
	_, _, _, sorted, ordered := splitOracle(order, g)
	bills := []splitBill{raw, fixed, after, small, large, sorted, traffic, ordered}
	for i, x := range bills {
		p := TryShare4(a, m, k, ShareRule(i))
		if x.d > 65536 {
			if p != nil {
				t.Fatal(name, "overflow", x)
			}
			continue
		}
		if p == nil || len(p.table.headers) != h || len(p.table.size) != x.d || len(p.table.positions) != x.t ||
			len(p.table.refs) != x.r || len(p.direct) != x.u || p.Bytes()+4*p.WorkLen4() != 4*h+2*x.price(false) {
			t.Fatal(name, "hybrid price", i, x)
		}
		checkShareStream(t, p, a, ShareRule(i))
	}
	return h, bills
}

func TestShareArchive(t *testing.T) {
	path := os.Getenv("FMATRIX_SHARE_MANIFEST")
	if path == "" {
		t.Skip("optional local PMM1 fixtures")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	items, err := csv.NewReader(f).ReadAll()
	if err != nil || len(items) != 52 {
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
		if line[0] == "shareedge" {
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
			g, prior := verifyMasks(t, name, a, m, k)
			fmt.Printf("cut,%s,%d,%d,%d", name, mode.Bytes(), exact.Bytes(), g)
			for _, x := range prior {
				fmt.Printf(",%d,%d,%d,%d", x.pieces, x.d, x.terms, x.refs)
			}
			fmt.Println()
		}
		h, bills := verifyShared(t, name, a, m, k)
		fmt.Printf("share,%s,%d", name, h)
		for _, x := range bills {
			fmt.Printf(",%d,%d,%d,%d,%d", x.parts, x.d, x.t, x.r, x.u)
		}
		fmt.Println()
	}
}
