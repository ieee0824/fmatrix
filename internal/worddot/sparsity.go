package worddot

// Sparse is a CSR control for inputs with many zero digits. Each
// nonzero fits in a word: 24 index bits and one signed byte. Pack's
// int32 range check guarantees k < 2^24 even for one-bit inputs.
type Sparse struct {
	k     int
	ends  []int32
	items []uint32
}

// SparseRows assumes the same validated input as the byte controls.
func SparseRows(a []int8, m, k int) *Sparse {
	ends := make([]int32, m)
	var count int
	for i := range m {
		for _, v := range a[i*k : (i+1)*k] {
			if v != 0 {
				count++
			}
		}
		ends[i] = int32(count)
	}
	items := make([]uint32, 0, count)
	for i := range m {
		for t, v := range a[i*k : (i+1)*k] {
			if v != 0 {
				items = append(items, uint32(t)<<8|uint32(byte(v)))
			}
		}
	}
	return &Sparse{k, ends, items}
}

func (s *Sparse) Bytes() int { return 4 * (len(s.ends) + len(s.items)) }

// Mul keeps four results in registers over each sparse row. The last
// one to three columns use individual scalar dot products.
func (s *Sparse) Mul(dst []int32, x []int8, n int) error {
	if s == nil || !valid(len(dst), len(s.ends), n) || !valid(len(x), s.k, n) {
		return ErrShape
	}
	lo := int32(0)
	for i, hi := range s.ends {
		row := s.items[lo:hi]
		out := dst[i*n : (i+1)*n]
		j := 0
		for ; j+4 <= n; j += 4 {
			var a, b, c, d int32
			for _, item := range row {
				t := int(item>>8)*n + j
				v := int32(int8(item))
				y := x[t : t+4]
				a += v * int32(y[0])
				b += v * int32(y[1])
				c += v * int32(y[2])
				d += v * int32(y[3])
			}
			out[j], out[j+1], out[j+2], out[j+3] = a, b, c, d
		}
		for ; j < n; j++ {
			var sum int32
			for _, item := range row {
				sum += int32(int8(item)) * int32(x[int(item>>8)*n+j])
			}
			out[j] = sum
		}
		lo = hi
	}
	return nil
}
