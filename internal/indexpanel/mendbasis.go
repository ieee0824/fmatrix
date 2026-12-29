//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe)

package indexpanel

// mendBasis holds the columns of an observed binary dictionary.
// The row at a later pivot vanishes on all earlier pivots. An
// interpolant is the unique combination agreeing at every pivot.
type mendBasis struct {
	walshBasis
	dual    [8]walshBits
	labelAt [8]byte
	ready   int
}

func mendXor(u, v walshBits) walshBits {
	for i, w := range v {
		u[i] ^= w
	}
	return u
}

func mendBit(x walshBits, i int) uint32 { return x[i>>5] >> (i & 31) & 1 }

// Stop as soon as this word cannot improve the incumbent.
// In particular the slow, portable ARMv6 popcount is unnecessary.
func mendWeight(w walshBits, bound int) int {
	n := 0
	for _, x := range w {
		for x != 0 {
			n++
			if n >= bound {
				return n
			}
			x &= x - 1
		}
	}
	return n
}

func (b *mendBasis) reduce(x walshBits) (byte, walshBits) {
	var t byte
	for j := 0; j < b.n; j++ {
		if mendBit(x, b.pivot[j]) != 0 {
			t |= 1 << j
			x = mendXor(x, b.rows[j])
		}
	}
	return t, x
}

// Dual vector i is the span element whose pivot restriction
// is exactly e_i. Basis extension invalidates the cached dual,
// but never changes the meaning of an emitted column label.
func (b *mendBasis) refresh() {
	if b.ready == b.n {
		return
	}
	for i := 0; i < b.n; i++ {
		var v walshBits
		p := b.pivot[i]
		v[p>>5] = 1 << (p & 31)
		code, remainder := b.reduce(v)
		b.dual[i], b.labelAt[i] = mendXor(v, remainder), code
	}
	b.ready = b.n
}

// Find the nearest span element within distance two, if any.
// Any successful match disagrees on at most two pivot rows,
// hence at most 1 + 8 + 28 combinations need to be tried.
// Ties prefer fewer pivot errors, then ascending pivot indices.
func (b *mendBasis) near(x walshBits) (byte, walshBits, bool) {
	t, r := b.reduce(x)
	count := mendWeight(r, 3)
	if count < 2 {
		return t, r, true
	}
	best, err := t, r
	b.refresh()
	for i := 0; i < b.n; i++ {
		u := mendXor(r, b.dual[i])
		if n := mendWeight(u, count); n < count {
			best, err, count = t^b.labelAt[i], u, n
			if n == 1 {
				return best, err, true
			}
		}
	}
	if count == 2 {
		return best, err, true
	}
	for i := 0; i < b.n; i++ {
		u := mendXor(r, b.dual[i])
		for j := i + 1; j < b.n; j++ {
			e := mendXor(u, b.dual[j])
			if mendWeight(e, 3) == 2 {
				return t ^ b.labelAt[i] ^ b.labelAt[j], e, true
			}
		}
	}
	return t, r, false
}
