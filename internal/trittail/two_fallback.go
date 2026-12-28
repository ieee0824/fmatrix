//go:build !arm64 || armprobe || purego

package trittail

func (*Plan) short([]int32, []int8, int) bool                { return false }
func directTwo(dst []int32, data []byte, b []int8, m, k int) { twoScalar(dst, data, b, m, k) }
func (p *Plan) stagedTwo(dst []int32, b []int8, w []uint32)  { p.twoPortable(dst, b, w) }
