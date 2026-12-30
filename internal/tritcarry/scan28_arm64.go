//go:build arm64 && !purego

package tritcarry

// The first 32 bytes hold eight rejection bits each. The remaining
// sixteen bytes form the vector lookup for a single bit at x&7.
var scan28Table = func() (t [48]byte) {
	for i, bad := range low28Exception {
		if bad {
			t[i/8] |= 1 << uint(i%8)
		}
	}
	for i := range 8 {
		t[32+i] = 1 << uint(i)
	}
	return t
}()

//go:noescape
func scan28Vectors(z *int8, size int, table *byte) bool

func scan28OK(z []int8) bool {
	if len(z) == 0 || len(z)%64 != 0 {
		return linear28OK(z)
	}
	return scan28Vectors(&z[0], len(z), &scan28Table[0])
}
