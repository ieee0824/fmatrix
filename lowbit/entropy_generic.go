//go:build !arm64 || purego

package lowbit

const defaultStates = 4

func (d *ansCursor) decode(out []int8, t *ansTable) { d.decodeGo(out, t) }
