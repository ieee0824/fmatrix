package main

// Independent integer reference for docs/ORBIT_BLIND_RANK.md.
// Rows are observations unless stated otherwise. Shared *big.Int values are read-only.
import "math/big"

type brVec []*big.Int
type brRows []brVec

func brZero(n int) brVec {
	a := make(brVec, n)
	for i := range a {
		a[i] = new(big.Int)
	}
	return a
}

func brUnit(n, i int, x *big.Int) brVec {
	v := brZero(n)
	v[i] = x
	return v
}

func brDot(a, b brVec) *big.Int {
	if len(a) != len(b) {
		panic("different vector lengths")
	}
	var p, z big.Int
	for i := range a {
		z.Add(&z, p.Mul(a[i], b[i]))
	}
	return &z
}

func brLinear(a *big.Int, v brVec, b *big.Int, w brVec) brVec {
	y := brZero(len(v))
	var t big.Int
	for i := range y {
		y[i].Add(y[i].Mul(a, v[i]), t.Mul(b, w[i]))
	}
	return y
}

func brPrimitive(v brVec) brVec {
	var d big.Int
	sign := 0
	for _, a := range v {
		if sign == 0 {
			sign = a.Sign()
		}
		d.GCD(nil, nil, &d, a)
	}
	if sign == 0 {
		return nil
	}
	if sign < 0 {
		d.Neg(&d)
	}
	y := brZero(len(v))
	for i := range v {
		y[i].Quo(v[i], &d)
	}
	return y
}

func brSupport(rows brRows, normal brVec) int {
	n := 0
	for _, row := range rows {
		if brDot(row, normal).Sign() != 0 {
			n++
		}
	}
	return n
}

type brSummary struct {
	full   int   // number of disjoint full bases
	left   []int // multiplicities of the proper prefix spaces
	normal brVec
	kept   brRows
}

// A zero cap allows any number of layers and does not store their rows.
// A positive cap also counts completed layers against the limit.
func brStrip(rows brRows, limit int) brSummary {
	q := len(rows[0])
	m := make(brRows, q)
	for j := range q {
		m[j] = brUnit(q, j, big.NewInt(1))
	}
	out := brSummary{left: make([]int, q)}
	layers := 0
	a := make(brVec, q)
	for _, v := range rows {
		last := -1
		for j := range m {
			a[j] = brDot(v, m[j])
			if a[j].Sign() != 0 {
				last = j
			}
		}
		if last < 0 {
			continue
		}
		d := last
		for d > 0 && out.left[d] == 0 {
			d--
		}
		if d > 0 {
			out.left[d]--
		} else if limit > 0 && layers >= limit {
			continue
		} else {
			layers++
		}
		if limit > 0 {
			out.kept = append(out.kept, v)
		}
		if d == q-1 {
			out.full++
			continue
		}
		out.left[d+1]++
		if d == last {
			continue
		}
		m[d], m[last] = m[last], m[d]
		a[d], a[last] = a[last], a[d]
		for j := range m {
			if j != d && a[j].Sign() != 0 {
				m[j] = brPrimitive(brLinear(a[d], m[j], new(big.Int).Neg(a[j]), m[d]))
			}
		}
	}
	if q == 1 || out.left[q-1] > 0 {
		out.normal = m[q-1]
	}
	return out
}

// Cofactors are deliberately independent of the streaming elimination.
// Use only for the small ranks in these checks.
func brDet(a brRows) *big.Int {
	if len(a) == 0 {
		return big.NewInt(1)
	}
	v := new(big.Int)
	for j, x := range a[0] {
		if x.Sign() == 0 {
			continue
		}
		part := new(big.Int).Mul(x, brDet(brOmit(a[1:], j)))
		if j%2 == 0 {
			v.Add(v, part)
		} else {
			v.Sub(v, part)
		}
	}
	return v
}

func brOmit(rows brRows, j int) brRows {
	out := make(brRows, len(rows))
	for i, row := range rows {
		out[i] = append(append(brVec(nil), row[:j]...), row[j+1:]...)
	}
	return out
}

// Visit the normals of the independent (q-1)-tuples in lexicographic order.
// For q=1 the empty tuple defines the normal (1).
func brNormals(rows brRows, q int, visit func(brVec) bool) int {
	tuple := make(brRows, q-1)
	tried := 0
	var choose func(int, int) bool
	choose = func(i, first int) bool {
		if i == len(tuple) {
			tried++
			v := make(brVec, q)
			for j := range v {
				v[j] = brDet(brOmit(tuple, j))
				if j%2 == 1 {
					v[j].Neg(v[j])
				}
			}
			v = brPrimitive(v)
			return v != nil && visit(v)
		}
		for j := first; j <= len(rows)-(len(tuple)-i); j++ {
			tuple[i] = rows[j]
			if choose(i+1, j+1) {
				return true
			}
		}
		return false
	}
	choose(0, 0)
	return tried
}

func brRescue(rows brRows, nu int) (normal brVec, tried int) {
	q := len(rows[0])
	s := brStrip(rows, max(1, 2*nu)).kept
	tried = brNormals(s, q, func(v brVec) bool {
		if v[q-1].Sign() == 0 || brSupport(s, v) > nu {
			return false
		}
		normal = v
		return true
	})
	return normal, tried
}

type brFit struct {
	pivot                []int
	num                  brRows // numerator matrix by columns
	den                  *big.Int
	full, maxMiss, tried int
}

func brSelect(v brVec, pivot []int) brVec {
	z := make(brVec, len(pivot))
	for i, j := range pivot {
		z[i] = v[j]
	}
	return z
}

// With u<0, test strict majority. With known u and rescue enabled,
// enumerate only if neither a packing nor a reliable normal decides the step.
func brInfer(data brRows, u int, rescue bool) brFit {
	f := brFit{den: big.NewInt(1)}
	var relations brRows
	for j := range data[0] {
		q := len(f.pivot) + 1
		rows := make(brRows, len(data))
		for i, row := range data {
			rows[i] = append(brSelect(row, f.pivot), row[j])
		}
		s := brStrip(rows, 0)
		v := s.normal
		misses := len(rows)
		if v != nil && v[q-1].Sign() != 0 {
			misses = brSupport(rows, v)
		}
		nu := q * u
		pass := v != nil && v[q-1].Sign() != 0 &&
			((u < 0 && 2*misses < len(rows)) || (u >= 0 && misses <= nu))
		if !pass && u >= 0 && rescue && s.full <= nu {
			var tried int
			v, tried = brRescue(rows, nu)
			f.tried += tried
			if v != nil {
				misses = brSupport(rows, v)
				if misses > nu {
					panic("invalid short-list certificate")
				}
				pass = true
			}
		}
		if pass {
			f.maxMiss = max(f.maxMiss, misses)
		} else {
			f.pivot = append(f.pivot, j)
			f.full = s.full
			v = brUnit(q+1, q, big.NewInt(1))
			v[q-1] = big.NewInt(-1)
		}
		// v contains the relation [v_0 ... v_{k-1}, v_k].
		relations = append(relations, v)
		d := new(big.Int).Abs(v[len(v)-1])
		g := new(big.Int).GCD(nil, nil, d, f.den)
		f.den.Mul(f.den, d.Quo(d, g))
	}
	for _, v := range relations {
		k := len(v) - 1
		scale := new(big.Int).Quo(f.den, v[k])
		scale.Neg(scale)
		w := brZero(len(f.pivot))
		for i := range k {
			w[i].Mul(v[i], scale)
		}
		f.num = append(f.num, w)
	}
	return f
}
