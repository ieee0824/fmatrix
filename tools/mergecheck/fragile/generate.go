package main

import "fmt"

// H*G=6I. All entries are nonzero and H is not orthogonal.
var h8 = [8][8]int64{
	{1, 1, 1, 1, 1, 1, 1, 1},
	{1, 1, 1, -1, -1, -1, 1, -1},
	{1, -1, -1, 1, -1, -1, 1, 1},
	{1, -1, 1, -1, 1, -1, -1, -1},
	{1, 1, 1, 1, -1, -1, 1, 1},
	{1, 1, 1, 1, 1, -1, 1, -1},
	{1, 1, -1, 1, 1, 1, -1, 1},
	{1, 1, 1, 1, 1, 1, -1, -1},
}

var g8 = [8][8]int64{
	{1, 2, 2, 1, -1, -1, 1, 1},
	{-1, 1, -2, -1, 1, 1, 2, -1},
	{1, -1, -1, 1, 2, -1, -2, 1},
	{-1, -2, 1, -1, 1, 1, -1, 2},
	{1, -1, -1, 1, -1, 2, 1, -2},
	{2, 1, 1, -1, -2, -2, -1, 2},
	{2, 1, 1, -1, -2, 1, -1, -1},
	{1, -1, -1, 1, 2, -1, 1, -2},
}

// Keep the stream identical to the independent small integer check.
type source uint32

func (s *source) next() uint32 {
	x := uint32(*s)
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	*s = source(x)
	return x
}

func (s *source) perm(n int) []int {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j := int(s.next() % uint32(i+1))
		p[i], p[j] = p[j], p[i]
	}
	return p
}

type frame struct {
	f, g  []int64
	scale int64
}

func (s *source) frame(r int) frame {
	if r == 1 {
		return frame{[]int64{1}, []int64{1}, 1}
	}
	q, scale := 8, int64(6)
	if r%8 != 0 {
		q, scale = 2, 2
	}
	size := r / q
	children := make([]frame, q)
	for c := range children {
		children[c] = s.frame(size)
	}
	x := frame{make([]int64, r*r), make([]int64, r*r), scale * children[0].scale}
	for b := range size {
		order := s.perm(q - 1)
		for c := range q {
			p, sign := 0, int64(1)
			if c > 0 {
				p = order[c-1] + 1
				if s.next()&1 != 0 {
					sign = -1
				}
			}
			for a := range q {
				u, v := h8[a][p], g8[p][a]
				if q == 2 {
					u, v = 1, 1
					if a == 1 && p == 1 {
						u, v = -1, -1
					}
				}
				for z := range size {
					i, j := a*size+b, c*size+z
					x.f[i*r+j] = sign * u * children[c].f[b*size+z]
					x.g[j*r+i] = sign * v * children[c].g[z*size+b]
				}
			}
		}
	}
	return x
}

func (s *source) codes(r, k int, pooled bool) []int64 {
	a := make([]int64, r*r*r)
	for q := range r {
		for start := 0; start < r; start += k {
			labels := s.perm(1 << k)
			for i := range r {
				key := i
				if pooled {
					key /= k
				}
				for bit := range k {
					j := start + bit
					v := int64(4 + 6*((labels[key]>>bit)&1))
					if i == j {
						v++
					}
					a[(q*r+i)*r+j] = v
				}
			}
		}
	}
	return a
}

type instance struct {
	r, n, k     int
	a, b, s, t  []int64
	sign, first []int64
	scale       int64
}

func factor(j int) int64 {
	if j == 0 {
		return 1
	}
	return 3
}

func generate(r int, pooled bool, seed uint32) (instance, error) {
	if (r != 8 && r != 16 && r != 32) || seed == 0 {
		return instance{}, fmt.Errorf("choose r=8,16,32 and a nonzero seed")
	}
	k := 1
	for 1<<k < r {
		k *= 2
	}
	n := r * r
	gen := source(seed)
	x := instance{r: r, n: n, k: k, a: make([]int64, n*n), b: make([]int64, n*n)}
	local := make([]frame, r)
	x.sign, x.first = make([]int64, r), make([]int64, r)
	for j := range r {
		f := gen.frame(r)
		if j == 0 {
			x.scale = f.scale
			for p := range r {
				x.sign[p] = 1
				if f.g[p] < 0 {
					x.sign[p] = -1
				}
				x.first[p] = f.g[p] * x.sign[p]
			}
		}
		for i := range r {
			if f.f[i*r] != 1 || f.g[i]*x.sign[i] != x.first[i] || x.first[i] == 0 {
				return instance{}, fmt.Errorf("frame %d orientation at %d", j, i)
			}
			for p := range r {
				var dot int64
				for z := range r {
					dot += f.f[i*r+z] * f.g[z*r+p]
				}
				if i == p && dot != x.scale || i != p && dot != 0 {
					return instance{}, fmt.Errorf("frame %d inverse at %d,%d", j, i, p)
				}
			}
		}
		local[j] = f
	}
	x.s, x.t = gen.codes(r, k, pooled), gen.codes(r, k, pooled)
	for i := range n {
		for j, f := range local {
			q, p := i/r, (i/r+j)%r
			for z := range r {
				pos := j*r + z
				a := factor(j) * x.s[i*r+j] * f.f[q*r+z]
				b := x.t[i*r+j] * f.g[z*r+p] * x.sign[p]
				if a == 0 || b == 0 || a < -33 || a > 33 || b < -22 || b > 22 {
					return instance{}, fmt.Errorf("coefficient range at %d,%d", i, pos)
				}
				x.a[i*n+pos], x.b[pos*n+i] = a, b
			}
		}
	}
	return x, nil
}

func (x *instance) flip() []int64 {
	b := append([]int64(nil), x.b...)
	for j := 0; j < x.r; j += x.k / 2 {
		for i := range x.n {
			z := j*x.r*x.n + i
			b[z] = -b[z]
		}
	}
	return b
}

// A second oracle, used solely to validate the generated instances.
func (x *instance) verify(y []int64, flipped bool) error {
	r := x.r
	for i := range x.n {
		for l := range x.n {
			q, u := i/r, l/r
			j := (q - u + r) % r
			v := x.scale * x.sign[q] * factor(j) * x.s[i*r+j] * x.t[l*r+j]
			if flipped {
				for h := 0; h < r; h += x.k / 2 {
					v -= 2 * x.first[(u+h)%r] * factor(h) * x.s[i*r+h] * x.t[l*r+h]
				}
			}
			if v != y[i*x.n+l] || v == 0 || flipped && v%3 == 0 {
				return fmt.Errorf("generator identity at %d,%d: dense=%d expected=%d", i, l, y[i*x.n+l], v)
			}
		}
	}
	return nil
}
