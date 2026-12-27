//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && duoprobe && anchorprobe && tagsprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var TagsNames = [...]string{
	"fixed8", "dense", "tag", "live", "tag-issue", "live-issue", "tag-early", "live-early", "select",
}

func PrepareTags(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(TagsNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	var p *indexpanel.BitCutPlan
	var err error
	switch id {
	case 0, 1:
		mode := [...]indexpanel.AnchorMode{indexpanel.AnchorFixed, indexpanel.AnchorDense}[id]
		p, _, err = indexpanel.PackAnchor(a, m, k, mode)
	case 3, 5, 7:
		p, err = indexpanel.PackSuffixes(a, m, k, indexpanel.SuffixLive)
	default:
		p, _, err = indexpanel.PackTags(a, m, k, id == 8)
	}
	if err != nil {
		return nil, err
	}
	if id < 4 || (p.Groups() != 2 && p.Groups() != 4) {
		return p, nil
	}
	mode := indexpanel.DuoEarly
	if id <= 5 {
		mode = indexpanel.DuoIssue
	}
	q, err := indexpanel.PackDuo(p, mode)
	if err != nil {
		return nil, err
	}
	return q, nil
}
