//go:build !armprobe && (purego || !arm64)

package indexpanel

func (q *QuartetLookup) vector(dst *CircleFour, cols []byte) bool { return q.scalar(dst, cols) }
