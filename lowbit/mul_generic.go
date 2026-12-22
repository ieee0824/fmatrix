//go:build !arm64 || purego

package lowbit

func (a *Left) native(c []int32, b *Right) int { return 0 }
func vectorSum(x []int8) int32                 { return scalarSum(x) }

// HasDot reports whether the library can use AdvSIMD signed dot products.
func HasDot() bool { return false }
