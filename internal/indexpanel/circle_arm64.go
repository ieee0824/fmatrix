//go:build !armprobe && !purego

package indexpanel

//go:noescape
func circleFill(out *uint32, ext *int8)

//go:noescape
func circlePack(dst *uint32, cols *byte, control *adjacentConstants, rows int) (ok bool)

func vectorCircle(dst []uint32, cols []byte) bool {
	return circlePack(&dst[0], &cols[0], &adjacentControl, len(cols)/16)
}
