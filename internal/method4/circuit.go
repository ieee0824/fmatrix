//go:build arm.6 && armprobe && turnsprobe && overlapprobe && circuitprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var CircuitNames = [...]string{"dense", "direct-or-csr", "index", "tuned", "stagger", "last", "tail", "both", "lead4", "chain", "ring", "pipe"}

func PrepareCircuit(id int, a []int8, m, k int) (Plan, error) {
	if k != 128 || id < 0 || id >= len(CircuitNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 4 {
		return PrepareOverlap([...]int{0, 1, 4, 10}[id], a, m, k)
	}
	p, e := indexpanel.PackCircuit(a, m, k, indexpanel.CircuitMode(id-4))
	if e != nil {
		return nil, e
	}
	return p, nil
}
