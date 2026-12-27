//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && streamprobe))

package method4

import "fmatrix/internal/indexpanel"

// The first six entries have no retagging step. The last ten are
// alternatives for one fixed prediction. Keep the order for both hosts.
const StreamControls = 6

var StreamNames = [...]string{
	"dense", "direct-or-csr", "lut8", "left-r", "left-any", "dual-i",
	"load", "signed", "mask", "atoms",
	"signed-words", "mask-words", "atoms-words",
	"signed-rows", "mask-rows", "atoms-rows",
}

func RewriteStream(id int, z *indexpanel.InsidePlan) (Plan, error) {
	if id < StreamControls || id >= len(StreamNames) {
		return nil, indexpanel.ErrShape
	}
	if id == StreamControls {
		return indexpanel.RecodeStreams(z, indexpanel.StreamLoad, indexpanel.StreamTriples)
	}
	i := id - StreamControls - 1
	return indexpanel.RecodeStreams(z, indexpanel.StreamSigned+indexpanel.StreamLines(i%3), indexpanel.StreamPatches(i/3))
}

func PrepareStream(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(StreamNames) {
		return nil, indexpanel.ErrShape
	}
	if id < StreamControls {
		return PrepareBiaxis([...]int{0, 1, 2, 6, 8, 11}[id], a, m, k)
	}
	z, e := indexpanel.PackDualInside(a, m, k, indexpanel.AxisMin)
	if e != nil {
		return nil, e
	}
	return RewriteStream(id, z)
}
