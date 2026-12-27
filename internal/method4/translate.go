//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && translateprobe))

package method4

import "fmatrix/internal/indexpanel"

var TranslateNames = [...]string{
	"dense", "direct-or-csr", "lut4", "lut8", "split", "work",
	"literal", "forward", "signed", "anchor", "delta", "window", "pair", "blend", "count", "prefix",
	"pair-go", "window-go",
}

type translateGo struct{ *indexpanel.TranslatePlan }

func (p translateGo) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulGo4(dst, b, w) }

func PrepareTranslate(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(TranslateNames) || m <= 0 || m > 65535 || k < 1 || k > 128 || len(a) != m*k {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		return PrepareDigit([...]int{0, 2, 4, 5, 7, 11}[id], a, m, k)
	}
	mode := [...]indexpanel.TranslateMode{
		indexpanel.TranslateLiteral, indexpanel.TranslateForward, indexpanel.TranslateSigned, indexpanel.TranslateAnchor,
		indexpanel.TranslateDelta, indexpanel.TranslateWindow, indexpanel.TranslatePair, indexpanel.TranslateBlend, indexpanel.TranslateCount,
		indexpanel.TranslatePrefix, indexpanel.TranslatePair, indexpanel.TranslateWindow,
	}[id-6]
	p, e := indexpanel.PackTranslated(a, m, k, mode)
	if e != nil {
		return nil, e
	}
	if id >= 16 {
		return translateGo{p}, nil
	}
	return p, nil
}
