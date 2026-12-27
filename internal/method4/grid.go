//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var GridNames = [...]string{"direct-or-csr", "fast4", "rot8", "live", "long", "prefix0", "prefix16", "peel0", "peel16", "raw4", "known2", "walsh2"}

func PrepareGrid(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(GridNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 9 {
		return PreparePeel([...]int{0, 1, 2, 4, 5, 6, 7, 8, 9}[id], a, m, k)
	}
	if id == 11 {
		p, err := indexpanel.PackGridWalsh(a, m)
		if err != nil {
			return nil, err
		}
		return p, nil
	}
	p, err := indexpanel.PackGrid(a, m, id == 9)
	if err != nil {
		return nil, err
	}
	return p, nil
}
