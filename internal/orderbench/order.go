//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6))

// Package orderbench shares the exact kernels and controls between QEMU
// and the native row-order study. Each plan is also usable on its own.
package orderbench

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/method4"
	"fmatrix/internal/roworder"
)

var Names = [...]string{"csr", "right-paired-8", "gather", "span", "replay", "fixed", "free", "natural", "tuned"}

type Restore interface{ Restore4([]int32, []int32) error }
type Method struct {
	Full                    method4.Plan
	Part                    Restore
	Reads, Starts, RefBytes int
}
type Study struct {
	Factor  *blockdot.Factors4
	Methods [len(Names)]Method
}
type gather struct{ *blockdot.Factors4 }

func (q gather) Mul4(dst []int32, b []int8, w []uint32) error { return q.MulFast4(dst, b, w) }

func Prepare(a []int8, m, k int, fixed, free roworder.Plan) (*Study, error) {
	s := &Study{}
	for i := 0; i < 2; i++ {
		q, err := method4.Prepare(Names[i], a, m, k)
		if err != nil {
			return nil, err
		}
		s.Methods[i] = Method{Full: q}
	}
	q, err := blockdot.PackFactors4(a, m, k, blockdot.RightPaired8)
	if err != nil {
		return nil, err
	}
	s.Factor = q
	s.Methods[2] = Method{gather{q}, q, q.References(), m, 2*q.References() + 4*q.EndWords()}
	p, err := q.ScanReferences(true)
	if err != nil {
		return nil, err
	}
	s.Methods[3] = Method{p, p, p.Reads(), p.Spans(), p.ReferenceBytes()}
	natural, _, tuned := roworder.TuneARM(q.OrderRows(), free)
	for j, v := range [...]roworder.Plan{p.OrderPlan(), fixed, free, natural.Plan, tuned.Plan} {
		r, err := q.OrderReferences(v)
		if err != nil {
			return nil, err
		}
		s.Methods[j+4] = Method{r, r, r.Reads(), r.Starts(), r.ReferenceBytes()}
	}
	return s, nil
}
