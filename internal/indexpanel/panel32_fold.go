//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe)

package indexpanel

import "math/bits"

// Each input bit toggles exactly one output bit, hence the output
// weight never exceeds the input weight. Distinct rotations avoid
// folding aligned copies of a column onto the same output bits.
func panelFold(x *walshBits) uint32 {
	return x[0] ^ bits.RotateLeft32(x[1], 1) ^ bits.RotateLeft32(x[2], 3) ^ bits.RotateLeft32(x[3], 6) ^
		bits.RotateLeft32(x[4], 10) ^ bits.RotateLeft32(x[5], 15) ^ bits.RotateLeft32(x[6], 21) ^ bits.RotateLeft32(x[7], 28)
}

type panelBasis struct {
	mendBasis
	nonpivot [8]uint32
}

// Build the dual column at i from the already-built duals j>i.
// The pivot restriction of rows[i] is zero below i and one at i.
// Record the projected signature AFTER removing this known one.
func (b *panelBasis) prepareDual() {
	if b.ready == b.n {
		return
	}
	for i := b.n - 1; i >= 0; i-- {
		v := b.rows[i]
		label := byte(1 << i)
		for j := i + 1; j < b.n; j++ {
			if mendBit(v, b.pivot[j]) != 0 {
				v = mendXor(v, b.dual[j])
				label ^= b.labelAt[j]
			}
		}
		b.dual[i], b.labelAt[i] = v, label
		p := b.pivot[i]
		v[p>>5] &^= 1 << (p & 31)
		b.nonpivot[i] = panelFold(&v)
	}
	b.ready = b.n
}

// One flipped pivot leaves at most one further error, two leave
// none. The fold is only a necessary test. Verify the complete
// candidate before accepting it, including on signature collisions.
func (b *panelBasis) nearFold(x walshBits) (byte, walshBits, bool) {
	t, r := b.reduce(x)
	count := mendWeight(r, 3)
	if count < 2 {
		return t, r, true
	}
	b.prepareDual()
	f := panelFold(&r)
	best, err := t, r
	for i := 0; i < b.n; i++ {
		d := f ^ b.nonpivot[i]
		if d != 0 && (count == 2 || d&(d-1) != 0) {
			continue
		}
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
		d := f ^ b.nonpivot[i]
		for j := i + 1; j < b.n; j++ {
			if d != b.nonpivot[j] {
				continue
			}
			e := mendXor(mendXor(r, b.dual[i]), b.dual[j])
			if mendWeight(e, 3) == 2 {
				return t ^ b.labelAt[i] ^ b.labelAt[j], e, true
			}
		}
	}
	return t, r, false
}
