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

// P starts with a biased rounded half of the two complete central
// sums. Extending the subset by one point adds exactly that input.
// Ranks: empty, left-only, right-only, crossing in increasing head span.
func phaseBuildP(w []uint32, b []int8, p phaseLayout) {
	t := phaseGet(w, p.d0) + phaseGet(w, p.d1)
	base := p.outer
	phasePut(w, base, (t+1)>>1+phaseBias)
	for j := range p.left {
		x := phaseInput(b, p.x-p.left+j)
		for m := range 1 << j {
			phasePut(w, base+(1<<j)+m, phaseGet(w, base+m)+x)
		}
	}
	r0 := base + (1 << p.left) - 1
	for j := range p.right {
		x := phaseInput(b, p.x+p.size+j)
		phasePut(w, r0+(1<<j), phaseGet(w, base)+x)
		for m := 1; m < 1<<j; m++ {
			phasePut(w, r0+(1<<j)+m, phaseGet(w, r0+m)+x)
		}
	}
	next := r0 + (1 << p.right)
	k := 24 - p.size
	for h := 1; h < k; h++ {
		for pattern := range 1 << (h - 1) {
			// Use the right-only value already in P, plus the left
			// contribution with its biased empty entry subtracted.
			l := (2*pattern + 1) << (p.left - h)
			delta := phaseGet(w, base+l) - phaseGet(w, base)
			for r := 1; r < 1<<(k-h); r++ {
				phasePut(w, next, phaseGet(w, r0+r)+delta)
				next++
			}
		}
	}
}

func phasePut(w []uint32, i int, x int64) {
	at := i + i/2
	if i&1 == 0 {
		w[at] = uint32(x)
		w[at+1] = w[at+1]&0xffff0000 | uint32(uint16(x>>32))
	} else {
		w[at] = w[at]&0xffff | uint32(x)<<16
		w[at+1] = uint32(x >> 16)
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
	phasePut(w, base, t)
	for j := 0; j < width-1; j++ {
		t = 2 * phaseInput(b, pos+j)
		n := 1 << j
		for k := range n {
			phasePut(w, base+n+k, phaseGet(w, base+k)-t)
		}
	}
}
