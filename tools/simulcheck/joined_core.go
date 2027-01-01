package main

// Each weight selects a single member of a different triple.
type joinLayout struct {
	count        int
	pick, weight [12]int
}

func joinChoice(k int, short bool) (coupleRule, joinLayout) {
	if k < 1 || k > 1024 {
		panic("joined depth")
	}
	// Short products use b=256 or 280, so 4^4 <= b.
	v := coupleChoice(max(k, 385), k <= 640)
	var d joinLayout
	if v.m == 4 {
		d.count = 12
		if short {
			d.count = 8
		}
		for i := range d.count {
			d.pick[i] = 2 - i/4
			d.weight[i] = 1 << (2 * (i % 4))
			if d.pick[i] == 1 {
				d.weight[i] *= -1
			}
		}
	} else if short {
		d = joinLayout{5, [12]int{2, 2, 1, 0, 0}, [12]int{1, 16, -2, 1, 16}}
	} else {
		d = joinLayout{6, [12]int{2, 2, 1, 1, 0, 0}, [12]int{1, 16, -2, -32, 3, 48}}
	}
	v.g = d.count
	return v, d
}

func (d joinLayout) symbol(i, b int) int { return d.weight[i] * [3]int{b * b, -b, 1}[d.pick[i]] }

func (d joinLayout) predict(a, h, span, j int, x, y []float32) int64 {
	var sum int64
	for u, i := 0, j; i < h; u, i = u+1, i+span {
		k := d.pick[u]*h + i
		sum += int64(d.weight[u]) * (int64(x[k]) + int64(a)*int64(y[k]))
	}
	return sum
}

// If separate is false the checks occupy the last columns of each row.
func (d joinLayout) pack(v coupleRule, k, h int, right []int8, separate bool) ([]byte, []float32, []float32) {
	if h < 1 || len(right) != k*3*h {
		panic("joined shape")
	}
	span := v.checkWidth(h)
	width := 2*h + span
	var aux []float32
	if separate {
		width = 2 * h
		aux = make([]float32, k*span)
	}
	raw, code := make([]float32, k*width), make([]byte, k*h)
	for i := range k {
		in, out := right[i*3*h:][:3*h], raw[i*width:][:width]
		checks := out[2*h:]
		if separate {
			checks = aux[i*span:][:span]
		}
		for j := range h {
			x, y, z := int(in[j]), int(in[h+j]), int(in[2*h+j])
			code[i*h+j] = byte(x + 3*y + 9*z + 13)
			out[j], out[h+j] = float32(x+v.b*y)*scaledUnit, float32(y+v.b*z)*scaledUnit
			u := j / span
			checks[j%span] += scaledUnit * float32(d.weight[u]*int(in[d.pick[u]*h+j]))
		}
	}
	return code, raw, aux
}
