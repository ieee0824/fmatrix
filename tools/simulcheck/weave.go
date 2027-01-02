package main

import "fmatrix/internal/benchpair"

type weVariant struct {
	name   string
	kind   weKind
	policy wePolicy
	single bool
}
type wePolicy int

const (
	weScan wePolicy = iota
	weCached
	weBlind
)

func weVariants() []weVariant {
	return []weVariant{
		{"planes", wePlanes, weScan, false},
		{"weave", weSeven, weScan, false},
		{"padded", wePadded, weScan, false},
		{"flat", weFlat, weScan, false},
		{"flat8", weFlat8, weScan, false},
		{"checked", weSeven, weCached, false},
		{"single5", weSeven, weScan, true},
		{"blind", weSeven, weBlind, false},
	}
}

type wePlan struct {
	m, k, n, q, width int
	left              []byte
	right             [5][benchpair.Changes][]byte
	normal, blind     weTables
	check             scaledPlan
	limit             int
	denseRow          bool
}

func weDenseRow(left []byte, m, k, limit int) bool {
	if k <= limit {
		return false
	}
	for i := range m {
		if waveWeight(left, i*k, k) > limit {
			return true
		}
	}
	return false
}

func (r *rowData) wePlan() *wePlan {
	if r.m < 1 || r.m > 1<<15 || r.k < 1 || r.k > 1152 || r.n < 240 || r.n > 1<<15 || r.n%240 != 0 {
		panic("weave dimensions")
	}
	q := r.n / 24
	p := &wePlan{m: r.m, k: r.k, n: r.n, q: q, width: 9 * q, left: storePlain(r.a)}
	p.normal.init(weRule(r.k, false))
	p.blind.init(weRule(r.k, true))
	lo, mid := p.normal.rule.limits()
	p.limit = min(lo, mid)
	p.denseRow = weDenseRow(p.left, p.m, p.k, p.limit)
	for f := weSeven; f <= wePlanes; f++ {
		stride := f.stride(q)
		for j, b := range r.b {
			enc := make([]byte, p.k*stride)
			for l := range p.k {
				f.store(enc[l*stride:], b[l*p.n:], q)
			}
			p.right[f][j] = enc
		}
	}
	p.check = scaledPlan{h: 8 * q, q: q, width: 9 * q, scratch: make([]float32, 9*q), delta: make([]float32, q)}
	return p
}

type weStats struct {
	weRetry
	calls, peak int
	blind       bool
}

func (p *wePlan) choose(policy wePolicy) (t *weTables) {
	blind := policy == weBlind
	if policy == weCached {
		blind = p.denseRow
	}
	if policy == weScan {
		blind = weDenseRow(p.left, p.m, p.k, p.limit)
	}
	t = &p.normal
	if blind {
		t = &p.blind
	}
	p.check.rule = t.rule
	for i := range 8 {
		p.check.beta[i] = -scaledUnit * float32(t.rule.weights[i])
	}
	return
}

func (p *wePlan) panels(t *weTables, f weKind, a, b []float32, j, at, d int) {
	if d == p.k {
		readPlain(a, p.left)
	} else {
		for i := range p.m {
			readRoomPanel(a[i*d:][:d], p.left, i*p.k+at)
		}
	}
	stride := f.stride(p.q)
	right := p.right[f][j]
	for l := range d {
		t.row(b[l*p.width:][:p.width], right[(l+at)*stride:][:stride], p.q, f)
	}
}
