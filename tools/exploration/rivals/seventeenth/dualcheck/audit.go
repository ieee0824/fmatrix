package main

import "fmt"

// Hold the width fixed, use a separate label reduction and an
// independent flow algorithm, and reconcile every charged byte.
func init() {
	audit = func(x []int8, m, k, q, unit, c int, p predictor) {
		n := q + (m+q-1)/q
		units, errors := 4+unit*n, 0
		for j := range k {
			u, e := referenceColumn(x, m, k, j, q, c)
			units += u
			errors += e
		}
		actual := p.Bytes() + 4*p.WorkLen4() + (c-3)*p.Corrections()
		if actual != units || errors != p.Corrections() || 4*p.WorkLen4() != (unit-1)*n {
			panic(fmt.Sprintln("dual independent check", m, k, q, unit, c, units, errors, actual, p.Corrections()))
		}
	}
}
