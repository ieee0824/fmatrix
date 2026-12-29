package cutplan

import (
	"math/big"
	"math/rand/v2"
	"testing"
)

// This checks the integer reduction down to synchronized products
// of binary unit shears. The last transform is evaluated directly.
func diagonal(x, y *big.Int) matrix {
	a := zeros(2, 2)
	a.at(0, 0).Set(x)
	a.at(1, 1).Set(y)
	return a
}
func scaled(a matrix, x *big.Int) matrix {
	b := zeros(a.rows, a.cols)
	for i := range a.v {
		b.v[i].Mul(&a.v[i], x)
	}
	return b
}
func coprime(x, m *big.Int) bool {
	return new(big.Int).GCD(nil, nil, x, m).Cmp(big.NewInt(1)) == 0
}

type shearPlan struct {
	factors []matrix // matrix order, i.e. the rightmost acts first
	weight  big.Int
	count   int
}

// Add the shear C/B, absorbing the extra integer into the common
// weight. Use direct search for small test inputs, including even m.
func (s *shearPlan) shear(c, b, m *big.Int, lower bool) {
	if c.Sign() == 0 {
		return
	}
	one := big.NewInt(1)
	if b.Sign() == 0 || !coprime(b, m) {
		panic("bad denominator")
	}
	emit := func(p, q *big.Int) {
		z := eye(2)
		z.at(0, 1).SetInt64(1)
		d, e := diagonal(p, q), diagonal(q, p)
		if lower {
			d, e = e, d
			z = z.tr()
		}
		s.factors = append(s.factors, d, z, e)
		s.weight.Mul(&s.weight, p)
		s.weight.Mul(&s.weight, q)
		s.count++
	}
	if m.Cmp(one) == 0 {
		emit(c, b)
		return
	}
	y := new(big.Int).Set(c)
	if m.Bit(0) == 0 && c.Bit(0) != 0 {
		emit(one, one)
		y.Sub(y, b)
	}
	x := new(big.Int)
	for {
		x.Add(x, one)
		y.Sub(y, b)
		if coprime(x, m) && coprime(y, m) {
			break
		}
	}
	emit(x, one)
	emit(y, b)
}

// Return a product of diagonals and at most nine unit shears with
// total value lambda*A, gcd(lambda,m)=1. No pivot of A is required.
func integerize(a matrix, m *big.Int) shearPlan {
	b, d := a.at(0, 1), a.at(1, 1)
	g := new(big.Int).GCD(nil, nil, a.at(0, 0), a.at(1, 0))
	u, v := big.NewInt(1), new(big.Int)
	if g.Sign() != 0 {
		u.Quo(a.at(0, 0), g)
		v.Quo(a.at(1, 0), g)
	}
	p, q := new(big.Int).Set(u), new(big.Int).Set(b)
	shift := new(big.Int)
	for p.Sign() == 0 || !coprime(p, m) {
		shift.Add(shift, big.NewInt(1))
		p.Add(p, v)
		q.Add(q, d)
	}
	det := new(big.Int).Sub(new(big.Int).Mul(u, d), new(big.Int).Mul(v, b))
	s := shearPlan{}
	s.weight.Set(p)
	s.shear(shift.Neg(shift), big.NewInt(1), m, false)
	s.shear(v, p, m, true)
	s.factors = append(s.factors, diagonal(new(big.Int).Mul(p, p), det))
	s.shear(q, p, m, false)
	s.factors = append(s.factors, diagonal(g, big.NewInt(1)))
	return s
}
func (s shearPlan) check(t *testing.T, a matrix, m *big.Int) matrix {
	out := eye(2)
	for _, b := range s.factors {
		out = out.mul(b)
	}
	if s.count > 9 || !out.equal(scaled(a, &s.weight)) || s.weight.Sign() == 0 || !coprime(&s.weight, m) {
		t.Fatal("invalid shear decomposition", m, &s.weight)
	}
	return out
}
func kron(a, b matrix) matrix {
	c := zeros(a.rows*b.rows, a.cols*b.cols)
	for i := range a.rows {
		for j := range a.cols {
			c.copyIn(i*b.rows, j*b.cols, scaled(b, a.at(i, j)))
		}
	}
	return c
}

func TestIntegralShears(t *testing.T) {
	for _, m := range []int64{1, 2, 12, 27, 105, 2310} {
		for i := range 2401 {
			a := enumerated(2, 2, i, 7)
			integerize(a, big.NewInt(m)).check(t, a, big.NewInt(m))
		}
	}
	rng := rand.New(rand.NewPCG(184, 10))
	for k := 1; k <= 5; k++ {
		for z := range 20 {
			product := eye(1)
			axes := make([]matrix, k)
			for i := range axes {
				axes[i] = sample(rng, 2, 2)
				product = kron(product, axes[i])
			}
			pass := func(m *big.Int) (matrix, *big.Int) {
				out, weight := eye(1), big.NewInt(1)
				for _, a := range axes {
					s := integerize(a, m)
					out = kron(out, s.check(t, a, m))
					weight.Mul(weight, &s.weight)
				}
				return out, weight
			}
			a, m1 := pass(big.NewInt(1))
			b, m2 := pass(new(big.Int).Abs(m1))
			var x, y, g big.Int
			g.GCD(&x, &y, m1, m2)
			a, b = scaled(a, &x), scaled(b, &y)
			for i := range a.v {
				a.v[i].Add(&a.v[i], &b.v[i])
			}
			if g.Cmp(big.NewInt(1)) != 0 || !a.equal(product) {
				t.Fatal("whole product", k, z, m1, m2)
			}
		}
	}
}
