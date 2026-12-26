//go:build !armprobe

package indexpanel

import (
	"math/big"
	"math/bits"
)

// The rows of a chart have an identity submatrix on columns free.
// Every denominator stays odd, so an entry can also be represented
// exactly in the arithmetic of the 16-bit accumulation lanes.
type projectionChart struct {
	first  [256]bool
	active []int
	free   []int
	basis  [][]big.Rat
	k      int
}

func newProjectionChart(k int, cols, first []byte) *projectionChart {
	c := &projectionChart{k: k}
	var used [256]bool
	for _, v := range cols {
		used[v] = true
	}
	for j := 0; j < k; j++ {
		if used[j] {
			c.active = append(c.active, j)
		}
	}
	for _, v := range first {
		c.first[v] = true
	}
	return c
}

// Eliminate over the rationals, never with a numerical rank tolerance.
func (c *projectionChart) extend(selected []byte) bool {
	var present [256]bool
	for _, v := range selected {
		present[v] = true
	}
	row := make([]big.Rat, c.k)
	for _, x := range c.active {
		if present[x] != c.first[x] {
			v := int64(1)
			if c.first[x] {
				v = -1
			}
			row[x].SetInt64(v)
		}
	}
	for i, j := range c.free {
		c.eliminate(row, c.basis[i], j)
	}
	pivot := -1
	var minZeros uint
	for _, x := range c.active {
		if row[x].Sign() == 0 {
			continue
		}
		zeros := row[x].Num().TrailingZeroBits()
		if pivot < 0 || zeros < minZeros {
			pivot, minZeros = x, zeros
			if zeros == 0 {
				break
			}
		}
	}
	if pivot < 0 {
		return false
	}
	// The numerator of every other entry contains at least as
	// many factors of two as the pivot's. No even denominator survives.
	var scale big.Rat
	scale.Set(&row[pivot])
	for _, x := range c.active {
		if row[x].Sign() != 0 {
			row[x].Quo(&row[x], &scale)
		}
	}
	for _, prior := range c.basis {
		c.eliminate(prior, row, pivot)
	}
	c.free = append(c.free, pivot)
	c.basis = append(c.basis, row)
	return true
}

func (c *projectionChart) eliminate(v, b []big.Rat, k int) {
	if v[k].Sign() == 0 {
		return
	}
	var factor, term big.Rat
	factor.Set(&v[k])
	for _, j := range c.active {
		if b[j].Sign() != 0 {
			term.Mul(&factor, &b[j])
			v[j].Sub(&v[j], &term)
		}
	}
}

func (c *projectionChart) offset() []big.Rat {
	a := make([]big.Rat, c.k)
	for _, x := range c.active {
		if c.first[x] {
			a[x].SetInt64(1)
		}
	}
	for i, j := range c.free {
		if c.first[j] {
			for _, x := range c.active {
				a[x].Sub(&a[x], &c.basis[i][x])
			}
		}
	}
	return a
}

// A single deterministic packed equality tests every dropped column.
// Each residual is an integer after clearing its own denominators.
// Reserve enough low bits for its absolute bound. If the packed sum
// is zero, the low residual is zero, and induction handles the rest.
type projectionCheck struct {
	weights []big.Int
	small   []uint64
	total   uint
}

func (c *projectionChart) check() projectionCheck {
	a := c.offset()
	fixed := c.k
	v := projectionCheck{weights: make([]big.Int, c.k+1)}
	var retained [256]bool
	for _, j := range c.free {
		retained[j] = true
	}
	var den, gcd, mult, value, bound, shifted big.Int
	for _, x := range c.active {
		if retained[x] {
			continue
		}
		den.Set(a[x].Denom())
		for _, row := range c.basis {
			b := row[x].Denom()
			gcd.GCD(nil, nil, &den, b)
			den.Quo(&den, &gcd)
			den.Mul(&den, b)
		}
		// residual = den*(A[x] - offset[x] - sum A[j]*basis[j,x])
		bound.Set(&den)
		shifted.Lsh(&den, v.total)
		v.weights[x].Add(&v.weights[x], &shifted)
		for i := -1; i < len(c.free); i++ {
			r, j := &a[x], fixed
			if i >= 0 {
				r, j = &c.basis[i][x], c.free[i]
			}
			if r.Sign() == 0 {
				continue
			}
			mult.Quo(&den, r.Denom())
			value.Mul(r.Num(), &mult)
			shifted.Lsh(&value, v.total)
			v.weights[j].Sub(&v.weights[j], &shifted)
			bound.Add(&bound, value.Abs(&value))
		}
		v.total += uint(bound.BitLen())
	}
	if v.total <= 64 {
		v.small = make([]uint64, c.k+1)
		for i, x := range v.weights {
			v.small[i] = x.Uint64()
			if x.Sign() < 0 {
				v.small[i] = -v.small[i]
			}
		}
	}
	return v
}

func (v *projectionCheck) contains(cols []byte, scratch *big.Int) bool {
	if v.total == 0 {
		return true
	}
	if v.small != nil {
		t := v.small[len(v.small)-1]
		for _, x := range cols {
			t += v.small[x]
		}
		return t == 0
	}
	scratch.Set(&v.weights[len(v.weights)-1])
	for _, x := range cols {
		scratch.Add(scratch, &v.weights[x])
	}
	return scratch.Sign() == 0
}

func (a projectionInput) fit() (*projectionChart, error) {
	c := newProjectionChart(a.k, a.cols, a.row(0))
	var test projectionCheck
	var scratch big.Int
	dirty := true
	// Don't rebuild a certificate for every row of the initial sample.
	for i := 1; i < a.m; i++ {
		row := a.row(i)
		if i > 32 {
			if dirty {
				test = c.check()
				dirty = false
			}
			if test.contains(row, &scratch) {
				continue
			}
		}
		if c.extend(row) {
			dirty = true
			if len(c.free) > 32 {
				return nil, ErrShape
			}
		}
	}
	return c, nil
}

func projectionResidue(r *big.Rat) uint16 {
	if r.IsInt() && r.Num().BitLen() <= 64 {
		v := uint16(r.Num().Uint64())
		if r.Sign() < 0 {
			return -v
		}
		return v
	}
	var inv, mod big.Int
	mod.SetInt64(65536)
	if inv.ModInverse(r.Denom(), &mod) == nil {
		panic("even denominator in projection")
	}
	inv.Mul(&inv, r.Num())
	return uint16(inv.Mod(&inv, &mod).Uint64())
}

func projectionBytes(m, width int) int {
	// The product must fit an int before allocating.
	hi, lo := bits.Mul(uint(m), uint(width))
	if hi != 0 || lo > uint(^uint(0)>>1)-7 {
		return -1
	}
	return int((lo + 7) / 8)
}
