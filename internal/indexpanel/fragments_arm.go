//go:build arm.6 && armprobe && fragmentprobe && !purego

package indexpanel

func fragmentSource(cols []byte, m, k, d int) (*Bands, error) {
	return PackBands(cols, m, k, d, BandRadius)
}
