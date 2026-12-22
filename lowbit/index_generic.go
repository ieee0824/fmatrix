//go:build !arm64 || purego

package lowbit

func (d *indexCursor) decode(out []int8) { d.decodeGo(out) }
