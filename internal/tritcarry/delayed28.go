package tritcarry

// MulDelayed moves the reduction to signed 24 bits out of the event
// loop. It keeps the full four-coefficient correction as a control.
func (v *Repair28) MulDelayed(dst []int32, b []int8, n int) error {
	return v.applyDelayed(dst, b, n, false)
}

// MulPair corrects the frequent two-coefficient rows as a signed
// multiple of (3,1). The payload and events are identical to Mul.
func (v *Repair28) MulPair(dst []int32, b []int8, n int) error {
	return v.applyDelayed(dst, b, n, true)
}

func (v *Repair28) applyDelayed(dst []int32, b []int8, n int, pairs bool) error {
	if v == nil || v.lookup.core == nil {
		return ErrShape
	}
	if v.fallback {
		return v.lookup.MulStream(dst, b, n, 40)
	}
	q := v.lookup.core
	if (n != 1 && n != 2) || len(dst) != q.m*n || len(b) != q.k*n {
		return ErrShape
	}
	m := q.m / 10 * 10
	linear28Run(dst[:m*n], q.data, b, m, q.k, n, true)
	if m < q.m {
		if err := q.streamRemainder(dst[m*n:], b, n); err != nil {
			return err
		}
	}
	if len(v.events) == 0 {
		return nil
	}
	if pairs {
		if n == 1 {
			pairEvents1(dst, b, v.events)
		} else {
			pairEvents2(dst, b, v.events)
		}
	} else {
		if n == 1 {
			fullEvents1(dst, b, v.events)
		} else {
			fullEvents2(dst, b, v.events)
		}
	}
	// Only the first two rows of a five-row stream can have an
	// uncorrected magnitude of 2. K+min(K,events) is a uniform bound
	// on their provisional coefficient L1 norms. The arithmetic shift
	// at the end of the main kernel takes the signed 24-bit residue.
	if q.k >= 32768 && len(v.events) > 65535-q.k {
		for start := 0; start < m*n; start += 10 * n {
			s := dst[start : start+4*n]
			for j, x := range s {
				s[j] = x << 8 >> 8
			}
		}
	}
	return nil
}

func fullEvents1(dst []int32, b []int8, events []uint32) {
	for _, e := range events {
		c := dst[int(e&65535)>>3:][:7]
		d := repairDelta[e&7]
		w := int32(b[e>>16])
		c[0] += w * d[0]
		c[2] += w * d[1]
		c[4] += w * d[2]
		c[6] += w * d[3]
	}
}

func fullEvents2(dst []int32, b []int8, events []uint32) {
	for _, e := range events {
		c := dst[2*(int(e&65535)>>3):][:14]
		d := repairDelta[e&7]
		j := 2 * int(e>>16)
		w, z := int32(b[j]), int32(b[j+1])
		c[0] += w * d[0]
		c[1] += z * d[0]
		c[4] += w * d[1]
		c[5] += z * d[1]
		c[8] += w * d[2]
		c[9] += z * d[2]
		c[12] += w * d[3]
		c[13] += z * d[3]
	}
}

// Cases 0..3 have signs -,+,+,-. Cases 0 and 1 start two rows
// later than 2 and 3. Widen before changing the sign of -128.
func pairEvents1(dst []int32, b []int8, events []uint32) {
	for _, e := range events {
		row := int(e&65535) >> 3
		w := int32(b[e>>16])
		if e&4 == 0 {
			row += int(^e & 2)
			mask := int32((e^(e>>1))&1) - 1
			w = (w ^ mask) - mask
			c := dst[row:][:3]
			c[0] += 3 * w
			c[2] += w
		} else {
			c := dst[row:][:7]
			d := repairDelta[e&7]
			c[0] += w * d[0]
			c[2] += w * d[1]
			c[4] += w * d[2]
			c[6] += w * d[3]
		}
	}
}

func pairEvents2(dst []int32, b []int8, events []uint32) {
	for _, e := range events {
		row := int(e&65535) >> 3
		j := 2 * int(e>>16)
		w, z := int32(b[j]), int32(b[j+1])
		if e&4 == 0 {
			row += int(^e & 2)
			mask := int32((e^(e>>1))&1) - 1
			w = (w ^ mask) - mask
			z = (z ^ mask) - mask
			c := dst[2*row:][:6]
			c[0] += 3 * w
			c[1] += 3 * z
			c[4] += w
			c[5] += z
		} else {
			c := dst[2*row:][:14]
			d := repairDelta[e&7]
			c[0] += w * d[0]
			c[1] += z * d[0]
			c[4] += w * d[1]
			c[5] += z * d[1]
			c[8] += w * d[2]
			c[9] += z * d[2]
			c[12] += w * d[3]
			c[13] += z * d[3]
		}
	}
}
