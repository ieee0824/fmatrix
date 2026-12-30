//go:build arm64 && !purego

package tritcarry

//go:noescape
func repair28Vectors(z *int8, blocks int, dst *uint64, table *byte)

// Exactly one output word for each complete 64-byte block.
func repair28Masks(z []int8, out []uint64) {
	if len(out) != 0 {
		_ = z[64*len(out)-1]
		repair28Vectors(&z[0], len(out), &out[0], &scan28Table[0])
	}
}
