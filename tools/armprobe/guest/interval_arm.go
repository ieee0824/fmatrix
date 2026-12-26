//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && intervalprobe && !experimentprobe

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/panel"
)

type fullPanel struct{ *panel.Plan }

func (p fullPanel) Bytes() int    { return p.Storage().Bytes }
func (p fullPanel) WorkLen4() int { return p.TableLen() }

const maxIndexRows = 65536

// Run each constructor from the same initial arena and measure exactly
// one reduction for each input. No table or row allocation is reused.
func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]indexpanel.Product, bool) {
	var plans [1]indexpanel.Product
	if k != 128 || h[4] != 0 || h[5] != 0 || h[6] != 16 || h[7] > 7 {
		return plans, false
	}
	cols := make([]byte, 0, 16*m)
	for i := range m {
		for j, x := range a[i*k : i*k+k] {
			if x == 1 {
				cols = append(cols, byte(j))
			} else if x != 0 {
				return plans, false
			}
		}
		if len(cols) != (i+1)*16 {
			return plans, false
		}
	}
	var err error
	before := allocated()
	switch h[7] {
	case 0:
		start()
		plans[0], err = indexpanel.PackQuotaLocal(cols, m, k, 16)
		end()
	case 1:
		start()
		plans[0], err = indexpanel.PackCircle(cols, m, k, 16, false)
		end()
	case 2:
		start()
		plans[0], err = indexpanel.PackFragments(cols, m, k, 16, 4)
		end()
	case 6:
		start()
		plans[0], err = indexpanel.DirectPositions16(cols, m, k, 16)
		end()
	case 7:
		// Same position input as the other plans, including materialization.
		var plan *panel.Plan
		start()
		copyA := make([]int8, m*k)
		for i, j := range cols {
			copyA[(i/16)*k+int(j)] = 1
		}
		plan, err = panel.Prepare(copyA, m, k, panel.Dense)
		end()
		plans[0] = fullPanel{plan}
	default:
		mode := indexpanel.IntervalMode(h[7] - 3)
		start()
		plans[0], err = indexpanel.PackIntervals(cols, m, k, 16, mode)
		end()
	}
	if err != nil {
		return plans, false
	}
	put(0)
	put(allocated() - before)
	put(0)
	put(0)
	put(0)
	clear(cols)
	return plans, true
}
