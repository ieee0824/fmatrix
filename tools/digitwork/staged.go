package digitwork

// 115 is a multiple of five. Two intervals cover K=224, nine cover
// K=1024. For all supported K, 2*115*ceil(K/115) <= 4140 < 65536.
const stageLength = 115

// NewStagedRight packs eight consecutive columns in a uint64. Periodic
// widening replaces both the guard and the possibility of a direct repair.
func NewStagedRight(b []int8, k, n int) *Right {
	r := NewRight(b, k, n, 8)
	r.staged = true
	r.flag = 0
	r.checks = r.checks[:0]
	for end := stageLength; end < k; end += stageLength {
		r.checks = append(r.checks, end)
	}
	r.checks = append(r.checks, k)
	return r
}

// An interval sum z encodes signed coefficients in [-115,115].
// Add the same offset even in the tail. No biased digit exceeds 230.
// Separate odd and even positions into four nonoverlapping 16-bit fields.
func (s *Scratch) widen(first bool) {
	const mask = 0x00ff00ff00ff00ff
	const bias = 0x0101010101010101 * stageLength
	even, odd := s.aux[:len(s.sum)], s.odd[:len(s.sum)]
	for i := range s.sum {
		v, x, y := &s.sum[i], &even[i], &odd[i]
		if first {
			for j := range tile {
				z := v[j] + bias
				x[j] = z & mask
				y[j] = (z >> 8) & mask
			}
		} else {
			for j := range tile {
				z := v[j] + bias
				x[j] += z & mask
				y[j] += (z >> 8) & mask
			}
		}
	}
}

func (s *Scratch) storeWide(dst []float32, r *Right, begin int) {
	offset := len(r.checks) * stageLength
	for i := range s.sum {
		row := dst[i*r.n:][:r.n]
		for j := range tile {
			col := begin + j*8
			if col >= r.n {
				break
			}
			x, y := s.aux[i][j], s.odd[i][j]
			out := row[col:min(col+8, r.n)]
			for q := 0; q+1 < len(out); q += 2 {
				out[q] = float32(int(uint16(x)) - offset)
				out[q+1] = float32(int(uint16(y)) - offset)
				x >>= 16
				y >>= 16
			}
			if len(out)%2 != 0 {
				out[len(out)-1] = float32(int(uint16(x)) - offset)
			}
		}
	}
}
