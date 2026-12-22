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
		for j := 0; j < b.n; {
			cols := groupSize(b.n-j, 3)
			dst, x := &c[i*b.n+j], &b.data[j*b.pitch]
			blocks, step := p.pitch/16, 4*b.n
			if scaled {
				switch cols {
				case 3:
					stripScaled3(dst, data, x, strips, blocks, step)
				case 2:
					stripScaled2(dst, data, x, strips, blocks, step)
				default:
					dotScaled(dst, data, x, strips, blocks, step)
				}
			} else {
				switch cols {
				case 3:
					stripShift3(dst, data, x, strips, blocks, step)
				case 2:
					stripShift2(dst, data, x, strips, blocks, step)
				default:
					dotShift(dst, data, x, strips, blocks, step)
				}
			}
			j += cols
		}
	}
	return true
}

// MulSerial keeps the original one-column loop in the benchmark.
func (a *Left) MulSerial(c []int32, b *Right) error {
	if err := a.validate(c, b); err != nil {
		return err
	}
	first := a.nativeGroup(c, b, 1)
	if first < a.m {
		a.portable(c, b, first)
	}
	return nil
}

func (p *Extracted) expand(x []int8) bool {
	expand4(&x[0], &p.data[0], len(p.data)/64)
	return true
}
