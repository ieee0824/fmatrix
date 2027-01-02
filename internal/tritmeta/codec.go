package tritmeta

// All byte sequences are little endian. "low" is the number of
// physical bytes at one join. Read/write no padding at either end.
func get(b []byte) uint64 {
	var z uint64
	for i := len(b) - 1; i >= 0; i-- {
		z = z<<8 | uint64(b[i])
	}
	return z
}
func put(b []byte, x uint64) {
	for i := range b {
		b[i] = byte(x)
		x >>= 8
	}
}

// Pack encodes Bytes symbols, each in 0..242, and an independent
// label in 0..Labels-1. dst and src can be identical or disjoint.
// Bytes beyond the prefix are left alone.
func (p *Plan) Pack(dst, src []byte, label int) {
	if label < 0 || label >= p.labels {
		panic("tritmeta label")
	}
	n, h := p.n, p.n-p.width
	z := pack(p.tree, dst[:h], src[:n])
	put(dst[h:n], p.radix*uint64(label)+z)
}

func pack(t []join, dst, src []byte) uint64 {
	if len(src) == 1 {
		if src[0] >= alphabet {
			panic("tritmeta symbol")
		}
		return uint64(src[0])
	}
	j := t[0]
	a := int(j.split)
	b, end := a-int(j.left), len(dst)-int(j.low)
	x := pack(t[1:], dst[:b], src[:a])
	y := pack(t[a:], dst[b:end], src[a:])
	z := x*uint64(j.radix) + y
	put(dst[end:], z)
	return z >> (8 * j.low)
}

func (p *Plan) head(src []byte) (int, uint64) {
	z := get(src[p.n-p.width : p.n])
	label := z / p.radix
	if label >= uint64(p.labels) {
		panic("tritmeta invalid label")
	}
	return int(label), z - label*p.radix
}

// Label returns the integer without expanding any of the symbols.
func (p *Plan) Label(src []byte) int {
	h, _ := p.head(src)
	return h
}

// Unpack restores the symbols and returns the integer. Both arrays
// may start at the same address. In that case decode right first.
// As with the input trit tables, the caller supplies valid encodings.
func (p *Plan) Unpack(dst, src []byte) int {
	label, z := p.head(src)
	unpack(p.tree, dst[:p.n], src[:p.n-p.width], z)
	return label
}

func (j join) separate(z uint64, src []byte) (uint64, uint64) {
	v := z<<(8*j.low) | get(src)
	var x uint64
	if v <= 1<<32-1 {
		x = uint64(uint32(v) / j.radix)
	} else {
		x = v / uint64(j.radix)
	}
	return x, v - x*uint64(j.radix)
}

func unpack(t []join, dst, src []byte, z uint64) {
	if len(dst) == 1 {
		if z >= alphabet {
			panic("tritmeta invalid symbol")
		}
		dst[0] = byte(z)
		return
	}
	j := t[0]
	a := int(j.split)
	b, end := a-int(j.left), len(src)-int(j.low)
	x, y := j.separate(z, src[end:])
	unpack(t[a:], dst[a:], src[b:end], y)
	unpack(t[1:], dst[:a], src[:b], x)
}

// At reads a single five-trit symbol. At most one path is decoded.
func (p *Plan) At(src []byte, i int) byte {
	if i < 0 || i >= p.n {
		panic("tritmeta index")
	}
	_, z := p.head(src)
	n, t := p.n, p.tree
	src = src[:n-p.width]
	for n > 1 {
		j := t[0]
		a := int(j.split)
		b, end := a-int(j.left), len(src)-int(j.low)
		x, y := j.separate(z, src[end:])
		if i < a {
			n, t, src, z = a, t[1:], src[:b], x
		} else {
			i -= a
			n, t, src, z = n-a, t[a:], src[b:end], y
		}
	}
	if z >= alphabet {
		panic("tritmeta invalid symbol")
	}
	return byte(z)
}
