//go:build arm && armprobe && !columns && factorprobe && mergeprobe && !layerprobe

package main

import "fmatrix/factorgrid"

// Exercise the grouped interpreter as well as scalar code. Each
// multiplication must complete without a single arena allocation.
type mergePanel struct {
	*factorgrid.MergeTape
	width int
}

func (p mergePanel) WorkLen() int { return p.WorkLenFor(p.width) }

func compileSearchLayer(id int, a []int64, m, n, w int, terms []factorgrid.MergeTerm) (factorProgram, error) {
	opt := factorgrid.MergeSearchOptions{ByRows: id == 20 || id == 23}
	switch id {
	case 8:
		p, _, e := factorgrid.CompileMergeTiers(terms, m, n, 4, opt)
		return p, e
	case 9:
		p, _, e := factorgrid.CompileMergeGrowth(terms, m, n, 4, opt)
		return p, e
	case 10:
		p, _, e := factorgrid.CompileMergeRotations(terms, m, n, factorgrid.MergeRotationOptions{Reach: 3, Passes: 2})
		return p, e
	case 11, 12:
		count := make([]int, m)
		used := make([]bool, n)
		for _, t := range terms {
			count[t.Row]++
		}
		k := 0
		for _, t := range terms {
			if count[t.Row] > 1 && !used[t.Col] {
				used[t.Col] = true
				k++
			}
		}
		d, e := factorgrid.OptimizeMergeSchedule(k, 3*uint64(k), 0)
		if e != nil {
			return nil, e
		}
		var policy factorgrid.MergeScheduleOptions
		if id == 12 {
			policy.Reach = 3
			policy.Passes = 2
		}
		p, s, e := factorgrid.CompileMergeSchedule(terms, m, n, d.Degrees, policy)
		if e != nil {
			return nil, e
		}
		if s.Splits != d.Splits || s.Rotation.Final > s.Rotation.Initial {
			return nil, factorgrid.ErrShape
		}
		return p, nil
	case 13, 14:
		p, _, e := factorgrid.CompileMergeComponents(terms, m, n, 4*(id-13), opt)
		return p, e
	case 15:
		p, _, e := factorgrid.CompileMergeRounded(terms, m, n, 4, 4, opt)
		return p, e
	case 22:
		p, s, e := factorgrid.CompileMergeExcess(terms, m, n, 31, opt)
		if e != nil {
			return nil, e
		}
		if s.Lower != p.Stats().Additions {
			return nil, factorgrid.ErrShape
		}
		return p, nil
	}
	p, e := factorgrid.CompileMerge(a, m, n, factorgrid.MergeOptions{Mode: factorgrid.MergeIntervals, ByRows: opt.ByRows})
	if e != nil {
		return nil, e
	}
	if id == 19 || id == 20 {
		return p.FirstUse()
	}
	if id == 23 {
		q, z, e := p.FirstUseWindow(2, 0)
		if e != nil {
			return nil, e
		}
		if z.Peak > z.Initial || q.DirectWorkLen() != z.Peak {
			return nil, factorgrid.ErrShape
		}
		return q, nil
	}
	mode := factorgrid.MergeTapeMode(id - 16)
	if id == 21 {
		mode = factorgrid.MergeRunTape
	}
	tape, e := p.Tape(mode)
	if e != nil {
		return nil, e
	}
	z := tape.Layout()
	if tape.Stats().Additions != p.Stats().Additions+z.Extra || 3*z.Extra < 2*z.Upper {
		return nil, factorgrid.ErrShape
	}
	return mergePanel{tape, w}, nil
}
