//go:build exhaustive

package productgrid

import (
	"slices"
	"testing"
)

// This is a finite proof for *all* pairs of different integers
// q>r>1. x=r^2-1 and y=q^2-r^2 need only be positive. Discard a
// polynomial equality only if it cannot hold in that entire quadrant.
// The only use of integrality is in impossibleScale.
type polyID int
type termXY struct {
	x, y int
	c    int64
}
type polynomial struct {
	terms   []termXY
	nonzero bool // certified at every x,y > 0
}
type coefficients [17][17]int64
type ringXY struct {
	list []polynomial
	ids  map[coefficients]polyID
	memo map[[3]polyID]polyID
}

// ID 0 denotes zero and ID 1 denotes one. Enforce all coefficient
// and degree bounds at run time, including intermediate products.
func (r *ringXY) intern(c coefficients) polyID {
	if k, ok := r.ids[c]; ok {
		return k
	}
	var p polynomial
	pos, neg := false, false
	for i := range c {
		for j, a := range c[i] {
			if a == 0 {
				continue
			}
			if a < -(1<<30) || a > 1<<30 {
				panic("coefficient bound")
			}
			pos = pos || a > 0
			neg = neg || a < 0
			p.terms = append(p.terms, termXY{i, j, a})
		}
	}
	p.nonzero = pos != neg
	k := polyID(len(r.list))
	r.list = append(r.list, p)
	r.ids[c] = k
	return k
}
func (r *ringXY) nz(a polyID) bool { return r.list[a].nonzero }
func (r *ringXY) op(op, a, b polyID) polyID {
	k := [3]polyID{op, a, b}
	if v, ok := r.memo[k]; ok {
		return v
	}
	var c coefficients
	u, v := r.list[a].terms, r.list[b].terms
	if op == '*' {
		for _, i := range u {
			for _, j := range v {
				dest := &c[i.x+j.x][i.y+j.y]
				*dest += i.c * j.c
				if *dest < -(1<<30) || *dest > 1<<30 {
					panic("partial coefficient bound")
				}
			}
		}
	} else {
		for _, i := range u {
			c[i.x][i.y] = i.c
		}
		for _, i := range v {
			if op == '+' {
				c[i.x][i.y] += i.c
			} else {
				c[i.x][i.y] -= i.c
			}
		}
	}
	z := r.intern(c)
	r.memo[k] = z
	return z
}
func (r *ringXY) add(a, b polyID) polyID {
	if a == 0 {
		return b
	}
	if b == 0 {
		return a
	}
	return r.op('+', a, b)
}
func (r *ringXY) sub(a, b polyID) polyID {
	if a == b {
		return 0
	}
	if b == 0 {
		return a
	}
	return r.op('-', a, b)
}
func (r *ringXY) mul(a, b polyID) polyID {
	if a == 0 || b == 0 {
		return 0
	}
	if a == 1 {
		return b
	}
	if b == 1 {
		return a
	}
	return r.op('*', a, b)
}

type polyVec [4]polyID
type affineSignal struct {
	a, b   polyVec // normalized direction a + lambda*b
	target int     // -1 for input or helper
}
type equation struct{ a, b polyID } // a + lambda*b = 0
type unequalProof struct {
	ringXY
	goal         [4]affineSignal
	roots, modes [2]int
	nodes        int
}

func (z *unequalProof) minor(a, b polyVec, i, j int) polyID {
	return z.sub(z.mul(a[i], b[j]), z.mul(a[j], b[i]))
}
func (z *unequalProof) conditions(u, v affineSignal, c polyVec) [4]equation {
	var eq [4]equation
	for h, set := range [4][3]int{{0, 1, 2}, {0, 1, 3}, {0, 2, 3}, {1, 2, 3}} {
		i, j, k := set[0], set[1], set[2]
		det := func(a, b polyVec) polyID {
			x := z.mul(z.minor(a, b, i, j), c[k])
			y := z.mul(z.minor(a, b, i, k), c[j])
			return z.add(z.sub(x, y), z.mul(z.minor(a, b, j, k), c[i]))
		}
		if det(u.b, v.b) != 0 {
			panic("quadratic condition")
		}
		eq[h] = equation{det(u.a, v.a), z.add(det(u.a, v.b), det(u.b, v.a))}
	}
	return eq
}

// Suppose one parent is itself a target. If the other parent vanishes
// at j then the first must be scaled by W[t,j]/W[parent,j]. It has
// already been generated with integer content one up to sign. A
// strictly positive scale less than one cannot be an integer.
func impossibleScale(u, v affineSignal, t int) bool {
	if u.target < 0 {
		return false
	}
	for j := range 4 {
		if v.a[j] == 0 && v.b[j] == 0 && (t^j) > (u.target^j) {
			return true
		}
	}
	return false
}

// If lambda=-a/b is forced with b nowhere zero, no two available
// directions may be identically proportional, and none can be zero.
func (z *unequalProof) collision(v []affineSignal, e equation) bool {
	var scaled [11]polyVec
	for i, u := range v {
		for j := range 4 {
			scaled[i][j] = z.sub(z.mul(u.a[j], e.b), z.mul(u.b[j], e.a))
		}
		for k := 0; k < i; k++ {
			equal := true
			for a := 1; a < 4 && equal; a++ {
				for b := 0; b < a; b++ {
					if z.minor(scaled[i], scaled[k], a, b) != 0 {
						equal = false
						break
					}
				}
			}
			if equal {
				return true
			}
		}
	}
	return false
}

// Each new target must lie in the span of its two parents.
// Keep undecided conditions, including ones with mixed signs.
func (z *unequalProof) possible(v []affineSignal, eq []equation) bool {
	first := -1
	for i, x := range eq {
		if x.b == 0 && z.nz(x.a) {
			return false
		}
		if first < 0 && z.nz(x.b) {
			first = i
		}
		for _, y := range eq[:i] {
			if z.nz(z.sub(z.mul(x.a, y.b), z.mul(x.b, y.a))) {
				return false
			}
		}
	}
	return first < 0 || !z.collision(v, eq[first])
}

func (z *unequalProof) finish(v []affineSignal, missing int, eq []equation) {
	z.nodes++
	if missing == 0 {
		panic("a seven-addition case survives")
	}
	for t := 1; t < 4; t++ {
		if missing>>t&1 == 0 {
			continue
		}
		for i, p := range v {
			for _, q := range v[:i] {
				if impossibleScale(p, q, t) || impossibleScale(q, p, t) {
					continue
				}
				c := z.conditions(p, q, z.goal[t].a)
				next, restrictions := append(v, z.goal[t]), append(eq, c[:]...)
				if z.possible(next, restrictions) {
					z.finish(next, missing&^(1<<t), restrictions)
				}
			}
		}
	}
}

// With three additions in the ancestry of the first target, one
// helper remains. It may be computed after further targets.
func (z *unequalProof) lastHelper(v []affineSignal, missing int) {
	for i, p := range v {
		for _, q := range v[:i] {
			z.modes[0]++
			z.finish(append(v, affineSignal{p.a, q.a, -1}), missing, nil)
		}
	}
	for t := 1; t < 4; t++ {
		if missing>>t&1 == 0 {
			continue
		}
		exists := false
		for i, p := range v {
			for _, q := range v[:i] {
				can := true
				for _, x := range z.conditions(p, q, z.goal[t].a) {
					if z.nz(x.a) {
						can = false
						break
					}
				}
				if can {
					exists = true
					break
				}
			}
			if exists {
				break
			}
		}
		if exists {
			z.lastHelper(append(v, z.goal[t]), missing&^(1<<t))
		}
	}
}

// Use each input's total contribution to target 0 as its scale.
// For four upstream additions exactly one non-root node is used
// twice. Its two contributions split in ratio lambda : (1-lambda).
func (z *unequalProof) initial(n int) {
	var uses [8]int
	var parents [8][2]int
	var visit func(int)
	visit = func(k int) {
		if k < 4+n {
			for i := 1; i < k; i++ {
				for j := 0; j < i; j++ {
					if uses[i] >= n-2 || uses[j] >= n-2 {
						continue
					}
					uses[i]++
					uses[j]++
					parents[k] = [2]int{i, j}
					visit(k + 1)
					uses[i]--
					uses[j]--
				}
			}
			return
		}
		if slices.Contains(uses[:k-1], 0) {
			return
		}
		z.roots[n-3]++
		v := make([]affineSignal, k, 11)
		for i := range v {
			v[i].target = -1
		}
		for i := range 4 {
			v[i].a[i] = 1
		}
		split := false
		for i := 4; i < k; i++ {
			for _, j := range parents[i] {
				for l, x := range v[j].a {
					y := v[j].b[l]
					if uses[j] == 2 {
						if y != 0 {
							panic("second branching node")
						}
						if split {
							y = z.sub(0, x)
						} else {
							x, y = 0, x
						}
					}
					v[i].a[l] = z.add(v[i].a[l], x)
					v[i].b[l] = z.add(v[i].b[l], y)
				}
				if uses[j] == 2 {
					split = true
				}
			}
		}
		v[k-1].target = 0
		if v[k-1] != z.goal[0] {
			panic("contribution mismatch")
		}
		if n == 3 {
			z.lastHelper(v, 14)
		} else {
			z.modes[1]++
			z.finish(v, 14, nil)
		}
	}
	visit(4)
}

func TestUnequalIntegerFactors(t *testing.T) {
	z := unequalProof{ringXY: ringXY{ids: map[coefficients]polyID{}, memo: map[[3]polyID]polyID{}}}
	zero, one := z.intern(coefficients{}), z.intern(coefficients{0: {0: 1}})
	if zero != 0 || one != 1 {
		t.Fatal("constant IDs")
	}
	x := z.intern(coefficients{1: {0: 1}})
	y := z.intern(coefficients{0: {1: 1}})
	X := z.add(1, x)
	Y := z.add(X, y)
	for i, a := range [4]polyVec{{1, 1, 1, 1}, {1, X, 1, X}, {1, 1, Y, Y}, {1, X, Y, z.mul(X, Y)}} {
		z.goal[i] = affineSignal{a, polyVec{}, i}
	}
	z.initial(3)
	z.initial(4)
	t.Log("ancestries", z.roots, "parameterizations", z.modes, "states", z.nodes, "polynomials", len(z.list))
	if z.roots != [2]int{18, 360} || z.modes != [2]int{714, 360} || z.nodes != 2667 {
		t.Fatal("incomplete enumeration")
	}
}

// Seven additions suffice over Q. Verify the normalized result
// multiplied by q*r without rounding any fractional value.
func TestRationalPairFormula(t *testing.T) {
	for q := 2; q < 30; q++ {
		for r := 2; r < 30; r++ {
			for j := range 4 {
				var x [4]int
				x[j] = 1
				a, b, c, d := x[0], x[1], x[2], x[3]
				u, v := r*a+b, c+r*d
				w := r*q*u + v      // r times the rational intermediate
				y0 := w + (r*r-1)*c // r times y0
				y1 := w - q*(r*r-1)*a
				y2 := q*y0 - r*(q*q-1)*u // r times y2
				y3 := y1 + (q*q-1)*v     // q times y3
				for i, z := range [4]int{q * y0, q * r * y1, q * y2, r * y3} {
					if z != q*r*([4]int{q * r, q, r, 1})[i^j] {
						t.Fatal(q, r, i, j, z)
					}
				}
			}
		}
	}
}
