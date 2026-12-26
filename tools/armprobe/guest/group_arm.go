//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && !colorprobe

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/indexpanel"
	"fmatrix/panel"
)

const maxIndexRows = 65536

// Use concrete adapters. The bare guest has no dynamic interface table.
type fullPanel struct{ *panel.Plan }

func (p fullPanel) Bytes() int    { return p.Storage().Bytes }
func (p fullPanel) WorkLen4() int { return p.TableLen() }

func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([8]indexpanel.Product, bool) {
	var plans [8]indexpanel.Product
	if h[4] != 0 || h[5] != 0 || m > 4096 || k != 128 {
		return plans, false
	}
	dense, err := panel.Prepare(a, m, k, panel.Dense)
	ones := blockdot.TryOnes4(a, m, k)
	if err != nil || ones == nil {
		return plans, false
	}
	plans[0], plans[1] = fullPanel{dense}, ones
	x, err := indexpanel.CompareColumns(a, m, k)
	if err != nil || !x.Balanced || x.Rank != int(h[6]) || x.Changed != (h[7] == 1) {
		return plans, false
	}
	plans[2], plans[3], plans[4] = x.Direct, x.Plain4, x.Plain8
	plans[5], plans[6], plans[7] = x.Group4, x.Group8, x.Smaller
	return plans, true
}
