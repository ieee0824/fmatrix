//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/method4"
	"testing"
)

// The hot path must not allocate. Use two right operands to detect
// accidental reuse of the previous right table, including dense rows.
func TestContest(t *testing.T) {
	checkContest(t, "contest", len(method4.Names))
	checkContest(t, "scans", len(method4.ScanNames))
	checkContest(t, "rebase", len(method4.RebaseNames))
	checkContest(t, "raw", len(method4.RawNames))
	checkContest(t, "joint", len(method4.JointNames))
	checkContest(t, "scale", len(method4.ScaleNames))
	checkContest(t, "cut", len(method4.CutNames))
	checkContest(t, "share", len(method4.ShareNames))
	checkContest(t, "price", len(method4.PriceNames))
	checkContest(t, "offers", len(method4.OfferNames))
	checkContest(t, "bag", len(method4.BagNames))
	checkContest(t, "mixbag", len(method4.MixBagNames))
	checkContest(t, "guard", len(method4.GuardNames))
	checkContest(t, "cursor", method4.CursorCommonCount+2)
}

func checkContest(t *testing.T, mode string, count int) {
	for _, k := range []int{4, 256, 512, 8200} {
		const m = 18
		p := &problem{m: m, k: k, n: 4, count: 1, a: make([]int8, m*k), b: make([]int8, k*4), want: make([]int32, 4*m)}
		for i := range m {
			for j := range k {
				if i%4 == 0 || j%17 == i%2 {
					p.a[i*k+j] = int8((i%3 + 1) * (j*39 + 127))
				}
			}
		}
		dst := make([]int32, len(p.want))
		plans := contestMethods(p, dst, mode)
		if len(plans) != count+1 {
			t.Fatal("missing control")
		}
		names := map[string]bool{}
		for _, v := range plans {
			if names[v.method.Name] {
				t.Fatal("duplicate", v.method.Name)
			}
			names[v.method.Name] = true
		}
		for _, offset := range []int{0, 11} {
			for i := range p.b {
				p.b[i] = int8(128 + i*19 + offset)
			}
			clear(p.want)
			for i, v := range p.a {
				for j := range 4 {
					p.want[4*(i/k)+j] += int32(v) * int32(p.b[4*(i%k)+j])
				}
			}
			for _, v := range plans {
				v.check()
				if n := testing.AllocsPerRun(2, v.method.Run); n != 0 {
					t.Fatalf("k=%d %s: %.1f allocs", k, v.method.Name, n)
				}
				verify(p, dst, 0, v.method.Name)
			}
		}
	}
}
