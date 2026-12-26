//go:build !armprobe || groupprobe

package indexpanel

import "math/bits"

// A vector has one bit for each possible byte-sized column index.
type vector [4]uint64

func (v *vector) set(j int) { v[j/64] |= 1 << (j % 64) }

func (v *vector) xor(x vector) {
	for i := range v {
		v[i] ^= x[i]
	}
}

func (v vector) first() int {
	for i, w := range v {
		if w != 0 {
			return 64*i + bits.TrailingZeros64(w)
		}
	}
	return 256
}

type echelon struct {
	pivots [256]vector
	rank   int
}

// If a column subset always has the same integer sum, the indicator is
// orthogonal mod 2 to every difference of two rows. Differences from the
// first row suffice. The input has already been validated as binary.
func (e *echelon) add(a []int8, k, from, to int) {
	for i := from; i < to; i++ {
		var v vector
		for j, x := range a[i*k : (i+1)*k] {
			if x != a[j] {
				v.set(j)
			}
		}
		e.insert(v)
	}
}

func (e *echelon) insert(v vector) {
	for {
		j := v.first()
		if j == 256 {
			return
		}
		if e.pivots[j] == (vector{}) {
			e.pivots[j] = v
			e.rank++
			return
		}
		v.xor(e.pivots[j])
	}
}

type atom struct {
	columns []byte
	ones    int
}

// Express each coordinate of a null vector in the free variables by
// substitution. Equal expressions force equal membership in every
// balanced subset. Keep classes in order of first column, without maps.
func (e *echelon) classes(k int) []atom {
	var expr [256]vector
	for i := k - 1; i >= 0; i-- {
		v := e.pivots[i]
		if v == (vector{}) {
			expr[i].set(i)
			continue
		}
		v[i/64] &^= 1 << (i % 64)
		for w, x := range v {
			for x != 0 {
				expr[i].xor(expr[64*w+bits.TrailingZeros64(x)])
				x &= x - 1
			}
		}
	}
	var groups []atom
	for i := range k {
		n := 0
		for n < len(groups) && expr[i] != expr[groups[n].columns[0]] {
			n++
		}
		if n == len(groups) {
			groups = append(groups, atom{})
		}
		groups[n].columns = append(groups[n].columns, byte(i))
	}
	return groups
}

// Parity alone does not certify equal counts. If this check succeeds,
// every union of classes is balanced and the class indicators span the
// full null space. Consequently a prefix that passes the all-row check
// already has the final rank and classes.
func balanced(a []int8, m, k int, groups []atom) bool {
	for n, group := range groups {
		for i := range m {
			ones := 0
			row := a[i*k : (i+1)*k]
			for _, j := range group.columns {
				ones += int(row[j])
			}
			if i == 0 {
				groups[n].ones = ones
			} else if ones != groups[n].ones {
				return false
			}
		}
	}
	return true
}

func recoverGroups(a []int8, m, k int) ([]atom, int, bool) {
	var e echelon
	prefix := min(2*k, m)
	e.add(a, k, 1, prefix)
	g := e.classes(k)
	ok := balanced(a, m, k, g)
	if !ok && prefix < m {
		e.add(a, k, prefix, m)
		g = e.classes(k)
		ok = balanced(a, m, k, g)
	}
	return g, e.rank, ok
}
