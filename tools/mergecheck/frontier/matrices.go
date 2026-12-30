package main

import "math/bits"

func character(x, y int) int64 {
	return 1 - 2*int64(bits.OnesCount(uint(x&y))&1)
}

// The sequence and conversion use only integer operations. The upper
// 24 bits of two successive draws supply one 48-bit sample.
func offsets(n int, scale int64) ([]int64, []int64) {
	state := uint32(17)
	draw := func() uint64 {
		state += 0x9e3779b9
		x := state
		x = (x ^ (x >> 16)) * 0x21f0aaad
		x = (x ^ (x >> 15)) * 0x735a2d97
		return uint64((x ^ (x >> 15)) >> 8)
	}
	shift := 44 - 4*bits.TrailingZeros(uint(n))
	fill := func() []int64 {
		z := make([]int64, n)
		for i := range z {
			high, low := draw(), draw()
			z[i] = scale + int64(((high<<24)|low)>>shift)
		}
		return z
	}
	return fill(), fill()
}

func matrices(root int, family string) ([]int64, []int64) {
	n := root * root
	a, b := make([]int64, n*n), make([]int64, n*n)
	scale := 64 * int64(n) * int64(n) * int64(n)
	g, h := offsets(n, scale)
	for k := range n {
		u, v := k/root, k%root
		for j := range n {
			t, s := j/root, j%root
			f := u ^ t ^ s
			amplitude := int64(4 * (n*u + j + 1))
			if u == t {
				amplitude += scale
			}
			left := character(k, j)
			right := amplitude*character(f, v) + character(f^t, v)
			switch family {
			case "signed":
			case "drift":
				left += 2
				right += g[k] + h[j]
			case "repeated":
				// Each neighboring pair has the same left coefficient.
				// Its two right values sum to 1 or 2, although each
				// of the two raw values distinguishes every column.
				left = 2 + character(k&^1, j)
				right = int64((k/2 + 1) * (n + j + 1))
				if k&1 == 0 {
					right += int64(1 + j%2)
				} else {
					right = -right
				}
			case "distinct":
				// All leaf pairs are unique and all sums positive.
				left = int64(j*n + k + 2)
				right = int64(k*n + j + 3)
			default:
				panic("unknown frontier family")
			}
			a[j*n+k], b[k*n+j] = left, right
		}
	}
	return a, b
}

func dense(a, b []int64, n int) []int64 {
	y := make([]int64, n*n)
	for i := range n {
		for k := range n {
			for j := range n {
				y[i*n+j] += a[i*n+k] * b[k*n+j]
			}
		}
	}
	return y
}
