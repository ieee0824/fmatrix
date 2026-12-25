//go:build armprobe || chainbench

package blockdot

const (
	Paired8      = Right8 + 1
	RightPaired8 = Paired8 + 1
)

// The total shape and distance limits match Base8. For ARMv6 the
// important changes are the joint load of the first position word
// and two weights, then selecting the odd/even bytes via SXTB16.
// The four outer displacements remain individually byte-addressable.
func putShort(out []uint32, x []uint32, mode int) []uint32 {
	if mode < Paired8 {
		return putOctet(out, x, mode == Base8 || mode == Right8)
	}
	_ = x[7]
	_ = out[5]
	u := x[0] >> 20
	out[0] = u<<20 | (x[1]>>20-u)<<14 | (x[3]>>20-u)<<7 | (x[2]>>20 - u)
	out[1] = frameWeights(x[0], x[1])
	out[2] = frameWeights(x[2], x[3])
	out[3] = frameWeights(x[4], x[5])
	out[4] = frameWeights(x[6], x[7])
	out[5] = (x[4]>>20 - u) | (x[5]>>20-u)<<8 | (x[6]>>20-u)<<16 | (x[7]>>20-u)<<24
	return out[6:]
}
