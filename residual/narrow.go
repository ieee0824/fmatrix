package residual

// Small products keep the active row in local scalars. Updating an
// output slice and calling the long-vector kernel for every nonzero
// costs more than the arithmetic at these widths.
func (l Left) scalar(c, b []float32) {
	s := &l.data
	var prev float32
	for i, link := range s.parent {
		var v float32
		for h := s.offset[i]; h < s.offset[i+1]; h++ {
			v += float32(s.value[h] * b[s.index[h]])
		}
		if link == int32(i) {
			v += prev
		} else if link > 0 {
			v += c[link-1]
		} else if link < 0 {
			v -= c[-link-1]
		}
		c[i], prev = v, v
	}
}

func (p *Baseline) scalar(c, b []float32) {
	var y float32
	for i, mid := range p.split {
		for h := p.offset[i]; h < mid; h++ {
			e := p.entries[h]
			y += float32(e.x * b[e.j])
		}
		z := y
		for h := mid; h < p.offset[i+1]; h++ {
			e := p.entries[h]
			z += float32(e.x * b[e.j])
		}
		c[i] = z
	}
}

type lanes struct{ a, b, c, d float32 }

func (v *lanes) add(x float32, src []float32) {
	switch len(src) {
	case 4:
		v.d += float32(x * src[3])
		fallthrough
	case 3:
		v.c += float32(x * src[2])
	}
	v.b += float32(x * src[1])
	v.a += float32(x * src[0])
}

func (v lanes) store(out []float32) {
	switch len(out) {
	case 4:
		out[3] = v.d
		fallthrough
	case 3:
		out[2] = v.c
	}
	out[1], out[0] = v.b, v.a
}

func (p *Baseline) narrow(c, b []float32, n int) {
	var y lanes
	for i, mid := range p.split {
		for h := p.offset[i]; h < mid; h++ {
			e := p.entries[h]
			t := int(e.j) * n
			y.add(e.x, b[t:t+n])
		}
		z := y
		for h := mid; h < p.offset[i+1]; h++ {
			e := p.entries[h]
			t := int(e.j) * n
			z.add(e.x, b[t:t+n])
		}
		z.store(c[i*n : (i+1)*n])
	}
}

func (l Left) narrow(c, b []float32, n int) {
	s := &l.data
	var prev lanes
	var last int32
	for pos := range l.m {
		i := s.vertex(pos)
		first, end, link := s.offset[i], s.offset[i+1], s.parent[i]
		out := c[i*n : (i+1)*n]
		// A single change to the immediately preceding live result
		// needs no reload and no addition of a zero partial sum.
		if link == last && first+1 == end {
			t := int(s.index[first]) * n
			prev.add(s.value[first], b[t:t+n])
			prev.store(out)
			last = int32(i + 1)
			continue
		}
		var v lanes
		for h := first; h < end; h++ {
			t := int(s.index[h]) * n
			v.add(s.value[h], b[t:t+n])
		}
		if link == last {
			v.a += prev.a
			v.b += prev.b
			v.c += prev.c
			v.d += prev.d
		} else if link != 0 {
			sign := float32(1)
			if link < 0 {
				sign = -1
				link = -link
			}
			t := (int(link) - 1) * n
			v.add(sign, c[t:t+n])
		}
		v.store(out)
		prev, last = v, int32(i+1)
	}
}
