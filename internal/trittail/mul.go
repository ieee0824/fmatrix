package trittail

// Treat four signed lanes as the integer sum(v[i]*2^(16*i)) mod 2^64.
// Carries and borrows inside an intermediate word are intentional.
func vector(b []int8) uint64 {
	_ = b[3]
	return uint64(b[0]) + uint64(b[1])<<16 + uint64(b[2])<<32 + uint64(b[3])<<48
}

// Bias the sum only at the point of extraction. Each coefficient of
// the product has magnitude <= 127*128, so the digits are unambiguous.
func output(dst []int32, z uint64) {
	z += 0x4000400040004000
	_ = dst[3]
	dst[0] = int32(uint16(z)) - 16384
	dst[1] = int32(uint16(z>>16)) - 16384
	dst[2] = int32(uint16(z>>32)) - 16384
	dst[3] = int32(z>>48) - 16384
}

func get(w []uint32, j int) uint64 {
	return uint64(w[2*j]) | uint64(w[2*j+1])<<32
}

func put(w []uint32, j int, v uint64) {
	w[2*j] = uint32(v)
	w[2*j+1] = uint32(v >> 32)
}

func triple(w []uint32, z, a uint64) {
	_ = w[5]
	put(w, 0, z)
	put(w, 1, z+a)
	put(w, 2, z-a)
}

func nine(w []uint32, z, a, b uint64) {
	_ = w[17]
	triple(w, z, a)
	triple(w[6:], z+b, a)
	triple(w[12:], z-b, a)
}

func twentySeven(w []uint32, z, a, b, c uint64) {
	_ = w[53]
	nine(w, z, a, b)
	nine(w[18:], z+c, a, b)
	nine(w[36:], z-c, a, b)
}

func eightyOne(w []uint32, z, a, b, c, d uint64) {
	_ = w[161]
	twentySeven(w, z, a, b, c)
	twentySeven(w[54:], z+d, a, b, c)
	twentySeven(w[108:], z-d, a, b, c)
}

func ternary(w []uint32, b []int8) {
	x := vector(b)
	if len(b) == 4 {
		triple(w, 0, x)
		return
	}
	y := vector(b[4:])
	if len(b) == 8 {
		nine(w, 0, x, y)
		return
	}
	z := vector(b[8:])
	if len(b) == 12 {
		twentySeven(w, 0, x, y, z)
		return
	}
	t := vector(b[12:])
	eightyOne(w, 0, x, y, z, t)
	if len(b) == 20 {
		u := vector(b[16:])
		eightyOne(w[162:], u, x, y, z, t)
		eightyOne(w[324:], -u, x, y, z, t)
	}
}

func subsets(w []uint32, b []int8, shared bool) {
	if !shared {
		put(w, 0, 0)
	}
	for j := 0; j < len(b)/4; j++ {
		d := vector(b[4*j:])
		h := 1 << j
		for x := range h {
			put(w, h+x, get(w, x)+d)
		}
	}
}

func (p *Plan) build(w []uint32, b []int8, start, n int, mixed bool) {
	offset := 4 * p.width
	raw := b[start*offset : min((start+n)*offset, len(b))]
	if p.mode == masks {
		for j := range n {
			subsets(w[32*j:], raw[16*j:min(16*j+16, len(raw))], false)
		}
		return
	}
	t := n
	if mixed {
		t--
	}
	// Reverse generation overwrites each temporary zero with the previous
	// table's last nonzero selector. True zeros use the bank's first slot.
	for j := t - 1; j >= 0; j-- {
		ternary(w[2*base(p.mode, j):], raw[j*offset:min((j+1)*offset, len(raw))])
	}
	if mixed {
		// The overlapping slot is an arbitrary initial vector. Its value
		// cancels when positive and negative masks are subtracted.
		at := base(p.mode, t-1) + powers[p.width] - 1
		subsets(w[2*at:], raw[t*offset:], true)
	}
}

func simple(dst []int32, b []int8, p *Plan) {
	for i := range p.m {
		row := p.data[i*p.groups : (i+1)*p.groups]
		var z uint64
		for j := range p.k {
			q := int8(row[j/4]<<(6-2*(j&3))) >> 6
			z += uint64(q) * vector(b[4*j:])
		}
		output(dst[4*i:], z)
	}
}

func signed(w []uint32, q byte, base int) uint64 {
	return get(w, base+int(q&15)) - get(w, base+int(q>>4))
}

func fetchFour(w []uint32, d []byte) uint64 {
	var z uint64
	switch len(d) {
	case 7:
		z += get(w, 482+int(d[6]))
		fallthrough
	case 6:
		z += get(w, 241+int(d[5]))
		fallthrough
	case 5:
		z += get(w, 241+int(d[4]))
		fallthrough
	case 4:
		z += get(w, 241+int(d[3]))
		fallthrough
	case 3:
		z += get(w, int(d[2]))
		fallthrough
	case 2:
		z += get(w, int(d[1]))
		fallthrough
	case 1:
		z += get(w, int(d[0]))
	}
	return z
}

func (p *Plan) fetch(w []uint32, d []byte, mixed bool) uint64 {
	var z uint64
	if p.mode == masks {
		for j, q := range d {
			z += signed(w, q, 16*j)
		}
		return z
	}
	if mixed {
		last := len(d) - 1
		z = signed(w, d[last], base(p.mode, last-1)+powers[p.width]-1)
		d = d[:last]
	}
	if p.mode == four {
		return z + fetchFour(w, d)
	}
	for j, q := range d {
		z += get(w, 243*j+int(q))
	}
	return z
}

// Mul4 computes all m by 4 outputs. dst, b and w must not overlap.
// No per-call allocation. w may be nil when WorkLen4() returns zero.
func (p *Plan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m == 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.short(dst, b, 4) {
		return nil
	}
	w = w[:p.WorkLen4()]
	if !p.native(dst, b, w) {
		p.portable(dst, b, w)
	}
	return nil
}

func (p *Plan) portable(dst []int32, b []int8, w []uint32) {
	if p.mode == direct {
		simple(dst, b, p)
		return
	}
	prev := dst[2*p.m:]
	for start := 0; start < p.groups; {
		n, mixed := p.pass(start)
		p.build(w, b, start, n, mixed)
		last := start+n == p.groups
		at := p.m * start
		for i := range p.m {
			z := p.fetch(w, p.data[at:at+n], mixed)
			at += n
			if start != 0 {
				z += uint64(uint32(prev[2*i])) | uint64(uint32(prev[2*i+1]))<<32
			}
			if last {
				output(dst[4*i:], z)
			} else {
				prev[2*i] = int32(z)
				prev[2*i+1] = int32(z >> 32)
			}
		}
		start += n
	}
}
