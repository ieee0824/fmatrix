package main

// The comparison has identical features and uses the same table of
// coefficient vectors. Generation works in Z / 2^64 Z. Converting the
// wrapped bits through int64 gives the signed representative.
func start(symbol byte) uint64 {
	w := uint64(symbol)
	sq := w * w
	fourth := sq * sq
	return fourth * fourth * sq * w
}

func generator(symbol byte) (v scores) {
	w, z := uint64(symbol), start(symbol)
	for k := range classes {
		v[k] = float64(int64(z))
		z *= w
	}
	return
}

func addRow(acc *scores, r *scores, a float64) {
	acc[0] += float64(a * r[0])
	acc[1] += float64(a * r[1])
	acc[2] += float64(a * r[2])
	acc[3] += float64(a * r[3])
	acc[4] += float64(a * r[4])
	acc[5] += float64(a * r[5])
	acc[6] += float64(a * r[6])
	acc[7] += float64(a * r[7])
	acc[8] += float64(a * r[8])
	acc[9] += float64(a * r[9])
}

type alphabet [features]byte

func addGenerated(acc *scores, symbol byte, a float64) {
	z := start(symbol)
	for k := range acc {
		acc[k] += float64(a * float64(int64(z)))
		z *= uint64(symbol)
	}
}

func (b *alphabet) streamed(x *input) (s scores) {
	for i, v := range x {
		addGenerated(&s, b[i], float64(v))
	}
	return
}

type dense [features]scores

func expand(b *alphabet) (d dense) {
	for i, v := range b {
		d[i] = generator(v)
	}
	return
}
func (d *dense) dot(x *input) (s scores) {
	for i, v := range x {
		addRow(&s, &d[i], float64(v))
	}
	return
}

// Store one small program per distinct symbol, even when several
// different programs could generate the same coefficient vector.
type short struct {
	indices [features]byte
	code    []byte
}

type combined struct {
	short
	rows []scores
}

func shorten(b *alphabet) short {
	var ids [256]byte
	var plan short
	for i, v := range b {
		if ids[v] == 0 {
			plan.code = append(plan.code, v)
			ids[v] = byte(len(plan.code))
		}
		plan.indices[i] = ids[v] - 1
	}
	return plan
}

func compile(b *alphabet) combined {
	plan := combined{short: shorten(b)}
	plan.rows = make([]scores, len(plan.code))
	for j, v := range plan.code {
		plan.rows[j] = generator(v)
	}
	return plan
}

func (p *combined) indexed(x *input) (s scores) {
	for i, v := range x {
		addRow(&s, &p.rows[p.indices[i]], float64(v))
	}
	return
}

func (p *short) reduce(x *input) (z [features]float64) {
	for j, v := range x {
		z[p.indices[j]] += float64(v)
	}
	return
}
func (p *combined) grouped(x *input) (s scores) {
	z := p.reduce(x)
	for j := range p.rows {
		addRow(&s, &p.rows[j], z[j])
	}
	return
}
func (p *short) compact(x *input) (s scores) {
	z := p.reduce(x)
	for j, v := range p.code {
		addGenerated(&s, v, z[j])
	}
	return
}

func (s *scores) decision() int {
	best := 0
	for i := 1; i < len(s); i++ {
		if s[i] < s[best] {
			best = i
		}
	}
	return best
}
