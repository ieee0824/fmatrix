//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe)

package indexpanel

import "encoding/binary"

// MendWalshPlan corrects individual bit flips of otherwise dense
// dictionary columns. The payload adds one count of subtractions per
// table, followed by two bytes for each subtraction. All positive
// additions and the unmodified row reader use the FoundWalsh format.
type MendWalshPlan struct{ FoundWalshPlan }

type mendPart struct {
	walshPart
	down  [128 * walshRare]walshEntry
	ndown int
}

func (p *mendPart) discoverAt(terms []peelMask, k, start int) bool {
	var b mendBasis
	for step := range k {
		col := start + step
		if col >= k {
			col -= k
		}
		var x walshBits
		for i, w := range terms {
			x[i>>5] |= w.bit(col) << (i & 31)
		}
		code, e, ok := b.near(x)
		if !ok {
			// e is the residual after eliminating the old pivots.
			// Make it the next basis vector. This does not change
			// any previous representation.
			if b.n == 8 {
				return false
			}
			pos := e.first()
			b.rows[b.n], b.pivot[b.n] = e, pos
			code |= 1 << b.n
			b.n++
		} else {
			for j := e.first(); j >= 0; j = e.first() {
				entry := walshEntry{byte(j), byte(col)}
				if mendBit(x, j) == 1 {
					p.extra[p.nextra] = entry
					p.nextra++
				} else {
					p.down[p.ndown] = entry
					p.ndown++
				}
				e[j>>5] &^= 1 << (j & 31)
			}
		}
		if code != 0 {
			p.full[p.nfull] = walshEntry{code, byte(col)}
			p.nfull++
		}
	}
	p.assignKeys(&b.walshBasis, len(terms))
	for i := 0; i < p.ndown; i++ {
		p.down[i].index = p.keys[p.down[i].index]
	}
	return true
}

func (p *mendPart) size() int { return 2 + 2*p.ndown + p.walshPart.size() }

func (p *mendPart) encode(z []byte) {
	binary.LittleEndian.PutUint16(z, uint16(p.ndown))
	z = z[2:]
	for _, v := range p.down[:p.ndown] {
		z[0], z[1] = v.index, v.col
		z = z[2:]
	}
	p.walshPart.encode(z)
}

// PackMendWalsh visits the columns in the order used to split rows.
// The nearest-column guarantee holds with the basis at that step.
// The resulting greedy choice need not be the globally best basis.
func PackMendWalsh(a []int8, m, k, start int) (*MendWalshPlan, error) {
	if start < 0 || start >= k {
		return nil, ErrShape
	}
	var groups [16]peelTable
	n, err := peelGroups(a, m, k, start, true, &groups)
	if err != nil {
		return nil, err
	}
	var parts [2]mendPart
	p := &MendWalshPlan{FoundWalshPlan: FoundWalshPlan{m: m, k: k}}
	if n != 2 || !parts[0].discoverAt(groups[0].terms, k, start) ||
		!parts[1].discoverAt(groups[1].terms, k, start) {
		p.ordinary, err = emitPeel(groups[:n], m, k)
		if err != nil {
			return nil, err
		}
		return p, nil
	}
	at := 2 * m
	p.data = make([]byte, at+parts[0].size()+parts[1].size())
	for j := range parts {
		part := &parts[j]
		next := at + part.size()
		part.encode(p.data[at:next])
		for i, key := range groups[j].code {
			p.data[2*i+j] = part.keys[key]
		}
		at = next
	}
	return p, nil
}

func mendTable(w []uint32, b []int8, z []byte, scalar bool) []byte {
	n := int(binary.LittleEndian.Uint16(z))
	z = z[2:]
	down := z[:2*n]
	tail := foundTable(w, b, z[2*n:], scalar)
	// Duplicate copies must precede all corrections, including a
	// subtraction that is unique to the owner of a shared coordinate.
	if n > 0 && (scalar || !mendSubtractNative(w, b, down, n)) {
		for len(down) != 0 {
			v := b[4*int(down[1]):][:4]
			// Widen before negating so -128 becomes +128.
			y := quad{-int64(v[0]), -int64(v[1]), -int64(v[2]), -int64(v[3])}
			gridIncrease(w, int(down[0]), y.lanes())
			down = down[2:]
		}
	}
	return tail
}

func (p *MendWalshPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.ordinary != nil {
		return p.ordinary.Mul4(dst, b, w)
	}
	z := mendTable(w[:512], b, p.data[2*p.m:], p.scalar)
	mendTable(w[512:1024], b, z, p.scalar)
	return p.scan(dst, w)
}

// PackMendScalar keeps the transform and row reader, and uses
// Go loops for both signs of dictionary corrections.
func PackMendScalar(a []int8, m, k, start int) (*MendWalshPlan, error) {
	p, err := PackMendWalsh(a, m, k, start)
	if err == nil {
		p.scalar = true
	}
	return p, err
}
