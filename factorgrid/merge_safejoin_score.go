package factorgrid

import "math/big"

// A deficit is P+1-U, where U is the one-sided score on a group.
// Values are positive and <= 1. Numerators and denominators are
// immutable, and need not be reduced.
type safeJoinFraction struct {
	n, d *big.Int
}

func safeJoinUnit(k int) safeJoinFraction {
	return safeJoinFraction{big.NewInt(1), big.NewInt(int64(k))}
}

func (f safeJoinFraction) less(g safeJoinFraction) bool {
	var u, v big.Int
	return u.Mul(f.n, g.d).Cmp(v.Mul(g.n, f.d)) < 0
}

func (f safeJoinFraction) belowOne() bool { return f.n.Cmp(f.d) < 0 }

// Map x to min(cap,(offset+x)/scale). A nil cap has no effect.
// Composing a path by halves avoids repeatedly growing a long denominator
// one digit at a time. Only this composition uses recursion, at log depth.
type safeJoinMap struct {
	offset, scale *big.Int
	cap           safeJoinFraction
}

func (f safeJoinMap) apply(x safeJoinFraction) safeJoinFraction {
	n := new(big.Int).Mul(f.offset, x.d)
	v := safeJoinFraction{n.Add(n, x.n), new(big.Int).Mul(f.scale, x.d)}
	if f.cap.n != nil && f.cap.less(v) {
		return f.cap
	}
	return v
}

type safeJoinRule struct {
	add, div, limit int
}

func safeJoinCompose(seq []safeJoinRule) safeJoinMap {
	if len(seq) == 1 {
		q := seq[0]
		f := safeJoinMap{offset: big.NewInt(int64(q.add)), scale: big.NewInt(int64(q.div))}
		if q.limit != 0 {
			f.cap = safeJoinUnit(q.limit)
		}
		return f
	}
	mid := len(seq) / 2
	a, b := safeJoinCompose(seq[:mid]), safeJoinCompose(seq[mid:])
	u := new(big.Int).Mul(a.offset, b.scale)
	c := safeJoinMap{
		offset: u.Add(u, b.offset),
		scale:  new(big.Int).Mul(a.scale, b.scale),
		cap:    a.cap,
	}
	if b.cap.n != nil {
		c.cap = a.apply(b.cap)
	}
	return c
}

// The first part is exposed from its right, so its recursion follows
// first children. The last part is the mirror image, with reverse=true.
// For a raw leaf use deficit 1, i.e. no fractional endpoint correction.
func (x safeJoinIndex) deficit(h MergeHierarchy, a safeJoinPart, reverse bool) safeJoinFraction {
	var seq []safeJoinRule
	base := 1
	for a.p > 1 {
		first, m := a.first, a.wrap
		if m == 0 {
			first = x[a.hi-1].first
			m = int32(h[a.hi-1])
		}
		if reverse {
			first = a.hi - 2
			if a.wrap > 0 {
				first = a.hi - 1
			}
		}
		// k0 skips the extreme child. k1 includes it, so its immediate
		// neighbour cannot be used. Count the other tight children by
		// the greedy independent set on their original positions.
		k0, k1 := 0, 1
		last0, last1 := int32(-2), int32(0)
		i := first
		for j := int32(1); j < m; j++ {
			if reverse {
				i = x[i].lo - 1
			} else {
				i = x[i].next
			}
			g := int32(2)
			if j+1 == m {
				g = 1
			}
			if x[i].p == 0 || x[i].p+g != a.p {
				continue
			}
			if j > last0+1 {
				k0++
				last0 = j
			}
			if j > last1+1 {
				k1++
				last1 = j
			}
		}
		slack := int(a.p - 1 - x[first].p)
		// k0 <= k1 <= k0+1. Larger slack forces the k0 choice.
		if x[first].p == 0 || slack >= 2 || (slack == 1 && k1 == k0) {
			if k0 == 0 {
				panic("safe join: no tight child")
			}
			base = k0
			break
		}
		if slack == 1 {
			seq = append(seq, safeJoinRule{1, k1, k0})
		} else if k1 > 1 {
			seq = append(seq, safeJoinRule{0, k1, 0})
		}
		a = x.whole(first)
	}
	v := safeJoinUnit(base)
	if len(seq) > 0 {
		v = safeJoinCompose(seq).apply(v)
	}
	return v
}

// Decide whether the old ratio is strictly larger than P+1. Only
// needed when the proposed integer ceiling is exactly P+1. This
// comparison does not require a four-state game solver.
func (x safeJoinIndex) aboveNext(h MergeHierarchy) bool {
	n := len(h) - 1
	p, m := x[n].p, h[n]
	if p < 3 || m == 2 {
		return false
	}
	ends := [2]int32{x[n].first, int32(n - 1)}
	var delta [2]safeJoinFraction
	for mask := 0; mask < 4; mask++ {
		gain, count := 0, 0
		valid := true
		for side, i := range ends {
			if mask&(1<<side) == 0 {
				continue
			}
			if x[i].p == 0 {
				valid = false
				break
			}
			gain += int(3 + x[i].p - p)
			count++
		}
		if !valid {
			continue
		}
		last := -1
		i := x[ends[0]].next
		for j := 1; j < m-1; j++ {
			blocked := (j == 1 && mask&1 != 0) || (j == m-2 && mask&2 != 0)
			if !blocked && j > last+1 && x[i].p+2 == p {
				gain++
				last = j
			}
			i = x[i].next
		}
		target := gain - 3
		if target <= 0 {
			continue
		}
		if target > count {
			return true
		}
		for side, i := range ends {
			if mask&(1<<side) == 0 {
				continue
			}
			if delta[side].n == nil {
				delta[side] = x.deficit(h, x.whole(i), side == 1)
			}
			if target == count && delta[side].belowOne() {
				return true
			}
		}
		if target == 1 && count == 2 {
			other := safeJoinFraction{new(big.Int).Sub(delta[1].d, delta[1].n), delta[1].d}
			if delta[0].less(other) {
				return true
			}
		}
	}
	return false
}

// Pack aligned intervals in order, recording only nonempty merges.
// stack stores the set bits of the current end coordinate, high to low.
// A join counted in steps[i] is emitted immediately after part i.
func safeJoinPack(parts []safeJoinPart, left, right bool) ([]int, int) {
	steps := make([]int, len(parts))
	var stack []int
	push := func(rank, at int) {
		for len(stack) > 0 && stack[len(stack)-1] == rank {
			stack = stack[:len(stack)-1]
			steps[at]++
			rank++
		}
		stack = append(stack, rank)
	}
	for i, a := range parts {
		k := int(a.p)
		if i == 0 && left || i+1 == len(parts) && right {
			k++
		}
		// Round the occupied suffix up to the next multiple of 2^k.
		j := len(stack)
		for j > 0 && stack[j-1] < k {
			j--
		}
		if j < len(stack) {
			steps[i-1] += len(stack) - j - 1
			stack = stack[:j]
			push(k, i-1)
		}
		push(k, i)
	}
	height := stack[0]
	if len(stack) > 1 {
		height++
	}
	steps[len(steps)-1] += len(stack) - 1
	return steps, height
}

// Minimize the exact forward ratio for this fixed forest. Its integer
// part is the minimum weighted height. Only the two extreme parts can
// introduce a fractional term. Return the height and inclusive ceiling.
func (x safeJoinIndex) connector(h MergeHierarchy, parts []safeJoinPart) ([]int, int, int) {
	base, height := safeJoinPack(parts, false, false)
	a := x.deficit(h, parts[0], false)
	b := x.deficit(h, parts[len(parts)-1], true)
	l, r := a.belowOne(), b.belowOne()
	if !l && !r {
		return base, height, height
	}
	if steps, v := safeJoinPack(parts, l, r); v == height {
		return steps, height, height
	}
	if l && r {
		// Penalize only the larger correction, i.e. smaller deficit.
		left, right := a.less(b), b.less(a)
		if left || right {
			if steps, v := safeJoinPack(parts, left, right); v == height {
				return steps, height, height + 1
			}
		}
	}
	return base, height, height + 1
}
