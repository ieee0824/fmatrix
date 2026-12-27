//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe)

package indexpanel

import (
	"slices"
	"testing"
)

func TestGridLabels(t *testing.T) {
	for _, c := range []struct {
		seed uint32
		list []byte
	}{{39, gridGeneral[:]}, {2, gridParity[:]}} {
		x := c.seed
		seen := map[byte]bool{0: true}
		for _, want := range c.list {
			for {
				x ^= x << 13
				x ^= x >> 17
				x ^= x << 5
				if !seen[byte(x)] {
					break
				}
			}
			if byte(x) != want {
				t.Fatal("label", x, want)
			}
			seen[byte(x)] = true
		}
	}
}

func TestGridProducts(t *testing.T) {
	for _, parity := range []bool{false, true} {
		var g gridLegend
		makeGrid(&g, parity)
		rows := 65516
		if parity {
			rows = 32896
		}
		a := make([]int8, 0, 128*rows)
		for _, u := range g.left {
			for _, v := range g.right {
				var both uint32
				for j := range u {
					both |= u[j] & v[j]
				}
				if both != 0 {
					continue
				}
				for j := range 128 {
					a = append(a, int8(u.bit(j)|v.bit(j)))
				}
			}
		}
		if len(a) != 128*rows {
			t.Fatal("grid size", parity, len(a))
		}
		for _, raw := range []bool{true, false} {
			p, err := PackGrid(a, rows, raw)
			if err != nil {
				t.Fatal(err)
			}
			if raw && p.Groups() != 4 || !raw && p.Groups() != 2 {
				t.Fatal("control", raw, p.Groups())
			}
			checkPeelPlan(t, a, rows, 128, p)
		}
		for _, start := range []int{0, 16} {
			p, err := PackPeel(a, rows, 128, start, true)
			if err != nil {
				t.Fatal(err)
			}
			n := 2
			if parity && start == 0 {
				n++
			}
			if p.Groups() != n {
				t.Fatal("inferred", parity, start, p.Groups(), n)
			}
			checkPeelPlan(t, a, rows, 128, p)
		}
		fw, err := PackGridWalsh(a, rows)
		if err != nil || fw.parity != parity || fw.Bytes() != 2*rows+1 {
			t.Fatal("walsh plan", err)
		}
		plan, err := PackGrid(a, rows, false)
		if err != nil {
			t.Fatal(err)
		}
		x, y := make([]int32, rows*4), make([]int32, rows*4)
		w, s := make([]uint32, fw.WorkLen4()+1), make([]uint32, plan.WorkLen4())
		w[len(w)-1] = 0x7abac0de
		b := make([]int8, 512)
		for trial := range 7 {
			for i := range b {
				b[i] = int8(i*37 + (trial+1)*(i/3) + trial)
				if trial < 2 {
					b[i] = [2]int8{-128, 127}[trial]
				}
			}
			for j := range w[:len(w)-1] {
				w[j] = 0xcacacaca
			}
			if fw.Mul4(x, b, w) != nil || plan.Mul4(y, b, s) != nil || !slices.Equal(x, y) || w[len(w)-1] != 0x7abac0de {
				t.Fatal("transform", parity, trial)
			}
		}
		if testing.AllocsPerRun(1, func() { _ = fw.Mul4(x, b, w) }) != 0 {
			t.Fatal("new work")
		}
		if fw.Mul4(x[1:], b, w) != ErrShape || fw.Mul4(x, b[:511], w) != ErrShape || fw.Mul4(x, b, w[2:]) != ErrShape {
			t.Fatal("length")
		}
		a[len(a)-1] ^= 1
		if _, err := PackGridWalsh(a, rows); err != ErrShape {
			t.Fatal("unverified last bit")
		}
		if _, err := PackGrid(a, rows, true); err != ErrShape {
			t.Fatal("unverified raw")
		}
	}
}
