//go:build !armprobe

package indexpanel

// All 16-bit lanes fit without saturation. The scalar encoding is a
// linear map, not four independent two's-complement fields.
const linearBias uint64 = 2048 * (1 + 1<<16 + 1<<32 + 1<<48)

type quad [4]int64

func (q quad) lanes() uint64 {
	return uint64(uint16(q[0])) | uint64(uint16(q[1]))<<16 | uint64(uint16(q[2]))<<32 | uint64(uint16(q[3]))<<48
}
func (q quad) linear() int64 { return q[0] + q[1]<<16 + q[2]<<32 + q[3]<<48 }

func roundAdd(a, b uint64, scalar bool) uint64 {
	if scalar {
		return a + b
	}
	const lo = 0x0000ffff0000ffff
	return ((a&lo)+(b&lo))&lo | ((a&^lo)+(b&^lo))&^lo
}

func roundEntry(w []uint32, index int) uint64 {
	return uint64(w[2*index]) | uint64(w[2*index+1])<<32
}
func putRoundEntry(w []uint32, index int, v uint64) {
	w[2*index], w[2*index+1] = uint32(v), uint32(v>>32)
}

func roundBlockGo(w []uint32, seed uint64, deltas []uint64, scalar bool) {
	putRoundEntry(w, 0, seed)
	for j, d := range deltas {
		for i := range 1 << j {
			putRoundEntry(w, (1<<j)+i, roundAdd(roundEntry(w, i), d, scalar))
		}
	}
}

func (p *Rounded) tables(b []int8, w []uint32) {
	u := p.mask
	n, g := len(u.positions), u.groups
	a := 4 * int(u.positions[n-1])
	scalar := p.mode == Linear8
	var root quad
	for c := range 4 {
		root[c] = 16 * int64(b[a+c])
	}
	sum := int64(0)
	at, base := 0, 0
	var deltas [10]uint64
	for j := range g {
		last := j == g-1
		width := (n + j) / g
		free := width - 1
		// T includes the last position even though its bit is implicit.
		// It is zero in P because that position is the anchor itself.
		var t quad
		for h := 0; h < width; h++ {
			k := 4 * int(u.positions[at+h])
			var x quad
			for c := range 4 {
				v := int64(b[k+c]) - int64(b[a+c])
				t[c] += v
				if !last {
					v *= 2
				}
				x[c] = v
			}
			if h < free {
				if scalar {
					deltas[h] = uint64(x.linear())
				} else {
					deltas[h] = x.lanes()
				}
			}
		}
		var seed uint64
		if scalar {
			if last {
				// ceil(L(sum T)/2) belongs to P. floor(L(sum D)/2)
				// is taken just once after applying all signs.
				seed = uint64(root.linear()+((sum+1)>>1)) + linearBias
			} else {
				sum += t.linear()
				seed = uint64(-t.linear())
			}
		} else if last {
			seed = root.lanes()
		} else {
			// Per group, floor(T/2) + ceil((2X-T)/2) == X.
			for c := range 4 {
				root[c] += t[c] >> 1
				t[c] = -t[c]
			}
			seed = t.lanes()
		}
		space := w[2*base : 2*(base+(1<<free))]
		if !roundBlockNative(space, seed, &deltas[0], free, scalar) {
			roundBlockGo(space, seed, deltas[:free], scalar)
		}
		at += width
		base += 1 << free
	}
}

// Pure Go scan and odd tail. Unlike the native loops this uses an
// explicit row count. The same coefficient table covers an odd tail.
func (p *Rounded) scanGo(dst []int32, w []uint32, start int) {
	u := p.mask
	n, g := len(u.positions), u.groups
	s := g - 1
	for i := start; i < len(u.words); i++ {
		pair := p.mode >= Twin8 && i < len(u.words)/2*2
		x := u.words[i]
		index, z, shift := x, int(x>>(32-s)), 0
		if pair {
			both := uint64(u.words[i&^1]) | uint64(u.words[i|1])<<32
			index = uint32(both >> ((i & 1) * (n - g)))
			z = int(both >> (64 - 2*s))
			shift = (i & 1) * s
		}
		switch p.mode {
		case Round8, RDM8:
			z *= 4
		case Twin8:
			if s == 2 {
				z *= 4
			} else {
				z *= 8
			}
		}
		var out quad
		var sum int64
		base := 0
		for j := range g {
			take := (n+j)/g - 1
			row := roundEntry(w, base+int(index&(1<<take-1)))
			base += 1 << take
			index >>= take
			if p.mode == Linear8 {
				if j == s {
					final := row + uint64(sum>>1)
					for c := range 4 {
						out[c] = int64(uint16(final>>(16*c))) - 2048
					}
				} else if z>>(s-1-j)&1 != 0 {
					sum -= int64(row)
				} else {
					sum += int64(row)
				}
			} else {
				for c := range 4 {
					v := int64(int16(row >> (16 * c)))
					if j != s {
						v = (v*int64(p.coeff[z+shift+j]) + 16384) >> 15
					}
					out[c] += v
				}
			}
		}
		for c := range 4 {
			dst[i*4+c] = int32(out[c])
		}
	}
}

func (p *Rounded) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.mask == nil || len(p.mask.words) == 0 || len(dst) != 4*len(p.mask.words) || len(b) != 4*p.mask.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	p.tables(b, w)
	if done := p.scanNative(dst, w); done < len(p.mask.words) {
		p.scanGo(dst, w, done)
	}
	return nil
}
