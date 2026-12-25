//go:build chainbench

package blockdot

import (
	"encoding/binary"
	"fmt"
	"reflect"
	"testing"
)

func TestDualArchive(t *testing.T) {
	visitPriceInputs(t, "FMATRIX_DUAL_MANIFEST", func(name string, a []int8, m, k int, buf []byte) {
		trial := CertifyShare4(a, m, k)
		if trial == nil || !trial.Complete || trial.Queries > 9 {
			t.Fatal(name, "incomplete")
		}
		for _, rule := range []ShareRule{Share256, ShareA32} {
			if !reflect.DeepEqual(TryShare4(a, m, k, rule), TryPrunedShare4(a, m, k, rule)) {
				t.Fatal(name, "prune changed arrays", rule)
			}
		}
		original, rule := PickShare4(a, m, k)
		pruned, actual := PickPrunedShare4(a, m, k)
		if actual != rule || !reflect.DeepEqual(original, pruned) || original.StepsA32() != trial.BaseSteps {
			t.Fatal(name, "pruned menu")
		}
		layout := trial.Plan
		price := trial.Rule.price()
		if trial.Adjustment > 0 {
			price = adjustedPrice(trial.Adjustment)
		}
		checkSharePriceStream(t, layout, a, price)
		start := 64 + ((m*k + 31) &^ 31)
		answer := start + ((4*k + 31) &^ 31)
		if answer+16*m > len(buf) {
			t.Fatal("short matrix")
		}
		b := make([]int8, k*4)
		for i := range b {
			b[i] = int8(buf[start+i])
		}
		dst := make([]int32, m*4)
		if err := layout.MulGo4(dst, b, make([]uint32, layout.WorkLen4())); err != nil {
			t.Fatal(name, err)
		}
		for i, y := range dst {
			if int32(binary.LittleEndian.Uint32(buf[answer+4*i:])) != y {
				t.Fatal(name, i, "different product")
			}
		}
		s := newPricedColumns(a, m, k)
		outside, fixed, unshareable := 0, 0, 0
		baseResidue := int64(0)
		for _, r := range s.sizes {
			outside += r.count - r.covered
			if r.covered == 0 {
				fixed++
				unshareable += r.count
			}
			v, _ := r.relax(0)
			baseResidue += int64(v)
		}
		// Independently price the reported supporting line. This uses
		// suffix masks and full-class costs in place of prefix updates.
		cols, groups := maskColumns(a, m, k)
		score := priceOptima(cols, groups, 73+trial.LowerAt)[3]
		if _, want := s.pack(adjustedPrice(trial.LowerAt)); int64(score) != want {
			t.Fatal(name, "supporting line", score, want)
		}
		x := &layout.table
		build, header := 0, 0
		for _, n := range x.size {
			build += shareTestBuild(int(n))
		}
		for _, h := range x.headers {
			v, u := int(h>>20&2047), int(h>>8&4095)
			if v > 0 {
				header += 4 + 9*v
			}
			if u > 0 {
				header += 1
			}
			for u > 0 {
				n := min(u, 256)
				header += 16 + 18*(n/4) + 6*(n%4)
				u -= n
			}
		}
		fmt.Printf("dual,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
			name, outside, fixed, unshareable, baseResidue, trial.BaseLower, trial.BaseSteps,
			trial.Lower, trial.Steps, trial.Queries, trial.LowerAt, score, trial.Rule, trial.Adjustment,
			len(x.size), len(x.positions), len(x.refs), len(layout.direct), build, header, s.slots)
	})
}
