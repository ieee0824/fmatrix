//go:build !armprobe || (arm.6 && armprobe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe && !zeroprobe && !purego)

package indexpanel

import (
	"bytes"

	"fmatrix/internal/arbor"
)

// Compare the new block bridge to the original whole-matrix greedy
// implementation. Shared by the host test and the ARM probe self-check.
func threadCheckPlans() bool {
	var r arbor.Recipe
	check := func(a []int8, hint int) bool {
		m := len(a) / 128
		old, err := PackRibbon(a, m, 128, RibbonGreedy, &r, hint)
		if err != nil {
			return false
		}
		for _, fast := range [2]bool{false, true} {
			p, e := packThread(a, m, 128, &r, hint, fast)
			if e != nil || p.signed != old.signed || p.start != old.start || p.m != old.m ||
				p.mode != old.mode || !bytes.Equal(p.data, old.data) {
				return false
			}
		}
		return true
	}
	// At row 32 a one-row group can become a repeat or a line. Two
	// rows of widths 2 and 6 switch from crossed words to regular tails
	// when a third row follows but a fourth does not.
	raw := make([]int8, 128*543+1)
	for w := 0; w <= 8; w++ {
		for left := 1; left <= 3; left++ {
			a := raw[left&1:][:67*128]
			clear(a)
			terms := 0
			for i := 0; i < 67; i++ {
				k, offset := 11, i%10
				switch {
				case i >= 60:
					k, offset = w, 119
				case i >= 32-left && i < 33:
					k, offset = w, i
				}
				terms += k
				for j := 0; j < k; j++ {
					a[128*i+offset+j] = 1
				}
			}
			if !check(a, terms) {
				return false
			}
			// The first two rows of the crossing group now agree.
			copy(a[32*128:33*128], a[31*128:32*128])
			if !check(a, terms) {
				return false
			}
		}
	}
	// Full-block shortcut, unsigned fallback, and a late invalid row.
	a := raw[:543*128]
	clear(a)
	for i := 0; i < 543; i++ {
		a[128*i+127] = 1
	}
	a[126] = 1
	if !check(a, 544) || !check(a, 0) {
		return false
	}
	a[128*63+127] = -1
	if _, err := PackThreadFast(a, 543, 128, &r, 544); err != ErrShape {
		return false
	}
	a[128*63+127] = 1
	for j := range 128 {
		a[128*510+j] = 1
	}
	if !check(a, -1) {
		return false
	}
	a[len(a)-1] = 2
	if _, err := PackThreadFast(a, 543, 128, &r, 671); err != ErrShape {
		return false
	}
	// 127 valid nested pairs leave the highest logical ID, 254.
	r[0], r[arbor.Header+1] = 127, 1
	for j := 1; j < 127; j++ {
		r[arbor.Header+2*j], r[arbor.Header+2*j+1] = byte(j+1), byte(127+j)
	}
	for j := range a {
		a[j] = 1
	}
	return check(a, 543)
}
