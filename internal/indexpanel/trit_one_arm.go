//go:build arm.6 && !purego && (!armprobe || (onecolprobe && tritprobe && code16probe && statesprobe))

package indexpanel

//go:noescape
func tritRawOneARM(dst *int32, b *int8, left *byte, m int)

func (p *Trit) rawOneNative(dst []int32, b []int8) bool {
	tritRawOneARM(&dst[0], &b[0], &p.data[0], p.m)
	return true
}
