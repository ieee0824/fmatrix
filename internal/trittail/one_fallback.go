//go:build !arm64 || armprobe || purego

package trittail

func directOne(dst []int32, data []byte, b []int8, m, k int) {
	oneScalar(dst, data, b, m, k)
}

func (p *Plan) stagedOne(dst []int32, b []int8, w []int16) {
	p.onePortable(dst, b, w)
}
