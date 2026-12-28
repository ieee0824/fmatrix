package ternary

// The full 128-column reader and the narrower inner remainder are
// selected independently. Every row block of a given inner panel uses
// the same number of output lanes, so B is gathered at most once.
type vectorReader interface {
	Mul1([]int32, []int8) error
	Mul2([]int32, []int8) error
	Mul3([]int32, []int8) error
}

// The pooled one-to-three-coefficient stream has only 1/2/4 readers.
type tailTriple interface {
	WorkLen3() int
	Mul3([]int32, []int8, []uint32) error
}
type tailReader interface {
	WorkLen1() int
	WorkLen2() int
	Mul1([]int32, []int8, []uint32) error
	Mul2([]int32, []int8, []uint32) error
}

// n==0 requests the maximum scratch for a strided group of four and
// any final fragment. Narrow kernels never need more table than Mul4.
func (p *Plan) lanes(k, n int) int {
	if n == 0 || n == 4 {
		return 4
	}
	if k < width {
		if n == 3 && k <= 3 && p.strategy == Pooled {
			return 4
		}
		return n
	}
	if p.strategy == Vector {
		return n
	}
	return 4
}

func words(r reader, lanes int) int {
	if lanes == 4 {
		return r.WorkLen4()
	}
	if s, ok := r.(tailReader); ok {
		if lanes == 1 {
			return s.WorkLen1()
		}
		if lanes == 3 {
			return r.(tailTriple).WorkLen3()
		}
		return s.WorkLen2()
	}
	return 0
}

func runBlock(r reader, out []int32, b []int8, table []uint32, lanes int) error {
	if lanes == 4 {
		return r.Mul4(out, b, table)
	}
	if t, ok := r.(vectorReader); ok {
		switch lanes {
		case 1:
			return t.Mul1(out, b)
		case 2:
			return t.Mul2(out, b)
		default:
			return t.Mul3(out, b)
		}
	}
	if lanes == 1 {
		return r.(tailReader).Mul1(out, b, table)
	}
	if lanes == 3 {
		return r.(tailTriple).Mul3(out, b, table)
	}
	return r.(tailReader).Mul2(out, b, table)
}
