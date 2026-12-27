//go:build arm.6 && armprobe && colexprobe && boundaryprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

// The two groups share the exact same product. Only the caller's
// destination stride between repeated calls changes in the RAM probe.
var BoundaryNames = [...]string{
	"dense", "direct", "broom", "half", "long",
	"broom-turn", "half-turn", "long-turn",
}

const BoundaryTurn = 5

func PrepareBoundary(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(BoundaryNames) {
		return nil, indexpanel.ErrShape
	}
	return PrepareColex([...]int{0, 1, 5, 15, 16, 5, 15, 16}[id], a, m, k)
}
