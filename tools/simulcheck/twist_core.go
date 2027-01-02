package main

// Two encodings with a shared low bias and the same final modulus.
// The rotation balances both rows. The chain puts most of the
// variance in the second row and needs fewer operations to decode.
const (
	twistBase  = 2048
	twistDepth = 2731
	twistMax   = 8192
)

type twistCode [2]int32

func twistEncode(x [5]int32, chain bool) twistCode {
	if chain {
		return twistCode{x[0] + 2048*(x[2]+32*x[3]), x[1] + 2048*(x[3]+64*x[4])}
	}
	return twistCode{x[0] + 2048*(x[2]+32*(x[3]+x[4])), x[1] + 2048*(33*x[3]-31*x[4])}
}
func (z twistCode) head(bias int32, chain bool) (int32, int32) {
	u, v := (z[0]+bias)>>11, (z[1]+bias)>>11
	if chain {
		return u - 32*v, v
	}
	return u + 992*v, v
}
func (z twistCode) fast(chain bool) bool {
	t, _ := z.head(128, chain)
	return ((z[0]+128)|(z[1]+128)|(t+128))&1792 == 0
}
func (z twistCode) check(weight int, chain bool) bool {
	d := int32(min(341, 2047-weight))
	if d < 0 {
		return false
	}
	t, _ := z.head(d, chain)
	return (z[0]+d)&2047 <= 2*d && (z[1]+d)&2047 <= 2*d && (t+d)&2047 <= 2*d
}

func (z twistCode) decode(chain bool) (x [5]int32) {
	t, v := z.head(1024, chain)
	h := (t + 1024) >> 11
	x[0] = (z[0]+1024)&2047 - 1024
	x[1] = (z[1]+1024)&2047 - 1024
	x[2] = t - 2048*h
	if chain {
		x[3], x[4] = v+64*h, -h
	} else {
		x[3], x[4] = 31*h-15*v, 33*h-16*v
	}
	return x
}

func twistRead(a, b float32) (twistCode, bool) {
	if !scaledFinite(a) || !scaledFinite(b) {
		return twistCode{}, false
	}
	return twistCode{int32(a * scaledBack), int32(b * scaledBack)}, true
}

type segment struct {
	begin, end, peak int
	weights          []int
}

// Use equal-sized consecutive intervals, with lengths differing by at most one.
func segments(a []int8, m, k, width int) []segment {
	return equalSegments(a, m, k, width, twistMax)
}

func equalSegments(a []int8, m, k, width, depthLimit int) []segment {
	if k < 1 || k > depthLimit || m < 1 || len(a) != m*k || width < 1 {
		panic("invalid intervals")
	}
	count := (k + width - 1) / width
	out := make([]segment, count)
	for i := range count {
		l, r := i*k/count, (i+1)*k/count
		v := &out[i]
		v.begin, v.end = l, r
		v.weights = make([]int, m)
		for row := range m {
			n := 0
			for _, x := range a[row*k+l : row*k+r] {
				if x != 0 {
					n++
				}
			}
			v.weights[row] = n
			v.peak = max(v.peak, n)
		}
	}
	return out
}
