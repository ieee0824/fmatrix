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

// MulScalarTail preserves the first vector kernel for paired comparisons.
func (a *Left) MulScalarTail(c []int32, x []int8) error {
	if !HasDot() || a.m < 8 || a.k%16 == 0 || (a.width != 4 && a.width != 8) || len(x) != a.k || len(c) != a.m {
		return a.MulVec(c, x)
	}
	var s [1]int32
	if a.width != 8 {
		s[0] = vectorSum(x)
	}
	b := Right{k: a.k, n: 1, width: 8, pitch: a.k, data: x, sum: s[:]}
	if err := a.validate(c, &b); err != nil {
		return err
	}
	rows := 0
	if a.k >= 16 {
		rows = a.m &^ 7
		a.partialVec(c, &b, rows)
	}
	if rows < a.m {
		a.portable(c, &b, rows)
	}
	return nil
}

func (a *Left) partialVec(c []int32, b *Right, rows int) {
	blocks := a.k / 16
	last := b.data[blocks*16:]
	correction := (b.sum[0] - scalarSum(last)) << 3
	for i := 0; i < rows; i += 8 {
		start := i / 8 * a.width * a.pitch
		if a.width == 4 {
			dot4(&c[i], &a.data[start], &b.data[0], 1, blocks, 4, correction)
		} else {
			dot8(&c[i], &a.data[start], &b.data[0], 1, blocks, 4)
		}
		offset := start + blocks*a.width*16
		tail := a.data[offset : offset+a.width*16]
		for g := range 8 {
			idx := (g % a.width) * 16
			x := tail[idx : idx+len(last)]
			var sum int32
			for h, v := range last {
				sum += int32(v) * int32(digit(x[h], a.width, g/a.width))
			}
			c[i+g] += sum
		}
	}
}

//go:noescape
func groupConventional(dst *float32, data, x *int8, sums *int32, scales *float32, strips, groups, blocks, last int)

//go:noescape
func quadConventional(dst *float32, data, x *int8, sums *int32, scales *float32, strips, groups, blocks, last int)

func (p *ScaledControl) native(dst []float32, x []int8) bool {
	if !HasDot() {
		return false
	}
	s := p.base
	last := (len(x) - (s.groups-1)*s.group) / 16
	if s.quad {
		quadConventional(&dst[0], &s.layout.data[0], &x[0], nil, &s.scales[0], len(dst)/8, s.groups, s.group/16, last)
		return true
	}
	groupConventional(&dst[0], &s.layout.data[0], &x[0], nil, &s.scales[0], len(dst)/8, s.groups, s.group/16, last)
	return true
}

//go:noescape
func quadTwo(dst *float32, data, x *int8, sums *int32, scales *float32, strips, groups, blocks, last int)

//go:noescape
func quadOne(dst *float32, data, x *int8, sums *int32, scales *float32, strips, groups, blocks, last int)

//go:noescape
func balanced32(dst *float32, data, x *int8, sums *int32, scales *float32, strips, groups, blocks, last int)

//go:noescape
func fixedConventional(dst *float32, data, x *int8, sums *int32, scales *float32, strips, groups, blocks, last int)

//go:noescape
func conventional32(dst *float32, data, x *int8, sums *int32, scales *float32, strips, groups, blocks, last int)

func (s *ScaledLeft) variant(dst []float32, x []int8, mode int) bool {
	if !HasDot() {
		return false
	}
	last := (len(x) - (s.groups-1)*s.group) / 16
	switch mode {
	case 2:
		quadTwo(&dst[0], &s.layout.data[0], &x[0], nil, &s.scales[0], len(dst)/8, s.groups, s.group/16, last)
	case 1:
		quadOne(&dst[0], &s.layout.data[0], &x[0], nil, &s.scales[0], len(dst)/8, s.groups, s.group/16, last)
	case 32:
		balanced32(&dst[0], &s.layout.data[0], &x[0], nil, &s.scales[0], len(dst)/8, s.groups, 2, last)
	case -4:
		fixedConventional(&dst[0], &s.layout.data[0], &x[0], nil, &s.scales[0], len(dst)/8, s.groups, s.group/16, last)
	case -32:
		conventional32(&dst[0], &s.layout.data[0], &x[0], nil, &s.scales[0], len(dst)/8, s.groups, 2, last)
	}
	return true
}

//go:noescape
func segmentShort(dst *float32, data, x *int8, limit int, scales *float32, strips, blocks int)

func (p *SegmentedLeft) shortNative(dst []float32, x []int8, limit int) bool {
	if !HasDot() || p.m%8 != 0 || p.k%16 != 0 {
		return false
	}
	segmentShort(&dst[0], &p.data[0], &x[0], limit/16, &p.scale[0], p.m/8, p.k/16)
	return true
}

func (d *indexCursor) decodeRanks(out []int8, word bool) {
	if word || d.local || d.literal == nil {
		d.decode(out)
		return
	}
	d.decodeControl(out, false)
}

func (d *indexCursor) referenceRank(out []int8) bool {
	if !d.originalScan {
		return false
	}
	d.decodeControl(out, true)
	return true
}
