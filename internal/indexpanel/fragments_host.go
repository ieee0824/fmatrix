//go:build !armprobe

package indexpanel

func fragmentSource(cols []byte, m, k, d int) (*Bands, error) { return PackRadiusVector(cols, m, k, d) }
