//go:build arm64 && !purego

package tritcarry

//go:noescape
func nibble28Vectors(z *int8, size int, table *byte) bool

func nibble28OK(z []int8) bool {
	if len(z) == 0 || len(z)%64 != 0 {
		return linear28OK(z)
	}
	return nibble28Vectors(&z[0], len(z), &nibble28Table[0])
}
