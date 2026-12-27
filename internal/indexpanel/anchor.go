//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && anchorprobe)

package indexpanel

// AnchorMode first groups rows by their low byte. The first table is
// required to contain that byte. Further columns can be shared across
// tables, but never within a single row.
type AnchorMode byte

const (
	AnchorFixed AnchorMode = iota
	AnchorFull
	AnchorDense
)

// A rejected fixed partition says nothing about other ways to group
// the rows. Outside the proven regimes the solver reports Unknown.
type AnchorOutcome byte

const (
	AnchorSkipped AnchorOutcome = iota
	AnchorSingle
	AnchorImpossible
	AnchorUnknown
	AnchorSaturated
	AnchorMajority
)

func anchorAnd(x, y peelMask) peelMask {
	return peelMask{x[0] & y[0], x[1] & y[1], x[2] & y[2], x[3] & y[3]}
}

func anchorOr(x, y peelMask) peelMask {
	return peelMask{x[0] | y[0], x[1] | y[1], x[2] | y[2], x[3] | y[3]}
}

func anchorXor(x, y peelMask) peelMask {
	return peelMask{x[0] ^ y[0], x[1] ^ y[1], x[2] ^ y[2], x[3] ^ y[3]}
}

// Assign IDs in prefix order to keep pivot ties independent of row order.
func anchorFirst(rows []peelMask) (peelTable, peelMask) {
	var prototype [256]peelMask
	var index [256]uint16
	for _, row := range rows {
		key := byte(row[0])
		if index[key] == 0 {
			prototype[key] = row
			index[key] = 1
		} else {
			prototype[key] = anchorAnd(prototype[key], row)
		}
	}
	q := 0
	for j, v := range index {
		if v != 0 {
			prototype[q] = prototype[j]
			index[j] = uint16(q)
			q++
		}
	}
	code := make([]byte, len(rows))
	var active peelMask
	for i, row := range rows {
		key := byte(index[byte(row[0])])
		code[i] = key
		rows[i] = anchorXor(row, prototype[key])
		active = anchorOr(active, rows[i])
	}
	return peelTable{prototype[:q], code}, active
}

// A fixed dictionary. Exact comparisons following the hash also make
// adversarial collisions safe. No map allocation is required on ARM.
type anchorDict struct {
	terms [256]peelMask
	slots [512]uint16
	n     int
}

func (d *anchorDict) reset() {
	clear(d.slots[:])
	d.n = 0
}
func (d *anchorDict) lookup(row peelMask, insert bool) int {
	h := (row[0] * 0x9e3779b1) ^ (row[1] * 0x85ebca6b) ^ (row[2] * 0xc2b2ae35) ^ (row[3] * 0x27d4eb2f)
	h = (h ^ (h >> 16)) * 0x9e3779b1 >> 23
	for {
		at := int(d.slots[h]) - 1
		if at < 0 {
			if !insert || d.n == 256 {
				return -1
			}
			d.terms[d.n] = row
			d.n++
			d.slots[h] = uint16(d.n)
			return d.n - 1
		}
		if d.terms[at] == row {
			return at
		}
		h = (h + 1) & 511
	}
}

// One self-link terminates each list, so all 65536 possible uint16
// indices are usable, even when every row is distinct.
type anchorLists struct {
	rows []peelMask
	pred []uint16
	head [256]int
}

func (s *anchorLists) link(rows []peelMask, code []byte) {
	s.rows = rows
	s.pred = make([]uint16, len(rows))
	for i, g := range code {
		j := s.head[g] - 1
		if j < 0 {
			j = i
		}
		s.pred[i] = uint16(j)
		s.head[g] = i + 1
	}
}

func (s *anchorLists) gather(g int, d *anchorDict) bool {
	d.reset()
	i := s.head[g] - 1
	for {
		if d.lookup(s.rows[i], true) < 0 {
			return false
		}
		next := int(s.pred[i])
		if next == i {
			return true
		}
		i = next
	}
}

func anchorLess(x, y peelMask) bool {
	if a, b := x.width(), y.width(); a != b {
		return a < b
	}
	for j := 3; j >= 0; j-- {
		if x[j] != y[j] {
			return x[j] < y[j]
		}
	}
	return false
}

// Each word in the reference dictionary votes for exactly one possible
// shift and one residual. A full vote is both necessary and sufficient.
func anchorVote(p, d *anchorDict, common peelMask) (peelMask, bool) {
	zero := true
	for _, x := range d.terms[:d.n] {
		if p.lookup(x, false) < 0 {
			zero = false
			break
		}
	}
	if zero {
		return peelMask{}, true
	}
	var shifts anchorDict
	var votes [256]uint16
	var best peelMask
	ok := false
	for _, x := range p.terms[:p.n] {
		t := anchorAnd(x, common)
		// All residuals have zero first byte by construction.
		if d.lookup(anchorXor(x, t), false) < 0 {
			continue
		}
		j := shifts.lookup(t, true)
		votes[j]++
		if int(votes[j]) == d.n && (!ok || anchorLess(t, best)) {
			best, ok = t, true
		}
	}
	return best, ok
}

// Cancellation finds the only possible strict majority of a projection.
// When it does not exist the candidate is arbitrary. The final dictionary
// size and disjointness are checked before committing any change.
func anchorCandidate(keys []peelMask, mask peelMask) (v peelMask) {
	n := 0
	for _, x := range keys {
		y := anchorAnd(x, mask)
		if n == 0 {
			v = y
			n = 1
		} else if y == v {
			n++
		} else {
			n--
		}
	}
	return v
}

func anchorSolve(first *peelTable, rows []peelMask, mode AnchorMode) (peelTable, AnchorOutcome) {
	empty := peelTable{}
	var lists anchorLists
	lists.link(rows, first.code)
	var p, d anchorDict
	pivot, least := 0, 256
	for g := range first.terms {
		if !lists.gather(g, &d) {
			return empty, AnchorImpossible
		}
		least = min(least, d.n)
		if d.n > p.n {
			pivot = g
			p = d
		}
	}
	majority := mode == AnchorDense && 2*least > 512-p.n
	if !majority && p.n < 256 {
		return empty, AnchorUnknown
	}
	var shift [256]peelMask
	var shared peelMask
	status := AnchorSaturated
	for g, a := range first.terms {
		if g == pivot {
			continue
		}
		if !lists.gather(g, &d) {
			return empty, AnchorImpossible
		}
		if majority {
			shift[g] = anchorCandidate(p.terms[:p.n], a)
			shared = anchorOr(shared, anchorCandidate(d.terms[:d.n], first.terms[pivot]))
		} else {
			v, ok := anchorVote(&p, &d, a)
			if !ok {
				return empty, AnchorImpossible
			}
			shift[g] = v
		}
	}
	if majority {
		status = AnchorMajority
		for g, a := range first.terms {
			shift[g] = anchorOr(shift[g], anchorAnd(a, shared))
		}
	}
	for g, a := range first.terms {
		if shift[g][0]&255 != 0 || anchorAnd(shift[g], a) != shift[g] {
			return empty, AnchorImpossible
		}
	}
	// Form a union in row order. Do not modify the original intersection
	// tables before the last entry is known to fit in a byte.
	d.reset()
	code := make([]byte, len(rows))
	for i, x := range rows {
		key := d.lookup(anchorOr(x, shift[first.code[i]]), true)
		if key < 0 {
			return empty, AnchorImpossible
		}
		code[i] = byte(key)
	}
	for g, a := range first.terms {
		first.terms[g] = anchorXor(a, shift[g])
	}
	return peelTable{d.terms[:d.n], code}, status
}

// PackAnchor always returns an exact product on valid binary input.
// When the fixed grouping is impossible or unclassified, it retains the
// first intersections and peels the remainder in at most 15 more tables.
func PackAnchor(a []int8, m, k int, mode AnchorMode) (*BitCutPlan, AnchorOutcome, error) {
	if mode > AnchorDense {
		return nil, AnchorSkipped, ErrShape
	}
	rows, _, err := peelRows(a, m, k)
	if err != nil {
		return nil, AnchorSkipped, err
	}
	var tables [16]peelTable
	first, active := anchorFirst(rows)
	tables[0] = first
	status := AnchorSkipped
	n := 1
	if active == (peelMask{}) {
		status = AnchorSingle
	} else if mode != AnchorFixed {
		var second peelTable
		second, status = anchorSolve(&tables[0], rows, mode)
		if status == AnchorSaturated || status == AnchorMajority {
			tables[1] = second
			n = 2
			active = peelMask{}
		}
	}
	for active != (peelMask{}) && n < k/8 {
		tables[n], active = peelTake(rows, active, k, 0, true)
		n++
	}
	if active != (peelMask{}) {
		return nil, status, ErrShape
	}
	p, err := emitPeel(tables[:n], m, k)
	return p, status, err
}
