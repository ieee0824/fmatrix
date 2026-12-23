package worddot

// PackExcept also remembers the row attaining each strict maximum and
// its runner-up. A single deletion that changes any bound must be one
// of these rows. At most 2^w+1 candidates per panel need to be tried.
func PackExcept(a []int8, m, k, w, q int) (*Planes, error) {
	return packCentered(a, m, k, w, q, oneException)
}

// Zero is a tie; indices are stored one-based. The old maximum is
// maintained separately by the ordinary threshold collector.
func (l *Planes) promote(slot, row int, old, v uint16) {
	if v > old {
		l.next[slot] = old
		l.winner[slot] = int32(row + 1)
	} else {
		l.next[slot] = max(l.next[slot], v)
		if old == v {
			l.winner[slot] = 0
		}
	}
}

// Fill a temporary per-panel rule after one deletion. Never mutate the
// shared, packed left operand, even on an unsuccessful search.
func without(a allowance, levels []byte, owner []int32, next []uint16, drop int32) allowance {
	copy(levels, a.levels)
	a.levels = levels
	if owner[0] == drop {
		a.pos = next[0]
	}
	if owner[1] == drop {
		a.neg = next[1]
	}
	for i, u := range owner[2:] {
		if u == drop {
			levels[i] = byte(next[i+2])
		}
	}
	return a
}

func (l *Planes) tryExcept(x []int8, n, j, start, end int, a allowance) (four, bool) {
	width := len(a.levels) + 2
	lo := (start / l.panel) * width
	owner := l.winner[lo : lo+width]
	next := l.next[lo : lo+width]
	var buf [15]byte
	for i, r := range owner {
		if r == 0 {
			continue
		}
		seen := false
		for _, v := range owner[:i] {
			if v == r {
				seen = true
				break
			}
		}
		if seen {
			continue
		}
		b := without(a, buf[:width-2], owner, next, r)
		if f, ok := l.checkFour(x, n, j, start, end, Budget, b); ok {
			f.except = int(r)
			return f, true
		}
	}
	return four{}, false
}

// Evaluate the one skipped row directly from the packed bit planes.
// No table, dense copy or original left data is required.
func (l *Planes) directRow(dst []int32, x []int8, n, j, start, end, offset int) {
	var a, b, c, d int32
	for base := start; base < end; base += 8 {
		planes := l.data[offset : offset+l.w]
		for h := range min(8, end-base) {
			v := -int32(planes[l.w-1] >> h & 1)
			for z := l.w - 2; z >= 0; z-- {
				v = v*2 + int32(planes[z]>>h&1)
			}
			at := (base+h)*n + j
			y := x[at : at+4]
			a += v * int32(y[0])
			b += v * int32(y[1])
			c += v * int32(y[2])
			d += v * int32(y[3])
		}
		offset += l.w
	}
	if start != 0 {
		a += dst[0]
		b += dst[1]
		c += dst[2]
		d += dst[3]
	}
	dst[0], dst[1], dst[2], dst[3] = a, b, c, d
}
