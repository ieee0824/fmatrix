//go:build arm.6 && armprobe && onecolprobe && tritprobe && fiveprobe && !purego

package method4

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/tritfew"
)

var GuardcolNames = [...]string{"dense", "raw", "one", "fewopt", "pick", "sample", "guard", "census"}

func PrepareGuardcol(id int, a []int8, m, k int) (Plan, error) {
	if k != 128 || m < 1 || m > 4096 || len(a) != 128*m || id < 0 || id >= len(GuardcolNames) {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0, 1, 2:
		return PrepareOnecol(id, a, m, k)
	case 3, 4, 5:
		return PrepareOnecol(id+1, a, m, k)
	}
	var p tritfew.Reader
	var err error
	if id == 6 {
		p, err = tritfew.Guard(a, m)
	} else {
		p, err = tritfew.Census(a, m)
	}
	if err != nil {
		return nil, err
	}
	return &onecol{p, m}, nil
}
