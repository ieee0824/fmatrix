//go:build !armprobe && (purego || !arm64)

package indexpanel

func PackRadiusVector(cols []byte, m, k, d int) (*Bands, error) {
	return PackBands(cols, m, k, d, BandRadius)
}
func bandFillWide(*uint32, *int8, *byte, int) { panic("no wide band kernel") }
