//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var MarginNames = [...]string{"raw4", "peel16", "known2", "walsh2"}

func PrepareMargin(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(MarginNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	return PrepareGrid([...]int{9, 8, 10, 11}[id], a, m, k)
}
