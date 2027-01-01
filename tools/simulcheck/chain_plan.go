package main

func (r *rowData) chainPlan() *chainRows {
	h := r.m / 3
	rows := h + h/chainTile*chainChecks
	p := &chainRows{h: h, weight: make([]int, r.m), left: make([]float32, rows*r.k),
		product: make([]float32, rows*r.n), verify: make([]float32, chainChecks*r.n),
		previous: make([]float32, r.n), outerMatrix: make([]float32, chainLen*chainExtra)}
	p.pack(r)
	for i, row := range p.coeff {
		for j, v := range row {
			p.outerMatrix[i*chainExtra+j] = float32(v)
		}
	}
	return p
}
