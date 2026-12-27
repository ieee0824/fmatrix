//go:build !armprobe || phaseprobe

package indexpanel

// Adjacent 48-bit values occupy three uint32 words. Each fetch uses just
// two aligned words. Even entries use the low 48 bits, odd entries the
// high 48 bits. Neither end of the allocation needs a guard byte.
func phaseGet(w []uint32, i int) int64 {
	at := i + i/2
	v := uint64(w[at]) | uint64(w[at+1])<<32
	return int64(v<<((i&1^1)<<4)) >> 16
}

// Two adjacent 48-bit entries fill three words. A whole pair can be
// written without reading or masking the beginning of a neighboring entry.
func phasePair(out *[3]uint32, a, b uint64) {
	out[0] = uint32(a)
	out[1] = uint32(a>>32)&65535 | uint32(b)<<16
	out[2] = uint32(b >> 16)
}

func phaseDouble(w []uint32, base, n int, delta uint64) {
	// base and n are even, and every source pair precedes all outputs.
	start, size := 3*(base/2), 3*(n/2)
	src, dst := w[start:start+size], w[start+size:start+2*size]
	for j := 0; j < size; j += 3 {
		pair := (*[3]uint32)(src[j:])
		lo, mid, hi := pair[0], pair[1], pair[2]
		// All additions take place modulo 2^48. Bits shifted into the
		// upper sixteen places of a cannot affect the stored result.
		a := uint64(lo) | uint64(mid)<<32
		b := uint64(mid>>16) | uint64(hi)<<16
		phasePair((*[3]uint32)(dst[j:]), a+delta, b+delta)
	}
}

// Generate the powerset of two successive ranges, in mask order. Every
// range pair has at least one bit, so even the first two entries are a
// complete pair. Centers replace each selected input by -2 times itself.
func phaseGroup(w []uint32, b []int8, base int, seed int64,
	left, nleft, right, nright int, center bool) int {
	n := 1
	for i := 0; i < nleft+nright; i++ {
		pos := left + i
		if i >= nleft {
			pos = right + i - nleft
		}
		x := phaseInput(b, pos)
		if center {
			x = -2 * x
		}
		if i == 0 {
			phasePair((*[3]uint32)(w[3*(base/2):]), uint64(seed), uint64(seed+x))
		} else {
			phaseDouble(w, base, n, uint64(x))
		}
		n *= 2
	}
	return n
}

// P starts with a biased rounded half of the two central sums. P
// contains the right-only group, then one group per first left point.
func phaseBuildP(w []uint32, b []int8, p phaseLayout) {
	t := phaseGet(w, p.d0) + phaseGet(w, p.d1)
	seed := (t+1)>>1 + phaseBias
	at := p.outer
	at += phaseGroup(w, b, at, seed, 0, 0, p.x+p.size, p.right, false)
	for h := 1; h <= p.left; h++ {
		v := seed + phaseInput(b, p.x-h)
		at += phaseGroup(w, b, at, v, p.x-h+1, h-1, p.x+p.size, max(0, 24-p.size-h), false)
	}
}

const phaseBias = 2048 * (1 + 1<<12 + 1<<24 + 1<<36)

func phaseInput(b []int8, i int) int64 {
	j := 4 * (i & 127)
	return int64(b[j]) + int64(b[j+1])<<12 + int64(b[j+2])<<24 + int64(b[j+3])<<36
}

// One half table represents all 2^width sign choices: complementing
// every bit negates the value. The omitted bit is always the most significant.
func phaseBuildD(w []uint32, b []int8, i int, stream bool) {
	width, base, pos := rank5Width(i), phaseCenter(i, stream), 128*i/14
	t := phaseInput(b, pos)
	for j := 1; j < width; j++ {
		t += phaseInput(b, pos+j)
	}
	phaseGroup(w, b, base, t, pos, width-1, 0, 0, true)
}
