//go:build arm.6 && armprobe && columns && indexprobe && !purego && !groupprobe

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/roworder"
)

const maxIndexRows = 65536

type binaryPlan interface {
	Bytes() int
	WorkLen4() int
	Mul4([]int32, []int8, []uint32) error
}

func prepareIndexPlans(a []int8, m, k int, h []uint32, stepsAt int) ([6]binaryPlan, bool) {
	var plans [6]binaryPlan
	base := blockdot.TryOnes4(a, m, k)
	if base == nil {
		return plans, false
	}
	plans[0] = base
	if h[5] == 1 {
		p, err := indexpanel.PackDirect(a, m, k)
		if err != nil {
			return plans, false
		}
		plans[1] = p
	}
	for j, rule := range [...]indexpanel.Strategy{indexpanel.Longest, indexpanel.Bytes, indexpanel.Minimum} {
		p, err := indexpanel.Pack(a, m, k, rule)
		if err != nil {
			return plans, false
		}
		plans[2+j] = p
	}
	if h[4] != 0 {
		steps := h[stepsAt:]
		ord := roworder.Plan{Reads: int64(h[4]), Visits: make([]roworder.Visit, m)}
		for i, v := range steps[:m] {
			if v>>16 > 1 {
				return plans, false
			}
			ord.Visits[i] = roworder.Visit{Row: int(v & 65535), Start: v>>16 != 0}
		}
		q, err := blockdot.PackFactors4(a, m, k, blockdot.RightPaired8)
		if err != nil {
			return plans, false
		}
		p, err := q.OrderReferences(ord)
		if err != nil {
			return plans, false
		}
		plans[5] = p
	}
	return plans, true
}
