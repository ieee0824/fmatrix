//go:build !arm64 || purego

package lowbit

// HasI8MM reports whether tile products may use native matrix instructions.
func HasI8MM() bool { return false }

func (l *TileLeft) nativeTile(c []int32, a, b []int8, sums []int32, strips, stride int) bool {
	return false
}
