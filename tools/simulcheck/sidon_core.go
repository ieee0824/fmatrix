package main

// Every triple is observed as x + B*(w + C*y). Each bundle also
// measures one linear combination of all its individual x,w,y columns.
const (
	sidonB   = 408
	sidonC   = 409
	sidonMax = 47
)

type sidonCode struct {
	count, distance int
	weights         [sidonMax][3]int
}

func sidonAbs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
func multipleGap(x, m int) int {
	r := sidonAbs(x % m)
	return min(r, m-r)
}

// Stable insertion sort keeps generation independent of the host package
// and its initialization order (also exercised by the bare metal guest).
func orderGaps(v []int, m int) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && multipleGap(v[j], m) < multipleGap(v[j-1], m); j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}

// Enumerate powers of X+6 modulo X^2-5 over 47 elements. Keep powers
// of the form X+c. The independent test checks both signs of every
// resulting carry coefficient, not just pair sums of these exponents.
func sidonWeights() (s sidonCode) {
	const p = 47
	const n = p*p - 1
	var a [p]int
	x, y, l := 1, 0, 0
	for i := range n {
		if y == 1 {
			a[l] = 6*((i+286)%n-n/2) + 1
			l++
		}
		x, y = (6*x+5*y)%p, (x+6*y)%p
	}
	if l != p || x != 1 || y != 0 {
		panic("quadratic sequence")
	}
	orderGaps(a[:], 1<<25)
	s.count, s.distance = 44, 6
	for j := range s.count {
		s.weights[j][1] = a[j]
	}
	return
}

// Powers of X+2 modulo X^3-2 over 97 elements. Select 94 exponents,
// pair them, and change signs to reduce the norm of the actual check.
// The two carry weights must be B*u-v and C*v-t.
func cubicWeights() (s sidonCode) {
	const p = 97
	const n = p*p*p - 1
	var a [p]int
	x, y, z, l := 1, 0, 0, 0
	for i := range n {
		if y == 1 && z == 0 {
			a[l] = 8*(i-n/2) + 1
			l++
		}
		x, y, z = (2*x+2*z)%p, (x+2*y)%p, (y+2*z)%p
	}
	if l != p || x != 1 || y != 0 || z != 0 {
		panic("cubic sequence")
	}
	s.count, s.distance = sidonMax, 8
	const q = sidonB * sidonC
	orderGaps(a[:sidonMax], sidonB)
	orderGaps(a[sidonMax:2*sidonMax], q)
	for i := range sidonMax {
		left, right := a[i], a[sidonMax+i]
		for j := range 2 {
			// floor((C*left+right)/q + 1/2), including negative inputs.
			num := sidonC*left + right + q/2
			u := num / q
			if num%q < 0 {
				u--
			}
			v := sidonB*u - left
			t := sidonC*v - right
			if j == 0 || sidonAbs(t) < sidonAbs(s.weights[i][2]) {
				s.weights[i] = [3]int{u, v, t}
			}
			left = -left
		}
	}
	return
}

func sidonSplit(z int) (r, s, h int) {
	a := centeredOdd(z, sidonB)
	u := (z - a) / sidonB
	w := centeredOdd(u, sidonC)
	return a, w, (u - w) / sidonC
}

// Keep a conservative common bound for a support of size d or less.
// The absolute sum of true low outputs on these positions is at most
// sqrt(d*n*L). The error would have absolute sum at least d*(B-1).
func sidonRadius(d, n, L int) int {
	// ceil((B-1)-sqrt(n*L/d))-1, with a strict endpoint.
	lo, hi := -1, sidonB-1
	for lo+1 < hi {
		mid := (lo + hi) / 2
		v := sidonB - 1 - mid
		if d*v*v > n*L {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo
}
