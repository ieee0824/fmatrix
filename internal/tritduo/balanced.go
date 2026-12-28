package tritduo

// A block of eight rows needs two octets per K step. Interleave the
// octets from two such blocks in a full tile.
func packSignedGo(dst []byte, a []int8, m int) bool {
	for i := 0; i < m; i += 16 {
		g := min(16, m-i) / 4
		for r := range g {
			first := i + (r/2)*8 + r%2
			for k := range 128 {
				v := 0
				for q := range 4 {
					x := a[128*(first+2*q)+k]
					if x < -1 || x > 1 {
						return false
					}
					v = 4*v + int(x)
				}
				dst[32*i+(k/8)*8*g+8*r+k%8] = byte(v)
			}
		}
	}
	return true
}

// The right shifts round to nearest. The lower trits cannot attain a
// tie. Here we recover individual trits rather than folding sums.
func mulSignedGo(dst []int32, a []byte, b []int8, m, n int) {
	for i := 0; i < m; i += 16 {
		g := min(16, m-i) / 4
		for r := range g {
			first := i + (r/2)*8 + r%2
			for j := range n {
				var sums [4]int32
				for k := range 128 {
					v := int32(int8(a[32*i+(k/8)*8*g+8*r+k%8]))
					c := int32(b[k*n+j])
					x, y, z := (v+32)>>6, (v+8)>>4, (v+2)>>2
					sums[0] += x * c
					sums[1] += (y - 4*x) * c
					sums[2] += (z - 4*y) * c
					sums[3] += (v - 4*z) * c
				}
				for q, x := range sums {
					dst[(first+2*q)*n+j] = x
				}
			}
		}
	}
}
