package coindex

import "math/bits"

// FrontierStats separates the initial scan of each singleton and pair
// from costly projections of width three and up. Counts include failed
// projections up to and including the row which introduced value 257.
type FrontierStats struct {
	SingleRows, PairRows                  uint64
	Passes, Queries, Accepted, Derived    int
	RawRows, Reprojected, ExtensionChecks uint64
	States, Edges                         int
}

// A 128-column binary panel fits in four words. All comparisons use
// all selected bytes, even when two projected words hash to the same slot.
type rowKey [4]uint32

func maskKey(part int) (out rowKey) {
	for part != 0 {
		j := bits.TrailingZeros(uint(part))
		out[j>>2] |= 255 << ((j & 3) * 8)
		part &= part - 1
	}
	return out
}

func (x rowKey) project(mask rowKey) rowKey {
	return rowKey{x[0] & mask[0], x[1] & mask[1], x[2] & mask[2], x[3] & mask[3]}
}

func (x rowKey) hash() uint32 {
	h := x[0] ^ bits.RotateLeft32(x[1], 7) ^ bits.RotateLeft32(x[2], 13) ^ bits.RotateLeft32(x[3], 23)
	return h * 0x9e3779b1 >> 23
}

type frontier struct {
	wideCore
	log    FrontierStats
	packed []rowKey
	order  [16]int
	full   int
	// Reuse one set of representative rows for all depths.
	reps  [256]rowKey
	slots [512]uint16
}

func (s *frontier) reject(part int) {
	s.cells[part] = 257
	for r := s.full ^ part; r != 0; r &= r - 1 {
		child := part | (r & -r)
		if s.cells[child] == 0 {
			s.reject(child)
		}
	}
}

func (s *frontier) small() {
	s.full = (1 << s.n) - 1
	s.cells[0] = 1
	s.packed = make([]rowKey, s.m)
	var counts [16][256]bool
	for i := range s.packed {
		var x rowKey
		for j, v := range s.rows[i*s.n : (i+1)*s.n] {
			x[j>>2] |= uint32(v) << ((j & 3) * 8)
			if !counts[j][v] {
				counts[j][v] = true
				s.cells[1<<j]++
			}
		}
		s.packed[i] = x
	}
	s.log.SingleRows = uint64(len(s.rows))
	s.smallPairs()
	// Order by sum(floor(256*Qij/Qj)), with saturated pair sizes.
	var scores [16]int
	for i := range s.n {
		for j := range s.n {
			if i != j {
				scores[i] += 256 * int(s.cells[1<<i|1<<j]) / int(s.cells[1<<j])
			}
		}
		p := i
		for p > 0 && scores[s.order[p-1]] < scores[i] {
			s.order[p] = s.order[p-1]
			p--
		}
		s.order[p] = i
	}
}

func (s *frontier) smallPairs() {
	var seen [2048]uint32
	for j := 1; j < s.n; j++ {
		for i := range s.rank {
			s.rank[i] = s.rows[i*s.n+j]
		}
		for k := 0; k < j; k++ {
			clear(seen[:])
			q, scanned := 0, s.m
			for i, v := range s.rank {
				y := s.rows[i*s.n+k]
				at := uint16(v)<<3 | uint16(y>>5)
				bit := uint32(1) << (y & 31)
				if seen[at]&bit == 0 {
					seen[at] |= bit
					q++
					if q > 256 {
						scanned = i + 1
						break
					}
				}
			}
			s.log.PairRows += uint64(scanned)
			mask := 1<<j | 1<<k
			if q == 257 {
				s.reject(mask)
			} else {
				s.cells[mask] = uint16(q)
			}
		}
	}
}

// Place one representative per child class in a prefix. An old row
// moved to the right was examined already, so it may safely be skipped.
// The entire parent's multiset survives, including across recursive calls.
func (s *frontier) compact(rows int, mask rowKey) int {
	clear(s.slots[:])
	q := 0
	for i := 0; i < rows; i++ {
		x := s.reps[i]
		key := x.project(mask)
		at := key.hash()
		for {
			pos := s.slots[at]
			if pos == 0 {
				s.reps[i], s.reps[q] = s.reps[q], x
				q++
				s.slots[at] = uint16(q)
				break
			}
			if s.reps[pos-1].project(mask) == key {
				break
			}
			at = (at + 1) & 511
		}
	}
	return q
}

func (s *frontier) projectDown(part, q int) {
	s.cells[part] = uint16(q)
	// Highest deletions first to reproduce the independent LIFO proof.
	for r := part; r != 0; {
		b := 1 << (bits.Len(uint(r)) - 1)
		r ^= b
		child := part ^ b
		if s.cells[child] != 0 {
			continue
		}
		s.log.Derived++
		s.log.Reprojected += uint64(q)
		count := s.compact(q, maskKey(child))
		s.projectDown(child, count)
	}
}

// A direct test copies only distinct projected rows. Rejecting the
// 257th never requires space for a 257th representative.
func (s *frontier) direct(part int) {
	s.log.Passes++
	s.log.Queries++
	mask := maskKey(part)
	clear(s.slots[:])
	q := 0
	for i, x := range s.packed {
		key := x.project(mask)
		at := key.hash()
		for {
			pos := s.slots[at]
			if pos == 0 {
				if q == 256 {
					s.log.RawRows += uint64(i + 1)
					s.reject(part)
					return
				}
				s.reps[q] = key
				q++
				s.slots[at] = uint16(q)
				break
			}
			if s.reps[pos-1] == key {
				break
			}
			at = (at + 1) & 511
		}
	}
	s.log.RawRows += uint64(s.m)
	s.log.Accepted++
	s.projectDown(part, q)
}

func (s *frontier) near(part int, test func(int)) {
	test(part)
	if s.cells[part] > 256 {
		return
	}
	for _, j := range s.order[:s.n] {
		y := part | 1<<j
		if s.cells[y] == 0 {
			test(y)
		}
		if s.cells[y] <= 256 {
			part = y
		}
	}
}

// All extensions of the same axis share the first row of each class.
// For extension j, only different pairs (class, value) need extra slots.
type axisStore struct {
	first [256]rowKey
	child [16]axisExtension
}
type axisExtension struct {
	slots [512]uint16
	pair  [255]uint16
	extra int
}

func (a *axisExtension) add(pair uint16, room int) bool {
	at := uint32(pair) * 0x9e3779b1 >> 23
	for {
		pos := a.slots[at]
		if pos == 0 {
			if a.extra == room {
				a.extra++
				return false
			}
			a.pair[a.extra] = pair
			a.extra++
			a.slots[at] = uint16(a.extra)
			return true
		}
		if a.pair[pos-1] == pair {
			return true
		}
		at = (at + 1) & 511
	}
}

func (s *frontier) batch(a *axisStore, part int, cols []int) {
	p := int(s.cells[part])
	s.log.Passes++
	s.log.Queries += len(cols)
	clear(s.slots[:])
	var current [16]int
	copy(current[:], cols)
	active := len(cols)
	for _, j := range cols {
		e := &a.child[j]
		e.extra = 0
		clear(e.slots[:])
	}
	mask := maskKey(part)
	classes, scanned := 0, s.m
	var checks uint64
	for i, x := range s.packed {
		key := x.project(mask)
		at := key.hash()
		for {
			idx := int(s.slots[at]) - 1
			if idx < 0 {
				a.first[classes] = x
				classes++
				s.slots[at] = uint16(classes)
				break
			}
			old := a.first[idx]
			if old.project(mask) != key {
				at = (at + 1) & 511
				continue
			}
			checks += uint64(active)
			for u := active - 1; u >= 0; u-- {
				j := current[u]
				word, shift := j>>2, (j&3)*8
				v := byte(x[word] >> shift)
				if v == byte(old[word]>>shift) {
					continue
				}
				if !a.child[j].add(uint16(idx)<<8|uint16(v), 256-p) {
					active--
					current[u] = current[active]
				}
			}
			break
		}
		if active == 0 {
			scanned = i + 1
			break
		}
	}
	s.log.RawRows += uint64(scanned)
	s.log.ExtensionChecks += checks
	for _, j := range cols {
		y := part | 1<<j
		ext := &a.child[j]
		q := p + ext.extra
		if q > 256 {
			s.reject(y)
			continue
		}
		// A surviving target forces the whole input to have been read.
		copy(s.reps[:p], a.first[:p])
		for i, pair := range ext.pair[:ext.extra] {
			x := a.first[pair>>8]
			shift := (j & 3) * 8
			x[j>>2] = x[j>>2]&^(255<<shift) | uint32(byte(pair))<<shift
			s.reps[p+i] = x
		}
		s.log.Accepted++
		s.projectDown(y, q)
	}
}

func (s *frontier) degree(part int) int {
	d := 0
	for r := s.full ^ part; r != 0; r &= r - 1 {
		if s.cells[part|(r&-r)] == 0 {
			d++
		}
	}
	return d
}

// Choose a largest fan of unresolved one-byte extensions. On a tie,
// visit the earliest target in the same stable order as the simulation.
func (s *frontier) axes(a *axisStore, y int) {
	axis, best := 0, 0
	for _, j := range s.order[:s.n] {
		if y&(1<<j) == 0 {
			continue
		}
		x := y ^ (1 << j)
		if d := s.degree(x); d > best {
			axis, best = x, d
		}
	}
	for best > 0 {
		var cols [16]int
		n := 0
		for _, j := range s.order[:s.n] {
			if s.cells[axis|1<<j] == 0 {
				cols[n] = j
				n++
			}
		}
		s.batch(a, axis, cols[:n])
		base := axis
		best = 0
		for _, j := range cols[:n] {
			x := base | 1<<j
			if s.cells[x] > 256 {
				continue
			}
			if d := s.degree(x); d > best {
				axis, best = x, d
			}
		}
	}
}

func (s *frontier) explore(batch bool) {
	s.small()
	var store *axisStore
	if batch {
		store = new(axisStore)
	}
	s.walk(store, s.direct)
}

func (s *frontier) walk(store *axisStore, test func(int)) {
	// Permute mask positions with two small tables instead of storing
	// a separate permutation of all 65,536 subset masks.
	var lut [2][256]uint16
	for i, j := range s.order[:s.n] {
		t := &lut[i>>3]
		k := 1 << (i & 7)
		for x := range k {
			t[x|k] = t[x] | 1<<j
		}
	}
	for x := 1; x <= s.full; x++ {
		y := int(lut[0][x&255] | lut[1][x>>8])
		if s.cells[y] != 0 {
			continue
		}
		if store != nil {
			s.axes(store, y)
		} else {
			s.near(y, test)
		}
	}
}

// SolveFrontier minimizes the same unrestricted objective as SolveWide.
// Projections are exact up to 256, and 257 represents every larger count.
// The candidate table is reused in place by the unchanged partition DP.
func SolveFrontier(rows []byte, n int, obj Objective, batch bool) (WidePlan, FrontierStats, bool) {
	var s frontier
	if !s.start(rows, n, 16, obj) {
		return WidePlan{}, FrontierStats{}, false
	}
	s.explore(batch)
	return s.partition()
}

func (s *wideCore) cappedPartition() (WidePlan, WideStats, bool) {
	for i, v := range s.cells {
		if v == 257 {
			s.cells[i] = 0
		}
	}
	return s.finish()
}

func (s *frontier) partition() (WidePlan, FrontierStats, bool) {
	plan, stats, ok := s.cappedPartition()
	s.log.States, s.log.Edges = stats.States, stats.Edges
	return plan, s.log, ok
}
