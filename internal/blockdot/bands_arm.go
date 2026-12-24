//go:build arm.6 && !purego

package blockdot

//go:noescape
func gatherBytes(x *int8, indices, buf *uint32, blocks int)

//go:noescape
func gatherSigned(x *int8, indices, buf *uint32, blocks int) int32

func productBand(a *Bands, dst []int32, x []int8, buf, indices []uint32, w, at int) {
	if a.signed {
		bias := -8 * gatherSigned(&x[0], &indices[0], &buf[0], w)
		for i := range dst {
			dst[i] = uniformRow(&a.words[at], &buf[0], w, bias)
			at += 8 * w
		}
		return
	}
	gatherBytes(&x[0], &indices[0], &buf[0], w)
	for i := range dst {
		dst[i] = naturalRow(&a.raw[at], &buf[0], w)
		at += Width * w
	}
}
