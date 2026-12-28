//go:build !arm64 || armprobe || purego

package trittail

func (p *Plan) native([]int32, []int8, []uint32) bool { return false }
