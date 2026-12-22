//go:build benchcontrol && !purego

package lowbit

//go:noescape
func dotShift(dst *int32, data, x *int8, strips, blocks, step int)

//go:noescape
func dotScaled(dst *int32, data, x *int8, strips, blocks, step int)

//go:noescape
func expand4(dst, data *int8, blocks int)

func (p *Extracted) direct(c []int32, b *Right, scaled bool) bool {
	if !HasDot() {
		return false
	}
	panel := panelRows(p.m, b.n, 4, p.pitch)
	for i := 0; i < p.m; i += panel {
		data := &p.data[i/8*4*p.pitch]
		strips := min(p.m-i, panel) / 8
		for j := range b.n {
			dst, x := &c[i*b.n+j], &b.data[j*b.pitch]
			if scaled {
				dotScaled(dst, data, x, strips, p.pitch/16, b.n*4)
			} else {
				dotShift(dst, data, x, strips, p.pitch/16, b.n*4)
			}
		}
	}
	return true
}

func (p *Extracted) expand(x []int8) bool {
	expand4(&x[0], &p.data[0], len(p.data)/64)
	return true
}
