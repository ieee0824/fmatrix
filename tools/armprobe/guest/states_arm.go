//go:build arm.6 && armprobe && indexprobe && !purego && statesprobe && !jointprobe && !code16probe

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/panel"
)

const maxIndexRows = 512

type fullPanel struct{ *panel.Plan }

func (p fullPanel) Bytes() int    { return p.Storage().Bytes }
func (p fullPanel) WorkLen4() int { return p.TableLen() }

// The optional visit-order space carries the column partition, selected
// on the host before either boot. Recreate every state and row ID from A.
func prepareIndexPlans(a []int8, m, k int, h []uint32, stepsAt int) ([1]indexpanel.Product, bool) {
	var plans [1]indexpanel.Product
	count, id := int(h[4]), h[7]
	if k > 128 || id >= 10 || h[5] != 0 || count < 0 || count > 137 || (count > 0) != (id >= 4) || stepsAt+(count+3)/4 > len(h) {
		return plans, false
	}
	var recipe [137]byte
	for i := range count {
		recipe[i] = byte(h[stepsAt+i/4] >> (8 * (i % 4)))
	}
	before := allocated()
	var err error
	start()
	switch id {
	case 0:
		var q *panel.Plan
		// BindDense4 borrows a full 16-column stride. Keep the retained
		// dense copy in the same arena as every other guest plan.
		if k%16 == 0 {
			a = append([]int8(nil), a...)
		}
		q, err = panel.Prepare(a, m, k, panel.Dense)
		plans[0] = fullPanel{q}
	case 1:
		plans[0], err = indexpanel.PackDirect(a, m, k)
	case 2:
		plans[0], err = indexpanel.Pack(a, m, k, indexpanel.Minimum)
	case 3:
		plans[0], err = indexpanel.Pack(a, m, k, indexpanel.Bytes)
	default:
		opts := indexpanel.StateOptions{Sparse: id != 4 && id != 7, ByteRows: id == 6 || id == 9}
		plans[0], err = indexpanel.PackStateOrder(a, m, k, recipe[:count], opts)
	}
	end()
	if err != nil {
		return plans, false
	}
	put(0)
	put(allocated() - before)
	put(0)
	put(0)
	put(0)
	return plans, true
}
