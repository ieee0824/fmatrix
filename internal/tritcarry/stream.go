package tritcarry

// MulStream multiplies by an unpacked row-major k×n right operand, n=1 or
// 2. It overwrites the disjoint row-major m×n result without a work buffer.
// rows selects how many rows can share a right read. Use 10 or 30 with Six
// and 10 or 40 with Half87. Lookup28 and Shift28 accept 10, 30 or 40.
// The portable implementation accepts the same
// choices but computes one ten-row group at a time.
func (p *WidePlan) MulStream(dst []int32, b []int8, n, rows int) error {
	if p == nil || p.core == nil || (n != 1 && n != 2) {
		return ErrShape
	}
	switch p.code {
	case Six:
		if rows != 10 && rows != 30 {
			return ErrShape
		}
	case Half87:
		if rows != 10 && rows != 40 {
			return ErrShape
		}
	case Lookup28, Shift28:
		if rows != 10 && rows != 30 && rows != 40 {
			return ErrShape
		}
	default:
		return ErrShape
	}
	q := p.core
	if q.m < 1 || q.k < 128 || len(dst) != q.m*n || len(b) != q.k*n {
		return ErrShape
	}
	bulk := q.m / 10 * 10
	if bulk != 0 {
		size := bulk / 5 * q.k
		b = b[:len(b):len(b)]
		p.code.streamBlocks(dst[:bulk*n:bulk*n], q.data[:size:size], b, bulk, q.k, n, rows)
		if p.overlap {
			// One or two outputs are recomputed, never accumulated twice.
			p.code.streamBlocks(dst[(q.m-10)*n:len(dst):len(dst)], q.data[size:], b, 10, q.k, n, rows)
			return nil
		}
	}
	if bulk != q.m {
		return q.streamRemainder(dst[bulk*n:], b, n)
	}
	return nil
}

func (code WideCode) streamBlocks(dst []int32, z, b []int8, m, k, n, rows int) {
	if code == Lookup28 || code == Shift28 {
		var ok bool
		if rows == 40 {
			ok = stream28H(dst, z, b, m, k, n, code == Lookup28)
		} else {
			ok = stream28S(dst, z, b, m, k, n, rows, code == Lookup28)
		}
		if !ok {
			if code == Lookup28 {
				streamProjectGo(dst, z, b, m, k, n, projectLookup28, recover28)
			} else {
				streamProjectGo(dst, z, b, m, k, n, projectShift28, recover28)
			}
		}
		return
	}
	if code == Six {
		if !streamSix(dst, z, b, m, k, n, rows) {
			mulGo(dst, z, b, m, k, n)
		}
		return
	}
	if !streamFive(dst, z, b, m, k, n, rows, code) {
		streamHalfGo(dst, z, b, m, k, n)
	}
}

// Keep only the two right columns' dot products. No right permutation is
// needed even when the successive input bytes belong to different columns.
func streamHalfGo(dst []int32, z, b []int8, m, k, n int) {
	streamProjectGo(dst, z, b, m, k, n, projectFive, recoverFive)
}
func streamProjectGo(dst []int32, z, b []int8, m, k, n int, project func(int8) [5]int8, recover func(int32, int32, int32, int32, int32) [5]int32) {
	for i := 0; i < m; i += 10 {
		for r := range 2 {
			var acc [5][2]int32
			for t := range k {
				q := z[(i/10)*2*k+16*(t/8)+8*r+t%8]
				for j, v := range project(q) {
					acc[j][0] += int32(v) * int32(b[t*n])
					if n == 2 {
						acc[j][1] += int32(v) * int32(b[t*n+1])
					}
				}
			}
			for j := range n {
				y := recover(acc[0][j], acc[1][j], acc[2][j], acc[3][j], acc[4][j])
				for h, v := range y {
					dst[(i+2*h+r)*n+j] = v
				}
			}
		}
	}
}

func (p *Plan) streamRemainder(dst []int32, b []int8, n int) error {
	if n == 2 {
		if err := p.last[0].Mul2(dst, b[:256]); err != nil {
			return err
		}
		for j := 1; j < len(p.last); j++ {
			if err := p.last[j].Add2(dst, b[j*256:(j+1)*256]); err != nil {
				return err
			}
		}
		return nil
	}
	if err := p.last[0].Mul1(dst, b[:128]); err != nil {
		return err
	}
	var part [9]int32
	for j := 1; j < len(p.last); j++ {
		if err := p.last[j].Mul1(part[:len(dst)], b[j*128:(j+1)*128]); err != nil {
			return err
		}
		for i := range dst {
			dst[i] += part[i]
		}
	}
	return nil
}
