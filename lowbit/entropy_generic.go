//go:build !arm64 || purego

package lowbit

func (d *ansCursor) decode(out []int8, t *ansTable) { d.decodeGo(out, t) }
