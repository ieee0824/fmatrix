//go:build !purego && (!armprobe || translateprobe)

package indexpanel

//go:noescape
func translateARM64(dst *int32, b *int8, code *byte, n int)

func (p *TranslatePlan) nativeTranslate(dst []int32, b []int8) bool {
	translateARM64(&dst[0], &b[0], &p.code[0], len(p.code))
	return true
}
