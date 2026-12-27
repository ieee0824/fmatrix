//go:build armprobe && arm && arm.6 && zerofastprobe && paintprobe && digitprobe && rows23probe && !purego

package method4

import "fmatrix/internal/indexpanel"

var Rows23Names = [...]string{
	"dense", "direct-or-csr", "ell", "raw24", "pred24", "block4", "split4", "orbit19",
}

func PrepareRows23(id int, a []int8, m, k int) (Plan, error) {
	if k != 128 || id < 0 || id >= len(Rows23Names) {
		return nil, indexpanel.ErrShape
	}
	if id < 2 {
		return PreparePaint(id, a, m, k)
	}
	p, err := indexpanel.PackRows23(a, m, k, indexpanel.Rows23Mode(id-2))
	if err != nil {
		return nil, err
	}
	return p, nil
}
