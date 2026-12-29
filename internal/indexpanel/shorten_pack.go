//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe)

package indexpanel

// ShortMode selects the classifier and the representation it must
// reproduce. The first two reproduce peel with intersections, the last
// three produce the ordinary prefix representation without intersections.
type ShortMode uint8

const (
	ShortFlat   ShortMode = iota // pointer-based rollback and intersections
	ShortStream                  // contract at overflow, include intersections
	ShortPlain                   // rollback, prefix terms only
	ShortCodes                   // contract, then recover representatives from final codes
	ShortTrack                   // contract, directly use the tracked representatives
)

func (s *shortBuilder) initial(rows []peelMask, code []byte, w shortWindow) int {
	var seen [256]uint16
	n := 0
	for i := range rows {
		b := w.letter(&rows[i])
		id := seen[b]
		if id == 0 {
			s.row[n] = uint16(i)
			n++
			id = uint16(n)
			seen[b] = id
		}
		code[i] = byte(id - 1)
	}
	return n
}

// Keep the old hash and bounded retry rule as an independent control.
// Read only the words selected by the window, using pointers to rows.
func shortRollback(rows []peelMask, code []byte, w shortWindow) int {
	var slots [1024]uint32
	var parent [256]byte
	n := 0
	for i := range rows {
		prev := code[i]
		b := w.letter(&rows[i])
		key := uint32(prev)<<8 | uint32(b)
		s := (key * 0x9e3779b9) >> 22
		key <<= 16
		remaining := 16
		for {
			v := slots[s]
			if v != 0 && v&0xffff0000 == key {
				code[i] = byte(v - 1)
				break
			}
			if v == 0 && n < 256 {
				parent[n] = prev
				code[i] = byte(n)
				n++
				slots[s] = key | uint32(n)
				break
			}
			remaining--
			if v == 0 || remaining == 0 {
				for h, v := range code[:i] {
					code[h] = parent[v]
				}
				return 0
			}
			s = (s + 1) & 1023
		}
	}
	return n
}

// Every accepted prefix bit has a single value for each ID. Once all
// 256 IDs are taken, determine the first varying bit of the remaining
// suffix with a single scan. Previously used columns may still vary.
func (s *shortBuilder) fixed(rows []peelMask, code []byte, active peelMask, k, start, d int) int {
	var varies peelMask
	n := 0
	for i, p := range code {
		if int(p) == n {
			s.row[p] = uint16(i)
			n++
			continue
		}
		x, y := &rows[i], &rows[s.row[p]]
		varies[0] |= x[0] ^ y[0]
		varies[1] |= x[1] ^ y[1]
		varies[2] |= x[2] ^ y[2]
		varies[3] |= x[3] ^ y[3]
	}
	for d < k {
		j := (start + d) % k
		if active.bit(j)&varies.bit(j) != 0 {
			break
		}
		d++
	}
	return d
}

// Return the length of the accepted cyclic prefix and its exact
// first-occurrence numbering, including inactive columns in the length.
func (s *shortBuilder) classify(rows []peelMask, code []byte, active peelMask, k, start int, mode ShortMode) (int, int) {
	q, d := 1, 0
	for d < k {
		j := (start + d) % k
		if active.bit(j) == 0 {
			d++
			continue
		}
		if q == 256 {
			if mode >= ShortPlain {
				d = s.fixed(rows, code, active, k, start, d)
			}
			break
		}
		w := shortRead(k, j, min(8, k-d), active)
		switch {
		case q == 1:
			q = s.initial(rows, code, w)
		case mode == ShortFlat || mode == ShortPlain:
			if n := shortRollback(rows, code, w); n != 0 {
				q = n
			} else {
				for i := range w.length {
					col := (j + i) % k
					if active.bit(col) == 0 {
						continue
					}
					n := peelRefine(rows, code, col)
					if n == 0 {
						return q, d + i
					}
					q = n
				}
			}
		default:
			var got int
			q, got = s.scan(rows, code, q, w)
			if got < w.length {
				return q, d + got
			}
		}
		d += w.length
	}
	return q, d
}

// Form all intersections first. Use pointers for both passes so that
// indexing one 32-bit word never forces a full row onto the stack.
func shortMeet(rows []peelMask, code []byte, q int, active peelMask) (peelTable, peelMask) {
	terms := make([]peelMask, q)
	for i := range terms {
		terms[i] = active
	}
	for i, id := range code {
		x, y := &rows[i], &terms[id]
		y[0] &= x[0]
		y[1] &= x[1]
		y[2] &= x[2]
		y[3] &= x[3]
	}
	var next peelMask
	for i, id := range code {
		x, y := &rows[i], &terms[id]
		x[0] ^= y[0]
		x[1] ^= y[1]
		x[2] ^= y[2]
		x[3] ^= y[3]
		next[0] |= x[0]
		next[1] |= x[1]
		next[2] |= x[2]
		next[3] |= x[3]
	}
	return peelTable{terms, code}, next
}

// Prefix terms need no row-wise intersection and no residual rewrite.
// Always restrict the representative to the newly accepted columns.
func (s *shortBuilder) take(rows []peelMask, active peelMask, k, start int, mode ShortMode) (peelTable, peelMask) {
	code := make([]byte, len(rows))
	q, d := s.classify(rows, code, active, k, start, mode)
	if mode < ShortPlain {
		return shortMeet(rows, code, q, active)
	}
	var core peelMask
	for i := range d {
		j := (start + i) % k
		if active.bit(j) != 0 {
			core.set(j)
		}
	}
	if mode != ShortTrack {
		n := 0
		for i, u := range code {
			if int(u) == n {
				s.row[n] = uint16(i)
				n++
				if n == q {
					break
				}
			}
		}
	}
	terms := make([]peelMask, q)
	for i := range terms {
		x := &rows[s.row[i]]
		terms[i] = peelMask{x[0] & core[0], x[1] & core[1], x[2] & core[2], x[3] & core[3]}
	}
	return peelTable{terms, code}, pairXor(active, core)
}

// PackShorten is a byte-for-byte control against PackPeel, with the
// panel input packer, the compiled word writer and a bounded classifier.
func PackShorten(a []int8, m, k, start int, mode ShortMode) (*MendWalshPlan, error) {
	if start < 0 || start >= k || mode > ShortTrack {
		return nil, ErrShape
	}
	rows, active, err := panelRows(a, m, k)
	if err != nil {
		return nil, err
	}
	var groups [16]peelTable
	var s shortBuilder
	for j := range k / 8 {
		groups[j], active = s.take(rows, active, k, start, mode)
		if active == (peelMask{}) {
			return jumpEmit(groups[:j+1], m, k)
		}
	}
	return nil, ErrShape
}
