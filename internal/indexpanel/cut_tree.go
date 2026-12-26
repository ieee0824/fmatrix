//go:build !armprobe || cutsprobe

package indexpanel

import "math/bits"

// A cutTree is in parent-before-child order. The high bit of a column
// number complements that column in the binary left operand.
type cutTree struct {
	k           int
	col, parent [128]byte
}

type cutMask struct{ lo, hi uint64 }

func (a cutMask) xor(b cutMask) cutMask { return cutMask{a.lo ^ b.lo, a.hi ^ b.hi} }
func (a cutMask) count() int            { return bits.OnesCount64(a.lo) + bits.OnesCount64(a.hi) }
func (a cutMask) get(i int) byte {
	if i < 64 {
		return byte(a.lo>>i) & 1
	}
	return byte(a.hi>>(i-64)) & 1
}
func (a *cutMask) toggle(i int) {
	if i < 64 {
		a.lo ^= 1 << i
	} else {
		a.hi ^= 1 << (i - 64)
	}
}
func (a *cutMask) pop() int {
	if a.lo != 0 {
		j := bits.TrailingZeros64(a.lo)
		a.lo &= a.lo - 1
		return j
	}
	j := bits.TrailingZeros64(a.hi)
	a.hi &= a.hi - 1
	return 64 + j
}

// Prim on a complete column graph. For a fixed tree every edge can
// independently select either parity, by propagating signs from the root.
// This optimizes the total number of cuts, not their maximum over rows.
func cutMST(a []int8, m, k int, signed bool) cutTree {
	stride := (m + 63) / 64
	columns := make([]uint64, k*stride)
	for i := range m {
		for j, b := range a[i*k : (i+1)*k] {
			columns[j*stride+i/64] |= uint64(b) << (i & 63)
		}
	}
	var tree cutTree
	var best [128]int
	var from, neg [128]byte
	var seen [128]bool
	tree.k = k
	for i := range k {
		best[i] = m + 1
	}
	next := 0
	for step := 0; step < k; step++ {
		u := next
		seen[u] = true
		tree.col[step] = byte(u) | neg[u]
		tree.parent[step] = from[u]
		next = -1
		first := columns[u*stride : (u+1)*stride]
		for j := range k {
			if seen[j] {
				continue
			}
			d := 0
			second := columns[j*stride : (j+1)*stride]
			for l, x := range first {
				d += bits.OnesCount64(x ^ second[l])
			}
			sign := neg[u]
			if signed && d > m-d {
				d = m - d
				sign ^= 128
			}
			if d < best[j] {
				best[j] = d
				from[j] = byte(step)
				neg[j] = sign
			}
			if next < 0 || best[j] < best[next] {
				next = j
			}
		}
	}
	return tree
}

func cutPath(k int) cutTree {
	t := cutTree{k: k}
	for j := 1; j < k; j++ {
		t.col[j] = byte(j)
		t.parent[j] = byte(j - 1)
	}
	return t
}

func cutStar(k, center int) cutTree {
	t := cutTree{k: k}
	t.col[0] = byte(center)
	for j := 1; j < k; j++ {
		if j != center {
			t.col[j] = byte(j)
		}
	}
	return t
}

func (t *cutTree) edges(row []int8) cutMask {
	var diff cutMask
	for j := 1; j < t.k; j++ {
		u, v := t.col[j], t.col[t.parent[j]]
		if row[u&127] != row[v&127] {
			diff.toggle(j - 1)
		}
	}
	return diff
}

func (t *cutTree) parity() cutMask {
	var diff cutMask
	for j := 1; j < t.k; j++ {
		if (t.col[j]^t.col[t.parent[j]])&128 != 0 {
			diff.toggle(j - 1)
		}
	}
	return diff
}

func (t *cutTree) sign(parity cutMask) {
	t.col[0] &= 127
	for j := 1; j < t.k; j++ {
		t.col[j] = (t.col[j] & 127) | ((parity.get(j-1) << 7) ^ (t.col[t.parent[j]] & 128))
	}
}

// Start from an observed word. At a violation, any feasible centre has
// to match the row in at least one of the first width+1 differing bits.
// No path needs to flip a bit twice; the centre is within width of rows[0].
func cutRadius(rows []cutMask, width int) (cutMask, bool) {
	first := rows[0]
	for _, r := range rows[1:] {
		if r.xor(first).count() > 2*width {
			return cutMask{}, false
		}
	}
	var solve func(c, used cutMask, left int) (cutMask, bool)
	solve = func(c, used cutMask, left int) (cutMask, bool) {
		for _, row := range rows {
			bad := row.xor(c)
			if bad.count() <= width {
				continue
			}
			if left > 0 {
				for range width + 1 {
					j := bad.pop()
					if used.get(j) == 1 {
						continue
					}
					v, u := c, used
					v.toggle(j)
					u.toggle(j)
					if z, ok := solve(v, u, left-1); ok {
						return z, true
					}
				}
			}
			return cutMask{}, false
		}
		return c, true
	}
	return solve(first, cutMask{}, width)
}

func (t *cutTree) repairSigns(a []int8, width int) bool {
	rows := make([]cutMask, len(a)/t.k)
	for i := range rows {
		rows[i] = t.edges(a[i*t.k : (i+1)*t.k])
	}
	center, ok := cutRadius(rows, width)
	if ok {
		t.sign(center)
	}
	return ok
}

// If a star fits, after subtracting the first row its centre disagrees
// with at most 2*width coordinates in each row. With more than 4*width
// columns we need only a column equal to all row majorities. Tied
// candidates are equivalent (their original columns are equal or opposite).
func cutFindStar(a []int8, m, k, width int) (cutTree, bool) {
	if k <= 4*width {
		for i := range k {
			t := cutStar(k, i)
			if t.repairSigns(a, width) {
				return t, true
			}
		}
		return cutTree{}, false
	}
	var lost [128]bool
	for i := 1; i < m; i++ {
		row := a[i*k : (i+1)*k]
		ones := 0
		for j, b := range row {
			ones += int(b ^ a[j])
		}
		if min(ones, k-ones) > 2*width {
			return cutTree{}, false
		}
		major := int8(0)
		if ones > k-ones {
			major = 1
		}
		for j, b := range row {
			if b^a[j] != major {
				lost[j] = true
			}
		}
	}
	for j := range k {
		if !lost[j] {
			t := cutStar(k, j)
			ok := t.repairSigns(a, width)
			return t, ok
		}
	}
	return cutTree{}, false
}
