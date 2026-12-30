package main

import (
	"encoding/json"
	"io"
	"strconv"
)

// encoding/json normally accepts null for an integer. In a sparse
// coordinate, silently treating a missing index as zero loses data.
type inputInt int64

func (v *inputInt) UnmarshalJSON(b []byte) error {
	n, err := strconv.ParseInt(string(b), 10, 64)
	if err == nil {
		*v = inputInt(n)
	}
	return err
}

type request struct {
	Left   []uint64      `json:"left"`
	Right  []uint64      `json:"right"`
	Dense  *[]inputInt   `json:"dense"`
	Sparse *[][]inputInt `json:"sparse"`
}

func (c cost) counters() map[string]uint64 {
	return map[string]uint64{
		"reads": c.reads, "index_writes": c.placements, "terms": c.terms,
		"keys": c.keys, "moves": c.moves, "radix_passes": c.passes,
		"small_comparisons": c.comparisons, "hist_updates": c.updates,
		"probes": c.probes, "ring_ops": c.ring,
	}
}

// Decode one table, then stream the exact representation. Neither
// scoring nor writing a sparse input requires a dense matrix.
func stream(in io.Reader, out io.Writer) error {
	dec := json.NewDecoder(in)
	dec.DisallowUnknownFields()
	var x request
	if err := dec.Decode(&x); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF || (x.Dense == nil) == (x.Sparse == nil) {
		return errInput
	}
	var p *problem
	var err error
	if x.Dense != nil {
		if len(*x.Dense) > sizeLimit {
			return errInput
		}
		values := make([]int64, len(*x.Dense))
		for k, v := range *x.Dense {
			values[k] = int64(v)
		}
		p, err = denseProblem(x.Left, x.Right, values)
	} else {
		if len(*x.Sparse) > sizeLimit {
			return errInput
		}
		s := make([]entry, len(*x.Sparse))
		for k, t := range *x.Sparse {
			if len(t) != 3 || t[0] < 0 || t[0] >= inputInt(len(x.Left)) ||
				t[1] < 0 || t[1] >= inputInt(len(x.Right)) {
				return errInput
			}
			s[k] = entry{int(t[0]), int(t[1]), int64(t[2])}
		}
		p, err = sparseProblem(x.Left, x.Right, s)
	}
	if err != nil {
		return err
	}
	r := p.balanced(p.choose(true))
	enc := json.NewEncoder(out)
	err = enc.Encode(map[string]any{
		"kind": "offsets", "row": r.u, "column": r.v, "method": r.method,
		"weight": r.weight, "mass": p.total, "edge_max": r.edgeMax,
		"certificate": r.certificate(p.total), "input": p.prep.counters(), "fit": r.work.counters(),
	})
	if err != nil {
		return err
	}
	count := 0
	c := p.emit(r, func(e entry) {
		if err == nil {
			err = enc.Encode([3]int64{int64(e.i), int64(e.j), e.z})
			count++
		}
	})
	if err != nil {
		return err
	}
	return enc.Encode(map[string]any{"kind": "done", "residuals": count, "emit": c.counters()})
}
