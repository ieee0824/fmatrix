package tritcarry

// EdgePlan chooses one representation at pack time for a fixed right
// width. The rule was fitted on a small M2 panel. This is an experiment,
// not a default dispatch policy.
type EdgePlan struct {
	n     int
	cover *CoverPlan
	nine  *NinePlan
}

func edgeCover(m, k, n int) bool {
	r := m % 18
	if r >= 16 {
		return true
	}
	return k >= 1024 && r >= 8 && (n != 2 || r <= 12)
}

// PackEdge owns one packed left. As with PackCover, the byte limit is
// the payload of PackNine. No enumeration or trial multiplications.
func PackEdge(a []int8, m, k, n int) (*EdgePlan, error) {
	if n != 1 && n != 2 && n != 4 {
		return nil, ErrShape
	}
	p := &EdgePlan{n: n}
	var err error
	if edgeCover(m, k, n) {
		p.cover, err = PackCover(a, m, k)
	} else {
		p.nine, err = PackNine(a, m, k)
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (p *EdgePlan) Bytes() int {
	if p.cover != nil {
		return p.cover.Bytes()
	}
	return p.nine.Bytes()
}

func (p *EdgePlan) WorkLen() int {
	if p.cover != nil {
		return p.cover.WorkLen(p.n)
	}
	return p.nine.WorkLen(p.n)
}

// Mul computes the product in row order. The destination, work space
// and right operand must be disjoint. The plan is read-only.
func (p *EdgePlan) Mul(dst []int32, b, w []int8) error {
	if p == nil || p.cover == nil && p.nine == nil {
		return ErrShape
	}
	if p.cover != nil {
		return p.cover.Mul(dst, b, p.n, w)
	}
	rows := 36
	if p.n == 4 {
		rows = 18
	}
	return p.nine.Mul(dst, b, p.n, rows, w)
}
