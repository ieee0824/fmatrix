//go:build !arm64 || purego

package blockdot

func (p *Patch4) dotCover4(dst []int32, b []int8, buf []uint32) bool { return false }
