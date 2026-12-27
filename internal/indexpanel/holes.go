//go:build !armprobe || holesprobe

package indexpanel

// B[p] is used only for 21 columns. If the pivot itself is absent,
// replacing the other four omitted rows by their differences handles
// that case without any per-row test. All other cases use p=0 in value.
func (p *Holes) laneTable(b []int8, w []uint32) {
	var anchor, constant quad
	if len(p.active) == 21 {
		for j := range 4 {
			anchor[j] = int64(b[4*int(p.active[20])+j])
		}
	}
	var delta [32]uint64
	for i, x := range p.active {
		var v quad
		for j := range 4 {
			t := int64(b[4*int(x)+j])
			constant[j] += t
			v[j] = 2 * (anchor[j] - t)
		}
		delta[i] = v.lanes()
	}
	for j := range 4 {
		constant[j] -= 5 * anchor[j]
	}
	seed := constant.lanes()
	if holeTableNative(w, p.recipes, &delta, seed) {
		return
	}
	for i, key := range p.recipes {
		u := roundAdd(seed, delta[key>>10], false)
		v := roundAdd(delta[key>>5&31], delta[key&31], false)
		putRoundEntry(w, i, roundAdd(u, v, false))
	}
}

// Both records have positive sign. The only low bit lost by the
// shared floor division is restored once per result, before unpacking.
func (p *Holes) digitTable(b []int8, w []uint32) int64 {
	var anchor int64
	if len(p.active) == 21 {
		anchor = phaseInput(b[4*int(p.active[20]):], 0)
	}
	seed := int64(phaseBias) - 5*anchor
	var delta [32]int64
	for i, x := range p.active {
		v := phaseInput(b[4*int(x):], 0)
		seed += v
		delta[i] = anchor - v
	}
	value := func(key uint16) uint64 {
		return uint64((seed >> 1) + delta[key>>10] + delta[key>>5&31] + delta[key&31])
	}
	for i := 0; i < len(p.recipes); i += 2 {
		phasePair((*[3]uint32)(w[3*(i/2):]), value(p.recipes[i]), value(p.recipes[i+1]))
	}
	return seed & 1
}

func (p *Holes) row(i int) (int, int) {
	if p.stride == 2 {
		return int(p.data[2*i]), p.second + int(p.data[2*i+1])
	}
	z := p.data[3*i : 3*i+3]
	return int(z[0]) | int(z[1]&15)<<8, int(z[1]>>4) | int(z[2])<<4
}

func (p *Holes) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	var correction int64
	if p.six {
		correction = p.digitTable(b, w)
	} else {
		p.laneTable(b, w)
	}
	done := p.holeNative(dst, w, correction)
	for i := done; i < p.m; i++ {
		a, b := p.row(i)
		if p.six {
			phaseOutput(dst, i, phaseGet(w, a)+phaseGet(w, b)+correction)
		} else {
			x, y := roundEntry(w, a), roundEntry(w, b)
			for j := range 4 {
				dst[4*i+j] = (int32(int16(x)) + int32(int16(y))) >> 1
				x >>= 16
				y >>= 16
			}
		}
	}
	return nil
}
