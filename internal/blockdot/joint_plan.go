//go:build armprobe || chainbench

package blockdot

// JointRule controls only the choice of coefficient and intervals.
// Every rule uses the same decoder. See docs/JOINT4.md.
type JointRule uint8

const (
	JointWindows  JointRule = iota // windows plus explicit singles
	JointMode                      // try the most frequent nonzero in the original segment
	JointResidual                  // first find the windows, then choose a value among remaining singles
	JointExact                     // optimize windows and choice of value together
	JointState                     // evaluate all values in one finite-state scan
	JointAuto                      // switch to states for at least eight initial candidates
)

type jointScratch struct {
	pos []uint16 // nonzero columns
	use []uint16 // number of additional nonzeros owned by a window, 0 for a single
}

func (s *jointScratch) load(row []int8) {
	p := s.pos[:0]
	for i, v := range row {
		if v == 0 {
			continue
		}
		if len(p) == cap(p) {
			// Only rescan the suffix on growth. The two scratch arrays
			// scale with the busiest segment, not the full column range.
			need := len(p) + scalarNonzero(row[i:])
			n := min(len(row), max(32, 2*len(p), need))
			buf := make([]uint16, 2*n)
			copy(buf, p)
			p, s.use = buf[:len(p):n], buf[n:]
		}
		p = append(p, uint16(i))
	}
	s.pos, s.use = p, s.use[:len(p)]
}

type jointEnd struct {
	j, cost int
}

// Solve one price assignment in O(nnz). At i the best last point j
// in each residue class minimizes D[j+1]+4*floor(x[j]/4), except that
// points in the incomplete final quad have to be tested individually.
// The optional histogram counts singles with zero reduced cost in
// the unweighted problem. A nil path requests only the cost.
func jointDP(row []int8, xs, path []uint16, value int8, bounds *[256]int) int {
	whole := len(row) &^ 3
	var best [4]jointEnd
	var tail [3]jointEnd
	next := 0
	for i := len(xs) - 1; i >= 0; i-- {
		x := int(xs[i])
		r := x & 3
		item := jointEnd{i + 1, next + (x &^ 3)}
		if x >= whole {
			tail[r] = item
		} else if best[r].j == 0 || item.cost <= best[r].cost {
			best[r] = item
		}
		v := row[x]
		price, last := 3+next, i
		if v == value {
			price--
		}
		for t, end := range best {
			if t < len(tail) && tail[t].j != 0 && int(xs[tail[t].j-1])-x < whole &&
				(end.j == 0 || tail[t].cost < end.cost) {
				end = tail[t]
			}
			if end.j == 0 {
				continue
			}
			c := 8 + end.cost - (x &^ 3)
			if t < r {
				c -= 4
			}
			if c < price {
				price, last = c, end.j-1
			}
		}
		if bounds != nil && price == next+3 {
			bounds[uint8(v)]++
		}
		if path != nil {
			path[i] = uint16(last - i)
		}
		next = price
	}
	return next
}

func jointWinner(hist *[256]int) (int8, int) {
	var b, top int
	for i, n := range hist {
		if n > top {
			b, top = i, n
		}
	}
	return int8(b), top
}

// A provisional header holds both the price assignment for the
// second pass and the value to factor out of the resulting singles.
type jointChoice struct {
	price, common int8
	cost          int
}

func (s *jointScratch) choose(row []int8, rule JointRule) jointChoice {
	if len(s.pos) == 0 {
		return jointChoice{}
	}
	if rule == JointWindows {
		return jointChoice{cost: jointDP(row, s.pos, s.use, 0, nil)}
	}
	var counts [256]int
	if rule == JointMode {
		for _, x := range s.pos {
			counts[uint8(row[x])]++
		}
		v, _ := jointWinner(&counts)
		return jointChoice{v, v, jointDP(row, s.pos, s.use, v, nil)}
	}

	var bound [256]int
	base := jointDP(row, s.pos, s.use, 0, &bound)
	for i := 0; i < len(s.pos); i += 1 + int(s.use[i]) {
		if s.use[i] == 0 {
			counts[uint8(row[s.pos[i]])]++
		}
	}
	v, gain := jointWinner(&counts)
	opt := jointChoice{0, v, base - gain}
	if rule == JointResidual {
		return opt
	}
	// Both paths keep the exact rule's tie order. The provisional
	// remaining-singles path wins every tie. With a strict improvement
	// the first minimizing unsigned byte wins, including in the DFA.
	if len(row)%4 == 0 && (rule == JointState || rule == JointAuto) {
		if rule == JointState {
			return s.fromStates(row, opt)
		}
		var candidates [8]uint8
		n := 0
		for b, z := range bound {
			if z <= gain {
				continue
			}
			candidates[n] = uint8(b)
			n++
			if n == len(candidates) {
				return s.fromStates(row, opt)
			}
		}
		for _, b := range candidates[:n] {
			if bound[b] <= base-opt.cost {
				continue
			}
			if price := jointDP(row, s.pos, nil, int8(b), nil); price < opt.cost {
				opt = jointChoice{int8(b), int8(b), price}
			}
		}
		if opt.price != 0 {
			jointDP(row, s.pos, s.use, opt.price, nil)
		}
		return opt
	}
	// Fix the original path and discount its most common remaining
	// value: this supplies an attainable upper bound. Conversely, a
	// value cannot save more than the number of its zero-slack single
	// edges, even after moving the windows.
	for b, z := range bound {
		if z <= base-opt.cost {
			continue
		}
		if price := jointDP(row, s.pos, nil, int8(b), nil); price < opt.cost {
			opt = jointChoice{int8(b), int8(b), price}
		}
	}
	if opt.price != 0 {
		jointDP(row, s.pos, s.use, opt.price, nil)
	}
	return opt
}

func (s *jointScratch) fromStates(row []int8, opt jointChoice) jointChoice {
	v, cost := jointStatePick(row, s.pos)
	if cost > opt.cost {
		panic("blockdot: state cost exceeds attainable joint cost")
	}
	if cost == opt.cost {
		return opt
	}
	if jointDP(row, s.pos, s.use, v, nil) != cost {
		panic("blockdot: state cost differs from recovered path")
	}
	return jointChoice{v, v, cost}
}
