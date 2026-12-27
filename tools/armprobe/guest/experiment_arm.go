//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && intervalprobe && experimentprobe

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
	if k != 128 || h[4] != 0 || h[5] != 0 || h[6] != 16 || h[7] >= experimentMethods {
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
	start()
	plans[0], err = experimentPlan(cols, m, k, h[7])
	end()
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

func experimentDense(cols []byte, m, k int) (indexpanel.Product, error) {
	copyA := make([]int8, m*k)
	for i, j := range cols {
		copyA[(i/16)*k+int(j)] = 1
	}
	q, err := panel.Prepare(copyA, m, k, panel.Dense)
	if err != nil {
		return nil, err
	}
	return fullPanel{q}, nil
}
