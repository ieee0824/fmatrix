package pascaltable

import "math/bits"

// A maximal shape is an entire list of i-subsets of i+j columns.
// In order of decreasing i its prefix overlaps the preceding suffix.
type layer struct {
	start, skip uint64
	i, j        int
}

// Plan describes an exact coefficient-level construction, independent
// of the data in the right matrix. It stores no list of output rows.
type Plan struct {
	n, k   int
	point  Point
	layers []layer
}

// Compile checks counts and monotonicity. A caller may supply a valid
// point even when it is not on the optimal frontier.
func Compile(n, k int, p Point) *Plan {
	if !check(n, k, p) {
		return nil
	}
	q := &Plan{n: n, k: k, point: p}
	var end uint64
	last := 0
	for i := min(k, n-k); i >= 1; i-- {
		j := int(p.End[i])
		if j <= last {
			continue
		}
		skip := uint64(0)
		if last > 0 {
			skip = choose(i+last, i)
		}
		l := layer{start: end - skip, skip: skip, i: i, j: j}
		q.layers = append(q.layers, l)
		end = l.start + choose(i+j, i)
		last = j
	}
	if max(uint64(1), end) != p.Words {
		return nil
	}
	return q
}

// Run describes an output interval. Base is the first (lowest) table
// address of the interval. Reverse reads from the end and negates.
// First is the exact selection mask of the first requested output.
// Singletons have no dependency on a table address.
type Run struct {
	First, Base, Count uint64
	Reverse            bool
}

func low(k int) uint64 { return uint64(1)<<k - 1 }

// Visit emits the standard intervals in output order. Returning false
// from yield stops traversal, including for plans that have huge outputs.
func (p *Plan) Visit(yield func(Run) bool) bool {
	if p == nil || yield == nil {
		return false
	}
	return p.visit(p.n, p.k, 0, yield)
}

func (p *Plan) visit(n, k int, prefix uint64, yield func(Run) bool) bool {
	i, j := min(k, n-k), max(k, n-k)
	if i == 0 {
		return yield(Run{First: prefix | low(k), Count: 1})
	}
	if j <= int(p.point.End[i]) {
		for _, s := range p.layers {
			if s.i >= i && s.j >= j {
				// First take all s.i-subsets of s.i+j columns (a prefix).
				// Its last C(i+j,i) rows fix the largest s.i-i columns.
				count := choose(n, k)
				start := s.start + choose(s.i+j, s.i) - count
				return yield(Run{First: prefix | low(k), Base: start, Count: count, Reverse: k > i})
			}
		}
		return false
	}
	return p.visit(n-1, k, prefix, yield) && p.visit(n-1, k-1, prefix|uint64(1)<<(n-1), yield)
}

func addMask(s [4]int16, b []int8, mask uint64) [4]int16 {
	for mask != 0 {
		j := bits.TrailingZeros64(mask)
		x := (*[4]int8)(b[4*j:])
		for l := range 4 {
			s[l] += int16(x[l])
		}
		mask &= mask - 1
	}
	return s
}

func nextMask(x uint64) uint64 {
	y := x + (x & -x)
	return y | ((x^y)>>2)>>bits.TrailingZeros64(x)
}

// Fill only new suffixes. At a join, the old suffix fixed the highest
// old.i-new.i positions. Include them once more in the accumulated
// offset, even if a later subset also selects one of those positions.
// The total number of terms, counting repetitions, never exceeds 31.
func (p *Plan) build(b []int8, w [][4]int16) {
	if len(p.layers) == 0 {
		w[0] = [4]int16{}
		return
	}
	var offset [4]int16
	for k, s := range p.layers {
		mask := low(s.i)
		if k > 0 {
			prev := p.layers[k-1]
			first := s.i + prev.j
			offset = addMask(offset, b, low(prev.i+prev.j)^low(first))
			mask = uint64(1)<<first | low(s.i-1)
		}
		for j := s.skip; j < choose(s.i+s.j, s.i); j++ {
			w[s.start+j] = addMask(offset, b, mask)
			mask = nextMask(mask)
		}
	}
}

// Mul4 multiplies all k-subsets by n signed 4-lane rows. It is a
// reference evaluator of the witness. It charges one caller-owned
// [4]int16 per word and never reads the output. It recomputes the
// free common correction of each run from its first selection mask.
func (p *Plan) Mul4(dst []int32, b []int8, w [][4]int16) bool {
	if p == nil || len(b) != 4*p.n || uint64(len(dst)) != 4*choose(p.n, p.k) || uint64(len(w)) < p.point.Words {
		return false
	}
	p.build(b, w)
	at := 0
	ok := p.Visit(func(r Run) bool {
		first := addMask([4]int16{}, b, r.First)
		if r.Count == 1 {
			for j := range 4 {
				dst[at+j] = int32(first[j])
			}
			at += 4
			return true
		}
		pos, step, sign := int(r.Base), 1, int32(1)
		if r.Reverse {
			pos += int(r.Count) - 1
			step, sign = -1, -1
		}
		var adjust [4]int32
		for l := range 4 {
			adjust[l] = int32(first[l]) - sign*int32(w[pos][l])
		}
		for range r.Count {
			for l := range 4 {
				dst[at+l] = adjust[l] + sign*int32(w[pos][l])
			}
			at += 4
			pos += step
		}
		return true
	})
	return ok && at == len(dst)
}
