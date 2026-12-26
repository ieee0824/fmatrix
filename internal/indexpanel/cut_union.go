//go:build !armprobe || cutsprobe

package indexpanel

// Re-root at a centroid and assign depth-first numbers. Every non-root
// subtree has size <=64. A set of exactly 64 can occur only once.
func (t *cutTree) centred() (cutTree, [128]byte) {
	var links [128]cutMask
	var size [128]int
	for i := t.k - 1; i > 0; i-- {
		p := int(t.parent[i])
		links[p].toggle(i)
		links[i].toggle(p)
		size[i]++
		size[p] += size[i]
	}
	root := 0
	for i := 1; i < t.k; i++ {
		if size[i] > t.k/2 {
			root = i
		}
	}
	var out cutTree
	var end [128]byte
	var walk func(i, prev int, p byte)
	walk = func(i, prev int, p byte) {
		at := out.k
		out.k++
		out.col[at], out.parent[at] = t.col[i], p
		for v := links[i]; v != (cutMask{}); {
			j := v.pop()
			if j != prev {
				walk(j, i, byte(at))
			}
		}
		end[at] = byte(out.k - 1)
	}
	walk(root, -1, 0)
	// +8192 would overflow a signed 14-bit lane. Complement the
	// whole mask only for the unique all-negative 64-column side.
	// The tree and all support tests are invariant to this change.
	for i := 1; i < t.k; i++ {
		if int(end[i])+1-i != 64 {
			continue
		}
		all := true
		for _, c := range out.col[i : i+64] {
			if c < 128 {
				all = false
				break
			}
		}
		if all {
			for j := range out.k {
				out.col[j] ^= 128
			}
		}
		break
	}
	return out, end
}

// Order both endpoints by polarity. Positive terms are in ascending
// order; a negative edge must have a preceding positive ancestor.
func cutTriple(pos, neg []byte, pol byte) [3]byte {
	var a, b, c byte
	switch len(neg) {
	case 2:
		a, b, c = neg[0], pos[0], neg[1]
	case 1:
		a, b = pos[0], neg[0]
		if len(pos) > 1 {
			c = pos[1]
		}
	default:
		switch len(pos) {
		case 0:
			if pol != 0 {
				c = 255
			}
		case 1:
			a = pos[0]
		case 2:
			a, c = pos[0], pos[1]
		case 3:
			a, b, c = pos[0], pos[1], pos[2]
			if a < b {
				a, b = b, a
			}
			if c < b {
				c, b = b, c
			}
		}
	}
	if (a < c) != (pol != 0) {
		a, c = c, a
	}
	return [3]byte{a, b, c}
}

func (t *cutTree) unionData(a []int8, m int) []byte {
	z, end := t.centred()
	var slot [128]byte
	next := 128
	for i, e := range end {
		if i > 0 && i == int(e) {
			slot[i] = e
		} else {
			slot[i] = byte(next)
			next++
		}
	}
	data := make([]byte, 1+384+3*m)
	data[0] = cutMerged<<4 | 3
	copy(data[1:129], z.col[:])
	copy(data[129:257], z.parent[:])
	copy(data[257:385], end[:])
	var row [128]byte
	for i := range m {
		raw := a[i*128 : (i+1)*128]
		ones := 0
		for j, c := range z.col {
			row[j] = byte(raw[c&127]) ^ (c >> 7)
			ones += int(row[j])
		}
		var pos, neg [3]byte
		plus, minus := 0, 0
		pol := row[0]
		if ones <= 3 || ones >= 125 {
			pol = 0
			if ones >= 125 {
				pol = 1
			}
			for j, x := range row {
				if x != pol {
					pos[plus] = slot[j]
					plus++
				}
			}
		} else {
			for j := 1; j < 128; j++ {
				if row[j] == row[z.parent[j]] {
					continue
				}
				if plus+minus == 3 {
					return nil
				}
				if row[j] != pol {
					pos[plus] = byte(j)
					plus++
				} else {
					neg[minus] = byte(j)
					minus++
				}
			}
		}
		*(*[3]byte)(data[385+3*i:]) = cutTriple(pos[:plus], neg[:minus], pol)
	}
	return data
}

const cutTagMask = uint64(0xc000c000c000c000)

func cutTag(x byte) uint64 {
	return (uint64(x) * (1<<14 | 1<<28 | 1<<42 | 1<<56)) & cutTagMask
}
func cutUntag(x uint64) uint64 {
	s := x & 0x2000200020002000
	return (x &^ cutTagMask) | s<<1 | s<<2
}

func (p *CutPlan) mulUnion(dst []int32, b []int8, w []uint32, cols, parents []byte, native bool) error {
	end := p.data[257:385]
	var zero uint64
	next := 128
	for i, c := range cols {
		v := codeInput(b, int(c&127), false)
		if c >= 128 {
			zero = roundAdd(zero, v, false)
			v = cutNeg(v)
		}
		putRoundEntry(w, i, v)
		if i == 0 || int(end[i]) != i {
			putRoundEntry(w, next, v&^cutTagMask)
			next++
		}
	}
	for i := 127; i > 0; i-- {
		parent := int(parents[i])
		v := roundEntry(w, i)
		putRoundEntry(w, parent, roundAdd(roundEntry(w, parent), v, false))
		putRoundEntry(w, i, v&^cutTagMask|cutTag(end[i]))
	}
	putRoundEntry(w, 256, zero)
	putRoundEntry(w, 257, roundAdd(zero, roundEntry(w, 0), false))
	putRoundEntry(w, 0, 0)
	putRoundEntry(w, 255, 0)
	rows := p.data[385:]
	if !native || !cutNativeTriple(dst, w, rows, true) {
		cutTripleGo(dst, w, rows, true)
	}
	return nil
}

func cutTripleGo(dst []int32, w []uint32, rows []byte, tagged bool) {
	for i := 0; i < len(dst); i += 4 {
		a, b, c := rows[0], rows[1], rows[2]
		x, y, z := roundEntry(w, int(a)), roundEntry(w, int(b)), roundEntry(w, int(c))
		if tagged {
			lo, hi := min(a, c), max(a, c)
			minusTwo := b < lo && y&cutTagMask >= cutTag(hi)
			x, y, z = cutUntag(x), cutUntag(y), cutUntag(z)
			if minusTwo {
				x, z = cutNeg(x), cutNeg(z)
			} else if b > lo {
				y = cutNeg(y)
			}
		}
		sum := roundAdd(roundAdd(x, y, false), z, false)
		if a < c {
			sum = roundAdd(roundEntry(w, 257), cutNeg(sum), false)
		} else {
			sum = roundAdd(roundEntry(w, 256), sum, false)
		}
		projectStore(dst[i:], sum)
		rows = rows[3:]
	}
}
