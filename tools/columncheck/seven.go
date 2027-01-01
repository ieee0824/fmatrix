package main

import "fmt"

// x0,x1,x2,x3 are the four low columns, y0,y1,y2 the three high ones.
// The linear operator can be applied to the right operand before GEMM.
type sevenValues [7]int32
type sevenWords [3]int32
type sevenHint [4]int32

const sevenPrice = 19986

var sevenH = [3][3]int32{{19959, 0, 4}, {6, 19941, 15}, {-4, 0, 19959}}
var sevenD = [4][4]int32{{1677, 15, 20, 16}, {-126, 1677, 18, 15}, {-116, -124, 1677, 15}, {-106, -114, -126, 1677}}
var sevenStep = sevenHint{1728, 1584, 1452, 1331}

func sevenMix(x sevenValues) (z sevenWords) {
	for i, h := range sevenH {
		z[i] = 11*x[i] - 12*x[i+1]
		for j, c := range h {
			z[i] += c * x[j+4]
		}
	}
	return
}

func sevenMag(x int32) int32 { return max(x, -x) }
func sevenRound(x, y int32) int32 {
	if x < 0 {
		return -((-x + y/2) / y)
	}
	return (x + y/2) / y
}
func sevenRange(x, y int32) (int32, int32) {
	r := x / y
	if x-r*y < 0 {
		return r - 1, r
	}
	if x-r*y > 0 {
		return r, r + 1
	}
	return r, r
}

// Use off-diagonal corrections once. Each of the three remaining
// quotients requires at most two consecutive candidates.
func sevenBox(z sevenWords) (lo, hi sevenWords) {
	t0, t2 := sevenRound(z[0], 19959), sevenRound(z[2], 19959)
	s := sevenWords{z[0] - 4*t2, z[1] - 6*t0 - 15*t2, z[2] + 4*t0}
	for i, w := range s {
		lo[i], hi[i] = sevenRange(w, sevenH[i][i])
	}
	return
}

func sevenDigits(z, y sevenWords) (x sevenValues, ok bool) {
	for i, h := range sevenH {
		for j, c := range h {
			z[i] -= c * y[j]
		}
	}
	t := -157*z[0] + 300*z[1] - 144*z[2]
	x[0] = t - sevenRound(t, 1728)*1728
	for i, v := range z {
		x[i+1] = (11*x[i] - v) / 12
		if 11*x[i]-12*x[i+1] != v {
			return x, false
		}
	}
	copy(x[4:], y[:])
	return x, true
}

// At depth 839 the caller supplies one term of the four low dots.
// The callback is lazy: only a candidate with a low value at either
// edge of the allowed interval can need a look at the input.
func sevenSolve(z sevenWords, k int32, read func() sevenHint) (sevenValues, int, bool) {
	if k < 1 || k > 839 {
		panic("seven length")
	}
	lo, hi := sevenBox(z)
	var hint sevenHint
	seen := false
	attempts := 0
	for a := lo[0]; a <= hi[0]; a++ {
		for b := lo[1]; b <= hi[1]; b++ {
			for c := lo[2]; c <= hi[2]; c++ {
				attempts++
				if max(sevenMag(a), sevenMag(b), sevenMag(c)) > k {
					continue
				}
				x, ok := sevenDigits(z, sevenWords{a, b, c})
				if !ok {
					continue
				}
				edge := int32(0)
				for _, v := range x[:4] {
					edge = max(edge, sevenMag(v))
				}
				if edge > k {
					continue
				}
				if k == 839 && edge >= 838 {
					if !seen {
						hint = read()
						seen = true
					}
					for i, v := range hint {
						if sevenMag(x[i]-v) > 838 {
							ok = false
							break
						}
					}
					if !ok {
						continue
					}
				}
				return x, attempts, seen
			}
		}
	}
	panic("invalid seven-column input")
}

func sevenFirst(x sevenValues) (h sevenHint) {
	for j := range h {
		// One feasible first term for the supplied value.
		h[j] = min(1, max(-1, x[j]))
	}
	return
}

// Exact finite witness for the cost lower bound with the four
// columns of U fixed. Once the three large columns are normalized,
// only two off-diagonal sums are needed for the final rejection.
func sevenEliminate(visit func(c, v int, bits [4]int, spare [3]int, best int)) {
	const q, upper = 1677, 19962
	dist := func(x, n int) int {
		r := (x%n + n) % n
		return min(r, n-r)
	}
	near := func(x, n int) int { return int(nearest5(int64(x), int64(n))) }
	abs := func(x int) int { return max(x, -x) }
	cmax := (upper - 11*q) / 12
	vmin := (11*q + 12*346 - upper + 10) / 11
	cmin := (11*q + 12*vmin - upper + 10) / 11
	vmax := (upper - 11*(q-cmax)) / 12
	if cmin != 125 || cmax != 126 || vmin != 240 || vmax != 241 {
		panic("seven limits")
	}
	for c := cmin; c <= cmax; c++ {
		for v := vmin; v <= vmax; v++ {
			for mask := range 16 {
				var t [4]int
				for i := range t {
					t[i] = (mask >> i) & 1
				}
				gap := [3]int{
					upper - 11*(q+t[0]) - 12*c,
					upper - 11*(q+t[1]-c) - 12*v,
					upper - 11*(q+t[2]-v) - 12*(346+t[3]),
				}
				if min(gap[0], gap[1], gap[2]) < 0 {
					continue
				}
				if gap[1] > 21 {
					panic("seven residual limit")
				}
				// a = D20, b = D13, h = D23.
				h := 1452 - q - t[2] + v
				best := upper
				for i := -2; i <= 2; i++ {
					for j := -2; j <= 2; j++ {
						a, b := near(-11*c, 12)+i, near(12*h, 11)+j
						r0 := dist(12*(q+t[1]-c), 11) + dist(12*b, 11)
						r1 := abs(11*c+12*a) + abs(12*h-11*b)
						r2 := dist(11*a, 12) + dist(11*v, 12)
						best = min(best, max(r0-gap[0], r1-gap[1], r2-gap[2]))
					}
				}
				visit(c, v, t, gap, best)
			}
		}
	}
}

func showSeven() {
	fmt.Println("C,V,t0,t1,t2,t3,spare0,spare1,spare2,tests,min_excess")
	sevenEliminate(func(c, v int, t [4]int, gap [3]int, best int) {
		fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d,%d,25,%d\n", c, v, t[0], t[1], t[2], t[3], gap[0], gap[1], gap[2], best)
	})
}
