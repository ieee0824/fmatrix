//go:build arm.6 && armprobe && colexprobe && mirrorprobe && shelfprobe && overlayprobe && pascalprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var PascalNames = [...]string{
	"dense", "direct", "lookup", "broom", "half", "long", "over8", "over10", "over12",
	"p2", "p4", "p8", "p16", "mask8", "p8-go", "half-go",
}

type pascalGo struct{ *indexpanel.PascalPlan }

func (p pascalGo) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulGo4(dst, b, w) }

func PreparePascal(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(PascalNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		return PrepareColex([...]int{0, 1, 3, 5, 15, 16}[id], a, m, k)
	}
	if id < 9 {
		return PrepareOverlay(11+2*(id-6), a, m, k)
	}
	if id == 15 {
		return PrepareColex(18, a, m, k)
	}
	mode := [...]indexpanel.PascalMode{indexpanel.Pascal2, indexpanel.Pascal4, indexpanel.Pascal8, indexpanel.Pascal16, indexpanel.PascalMask8, indexpanel.Pascal8}[id-9]
	p, err := indexpanel.PackPascal(a, m, k, mode)
	if err != nil {
		return nil, err
	}
	if id == 14 {
		return pascalGo{p}, nil
	}
	return p, nil
}
