//go:build arm.6 && armprobe && digitprobe && paintprobe && zerofastprobe && rows23probe && switch23probe && !purego

package method4

import "fmatrix/internal/indexpanel"

var Switch23Names = [...]string{
	"dense", "direct-or-csr", "ell", "raw24", "pred24", "block4",
	"one", "dp32", "dp128", "dp512",
}

func PrepareSwitch23(id int, a []int8, m, k int) (Plan, error) {
	if k != 128 || id < 0 || id >= len(Switch23Names) {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		return PrepareRows23(id, a, m, k)
	}
	p, err := indexpanel.PackSwitch23(a, m, k, indexpanel.Switch23Mode(id-6))
	if err != nil {
		return nil, err
	}
	return p, nil
}
