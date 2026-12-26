//go:build chainbench && !purego

package main

import (
	"encoding/json"
	"os"
	"slices"

	"fmatrix/internal/blockdot"
	"fmatrix/internal/roworder"
	"fmatrix/internal/single"
)

type archivedOrder struct {
	Steps                      []uint32
	Reads, Starts, Bytes, Cost int64
}

func (a archivedOrder) decode(rows [][]uint16) roworder.Plan {
	if len(rows) != len(a.Steps) {
		panic("missing rows")
	}
	p := roworder.Plan{Reads: a.Reads, Visits: make([]roworder.Visit, len(rows))}
	var prior []uint16
	var price int64
	for i, word := range a.Steps {
		j, start := int(word&65535), word>>16 == 1
		if word >= 1<<17 || j >= len(rows) {
			panic("invalid row")
		}
		if start {
			price += int64(roworder.ARMStart(len(rows[j])))
		} else {
			x, y := roworder.Changes(prior, rows[j])
			price += int64(roworder.ARMChange(x, y))
		}
		p.Visits[i] = roworder.Visit{Row: j, Start: start}
		prior = rows[j]
	}
	if price != a.Cost {
		panic("wrong A32 price")
	}
	return p
}

type sharedDecoder interface {
	Mul4([]int32, []int8, []uint32) error
	Restore4([]int32, []int32) error
}

// Only Setup changes the contents of the two encoded arrays. Every full
// product uses the same T and scratch. Every restore sees the same TB.
func sharedTrials(p *problem, dst []int32, path string) []trial {
	names := []string{"span", "natural", "tuned", "balanced", "min-a32"}
	var source struct {
		Inputs string
		Plans  []archivedOrder
	}
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	if json.Unmarshal(data, &source) != nil || source.Inputs != p.inputs || len(source.Plans) != len(names)-1 {
		panic("incompatible order archive")
	}
	q, err := blockdot.PackFactors4(p.a, p.m, p.k, blockdot.RightPaired8)
	if err != nil {
		panic(err)
	}
	span, err := q.ScanReferences(true)
	if err != nil {
		panic(err)
	}
	orders := make([]*blockdot.OrderedRefs4, len(source.Plans))
	rows := q.OrderRows()
	for i, a := range source.Plans {
		plan, err := q.OrderReferences(a.decode(rows))
		if err != nil || int64(plan.ReferenceBytes()) != a.Bytes || int64(plan.Starts()) != a.Starts || int64(plan.Reads()) != a.Reads {
			panic("wrong frozen order")
		}
		orders[i] = plan
	}
	slot := blockdot.NewPlanSlot4(span, orders)
	words := q.WorkLen4()
	scratch := make([]uint32, words+1)
	partial, err := q.Partial4(p.b, make([]uint32, words))
	if err != nil {
		panic(err)
	}
	fixed := slices.Clone(partial)
	var trials []trial
	for phase := 0; phase < 2; phase++ {
		for i, name := range names {
			var decoder sharedDecoder = &slot.Span
			setup := func() { slot.LoadSpan(span) }
			size, refs := span.Bytes(), span.ReferenceBytes()
			if i != 0 {
				a := orders[i-1]
				decoder = &slot.Order
				setup = func() { slot.LoadOrder(a) }
				size, refs = a.Bytes(), a.ReferenceBytes()
			}
			run := func() {
				if err := decoder.Mul4(dst, p.b, scratch[:words:words]); err != nil {
					panic(err)
				}
			}
			work := words
			if phase == 1 {
				name = "restore-" + name
				size, work = refs, len(partial)
				run = func() {
					if err := decoder.Restore4(dst, partial); err != nil {
						panic(err)
					}
				}
			}
			check := func() {
				setup()
				for j, x := range p.want {
					dst[j] = ^x
				}
				for j := range scratch {
					scratch[j] = 0x7bee0706
				}
				run()
				verify(p, dst, 0, name)
				if scratch[words] != 0x7bee0706 || !slices.Equal(partial, fixed) {
					panic("overwrote the shared operand")
				}
			}
			trials = append(trials, trial{method: single.Method{Name: name, Setup: setup, Run: run}, check: check, left: size, work: int64(4 * work)})
		}
	}
	return trials
}
