package worddot

// Unrolled uses the same raw byte inputs as Bytes. The contiguous one-
// and two-column cases need no scratch. For wider matrices make one
// transposed pair at a time and charge all gather work to this call.
func Unrolled(dst []int32, a, x []int8, m, k, n int, buf []int8) {
	if n == 1 {
		for i := range m {
			dst[i] = dot(a[i*k:i*k+k], x)
		}
		return
	}
	for j := 0; j < n; j += 2 {
		if j == n-1 {
			b := buf[:k]
			for t := range b {
				b[t] = x[t*n+j]
			}
			for i := range m {
				dst[i*n+j] = dot(a[i*k:i*k+k], b)
			}
			break
		}
		b := x
		if n != 2 {
			b = buf[:2*k]
			for t := range k {
				b[2*t], b[2*t+1] = x[t*n+j], x[t*n+j+1]
			}
		}
		for i := range m {
			dst[i*n+j], dst[i*n+j+1] = dot2(a[i*k:i*k+k], b)
		}
	}
}

func dot(a, b []int8) int32 {
	var p, q int32
	for len(a) >= 8 {
		_ = b[7]
		p += int32(a[0]) * int32(b[0])
		q += int32(a[1]) * int32(b[1])
		p += int32(a[2]) * int32(b[2])
		q += int32(a[3]) * int32(b[3])
		p += int32(a[4]) * int32(b[4])
		q += int32(a[5]) * int32(b[5])
		p += int32(a[6]) * int32(b[6])
		q += int32(a[7]) * int32(b[7])
		a, b = a[8:], b[8:]
	}
	for i, v := range a {
		p += int32(v) * int32(b[i])
	}
	return p + q
}

func dot2(a, b []int8) (int32, int32) {
	var p, q int32
	for len(a) >= 4 {
		_ = b[7]
		p += int32(a[0]) * int32(b[0])
		q += int32(a[0]) * int32(b[1])
		p += int32(a[1]) * int32(b[2])
		q += int32(a[1]) * int32(b[3])
		p += int32(a[2]) * int32(b[4])
		q += int32(a[2]) * int32(b[5])
		p += int32(a[3]) * int32(b[6])
		q += int32(a[3]) * int32(b[7])
		a, b = a[4:], b[8:]
	}
	for i, v := range a {
		p += int32(v) * int32(b[2*i])
		q += int32(v) * int32(b[2*i+1])
	}
	return p, q
}

func wordDot(a []int8, z []uint32) uint32 {
	var p, q uint32
	for len(a) >= 8 {
		_ = z[7]
		p += uint32(a[0]) * z[0]
		q += uint32(a[1]) * z[1]
		p += uint32(a[2]) * z[2]
		q += uint32(a[3]) * z[3]
		p += uint32(a[4]) * z[4]
		q += uint32(a[5]) * z[5]
		p += uint32(a[6]) * z[6]
		q += uint32(a[7]) * z[7]
		a, z = a[8:], z[8:]
	}
	for i, v := range a {
		p += uint32(v) * z[i]
	}
	return p + q
}
