//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && duoprobe && anchorprobe && tagsprobe && votesprobe && pathsprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var PathsNames = [...]string{
	"direct-or-csr", "tag", "tag-early", "live-early", "select",
	"zero-early", "one-early", "seven", "seven-early", "safe",
}

func PreparePaths(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(PathsNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id == 0 {
		return PreparePeel(0, a, m, k)
	}
	if id <= 4 {
		return PrepareTags([...]int{0, 2, 6, 7, 8}[id], a, m, k)
	}
	mode := indexpanel.DuoEarly
	if id == 7 {
		mode = indexpanel.DuoBase
	}
	limit := [...]int{0, 1, 7, 7, 7}[id-5]
	plan, _, err := indexpanel.PackPathTags(a, m, k, limit, mode)
	if err != nil {
		return nil, err
	}
	if plan != nil {
		return plan, nil
	}
	if id == 9 {
		return PrepareTags(7, a, m, k)
	}
	base, _, err := indexpanel.PackAnchor(a, m, k, indexpanel.AnchorFixed)
	if err != nil {
		return nil, err
	}
	if mode != indexpanel.DuoEarly || (base.Groups() != 2 && base.Groups() != 4) {
		return base, nil
	}
	p, err := indexpanel.PackDuo(base, mode)
	if err != nil {
		return nil, err
	}
	return p, nil
}
