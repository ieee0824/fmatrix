//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/method4"
	"fmatrix/internal/single"
)

// Keep the three-byte CSR assembly control on the M2.
type threeByte struct{ *blockdot.CSR3 }

func (t threeByte) WorkLen4() int { return 0 }
func (t threeByte) Mul4(dst []int32, b []int8, _ []uint32) error {
	return t.CSR3.Mul4(dst, b)
}

func contestMethods(p *problem, dst []int32) []trial {
	if p.count != 1 || p.n != 4 || p.k%4 != 0 {
		panic("contest requires one aligned four-column product")
	}
	var trials []trial
	add := func(name string, q method4.Plan, err error) {
		if err != nil {
			panic(name + ": " + err.Error())
		}
		words := q.WorkLen4()
		w := make([]uint32, words+1)
		run := func() {
			if err := q.Mul4(dst, p.b, w[:words:words]); err != nil {
				panic(err)
			}
		}
		check := func() {
			for i, v := range p.want {
				dst[i] = ^v
			}
			for i := range w {
				w[i] = 0x761ede33
			}
			run()
			if w[words] != 0x761ede33 {
				panic(name + " work buffer overrun")
			}
			verify(p, dst, 0, name)
		}
		trials = append(trials, trial{method: single.Method{Name: name, Run: run}, check: check, left: q.Bytes(), work: 4 * int64(words)})
	}
	for i, name := range method4.Names {
		q, err := method4.Prepare(i, p.a, p.m, p.k)
		add(name, q, err)
	}
	t, err := blockdot.PackCSR3(p.a, p.m, p.k)
	add("csr3", threeByte{t}, err)
	return trials
}
