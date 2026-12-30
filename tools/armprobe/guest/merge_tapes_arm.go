//go:build arm && armprobe && !columns && factorprobe && mergeprobe && !layerprobe && tapeprobe && !budgetprobe

package main

import "fmatrix/factorgrid"

// Keep the ordinary merge guest's IDs and 24-bit mask intact.
const layerModes = 8

type ringPanel struct {
	*factorgrid.MergeRings
	width int
}

func (p ringPanel) WorkLen() int { return p.WorkLenFor(p.width) }

type carryPanel struct {
	*factorgrid.MergeCarry
	width int
}

func (p carryPanel) WorkLen() int { return p.WorkLenFor(p.width) }

func compileLayer(id int, a []int64, m, n, w int) (factorProgram, error) {
	if id == 5 || id == 6 {
		var e []factorgrid.MergeTerm
		active := make([]bool, n)
		for i := range m {
			row := a[i*n : (i+1)*n]
			start := len(e)
			for j, v := range row {
				if v != 0 {
					e = append(e, factorgrid.MergeTerm{Row: i, Col: j, Value: v})
				}
			}
			if len(e)-start >= 2 {
				for _, x := range e[start:] {
					active[x.Col] = true
				}
			}
		}
		d := 0
		for _, v := range active {
			if v {
				d++
			}
		}
		if id == 5 {
			p, s, err := factorgrid.CompileMergeTransposeBound(e, m, n, factorgrid.MergeSearchOptions{})
			if err != nil || s.Active != d {
				return nil, factorgrid.ErrShape
			}
			return p, nil
		}
		plan, err := factorgrid.DesignMergeTranspose(d, 3*uint64(d))
		if err != nil {
			return nil, err
		}
		p, s, err := factorgrid.CompileMergeSchedule(e, m, n, plan.Degrees, factorgrid.MergeScheduleOptions{})
		if err != nil || s.Active != d || s.Splits != plan.Splits {
			return nil, factorgrid.ErrShape
		}
		return p, nil
	}
	p, err := factorgrid.CompileMerge(a, m, n, factorgrid.MergeOptions{Mode: factorgrid.MergeIntervals, ByRows: id == 7})
	if err != nil {
		return nil, err
	}
	switch id {
	case 0:
		return p, nil
	case 1:
		q, err := p.Tape(factorgrid.MergeStageTape)
		return mergePanel{q, w}, err
	case 2:
		q, s, err := p.ByteRunTape(0)
		if err != nil || s.IndexBytes != q.Stats().IndexBytes || s.LowerBound > s.IndexBytes || s.IndexBytes-s.LowerBound > 20 {
			return nil, factorgrid.ErrShape
		}
		return mergePanel{q, w}, nil
	case 3:
		q, err := p.Rings()
		return ringPanel{q, w}, err
	case 4, 7:
		q, err := p.Carry()
		return carryPanel{q, w}, err
	}
	return nil, factorgrid.ErrShape
}
