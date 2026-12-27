//go:build arm.6 && armprobe && digitprobe && paintprobe && zerofastprobe && rows23probe && streams23probe && !purego

package method4

import "fmatrix/internal/indexpanel"

var Streams23Names = [...]string{
	"dense", "direct-or-csr", "ell", "raw24", "pred24", "block4", "split4", "orbit19",
	"rowlen", "branch", "swap", "inline4", "byte4", "go-raw", "go-orbit", "go-fold4", "go-fold8",
}

func PrepareStreams23(id int, a []int8, m, k int) (Plan, error) {
	if k != 128 || id < 0 || id >= len(Streams23Names) {
		return nil, indexpanel.ErrShape
	}
	if id < len(Rows23Names) {
		return PrepareRows23(id, a, m, k)
	}
	p, err := indexpanel.PackStream23(a, m, k, indexpanel.Stream23Mode(id-len(Rows23Names)))
	if err != nil {
		return nil, err
	}
	return p, nil
}
