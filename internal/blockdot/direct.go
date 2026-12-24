package blockdot

// Direct keeps distance-one pairs, shifting an unpaired final column
// back one slot. Both dense right rows are then always addressable
// except for a segment of length one, which is handled separately.
type Direct struct{ a *Near }

func (d *Direct) Bytes() int   { return d.a.Bytes() }
func (d *Direct) Records() int { return d.a.Records() }

func PackDirect(src []int8, m, k int) (*Direct, error) {
	a, err := PackNear(src, m, k, 1)
	if err != nil {
		return nil, err
	}
	g := 1 + (k-1)/pairEntries
	for i := range m {
		for h := range g {
			slot := i*g + h
			end := a.ends[slot]
			if end == 0 || slot > 0 && a.ends[slot-1] == end {
				continue
			}
			n := min(k-h*pairEntries, pairEntries)
			w := a.items[end-1]
			if n > 1 && int(w>>18) == n-1 {
				a.items[end-1] = uint32(n-2)<<18 | (w&255)<<8
			}
		}
	}
	return &Direct{a}, nil
}

func (d *Direct) Mul4(dst []int32, b []int8) error {
	if d == nil || d.a == nil || !panelShape(d.a.m, d.a.k) || len(dst) != d.a.m*4 || len(b) != d.a.k*4 {
		return ErrShape
	}
	a := d.a
	if len(a.items) == 0 {
		clear(dst)
		return nil
	}
	lo := 0
	if a.k <= pairEntries {
		if streamRaw(dst, b, a.items, a.ends, true) {
			return nil
		}
		for i, v := range a.ends {
			hi := int(v)
			directPanel(a.items[lo:hi], b).put(dst, i)
			lo = hi
		}
		return nil
	}
	g := 1 + (a.k-1)/pairEntries
	for i := range a.m {
		var sums lanes
		for h, v := range a.ends[i*g : (i+1)*g] {
			hi := int(v)
			part := b[4*h*pairEntries : min(4*(h+1)*pairEntries, len(b))]
			sums.add(directPanel(a.items[lo:hi], part))
			lo = hi
		}
		sums.put(dst, i)
	}
	return nil
}

func scalarDirectPanel(items []uint32, b []int8) (out lanes) {
	for _, v := range items {
		j := 4 * int(v>>18)
		for t := range 4 {
			out[t] += int32(int8(v)) * int32(b[j+t])
			if int8(v>>8) != 0 {
				out[t] += int32(int8(v>>8)) * int32(b[j+4+t])
			}
		}
	}
	return
}

// The byte control uses two pairs per group of four columns:
// (0,2) and (1,3), matching the even and odd SXTB16 lanes.
func (u *Uniform) WorkLen4() int { return 128 * u.blocks }

func (u *Uniform) Right4(b []int8, buf []uint32) error {
	if u == nil || u.raw == nil || !panelShape(u.m, u.k) || len(b) != 4*u.k || len(buf) < u.WorkLen4() {
		return ErrShape
	}
	denseRight4(b, buf[:u.WorkLen4()])
	return nil
}

func denseRight4(b []int8, buf []uint32) {
	k := len(b) / 4
	n := k / 4
	if n != 0 {
		denseTable(b[:16*n], buf[:8*n])
	}
	clear(buf[8*n:])
	for j := 4 * n; j < k; j++ {
		for t := range 4 {
			pos := 8*n + 4*(j&1) + t
			buf[pos] |= uint32(uint16(int16(b[4*j+t]))) << (16 * ((j >> 1) & 1))
		}
	}
}

func (u *Uniform) Mul4(dst []int32, buf []uint32) error {
	if u == nil || u.raw == nil || !panelShape(u.m, u.k) || len(dst) != 4*u.m || len(buf) < u.WorkLen4() {
		return ErrShape
	}
	stride := Width * u.blocks
	for i := range u.m {
		densePanel(u.raw[i*stride:(i+1)*stride], buf).put(dst, i)
	}
	return nil
}

func scalarDenseTable(b []int8, buf []uint32) {
	for i := 0; i < len(b); i += 16 {
		scalarPairs(b[i:i+8], b[i+8:i+16], buf[i/2:])
	}
}

func scalarDensePanel(row []int8, buf []uint32) (out lanes) {
	for j := 0; j < len(row); j += 4 {
		for t := range 8 {
			v := buf[2*j+t]
			out[t%4] += int32(row[j+t/4])*int32(int16(v)) + int32(row[j+t/4+2])*int32(int16(v>>16))
		}
	}
	return
}
