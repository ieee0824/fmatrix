package main

// A finite binary32 addition of multiples of scaledUnit is exact in
// round-to-nearest. An exact node with magnitude >= 2^24*scaledUnit
// overflows, and ordinary subsequent additions cannot mask that fact.
const (
	scaledUnit float32 = 0x1p104
	scaledBack float32 = 0x1p-104
)

type scaledRule struct {
	b, c, p, q, g, split int
	weights              [16]int
}

func scaledChoice(k int, stress bool) (v scaledRule) {
	if k < 1 || k > 1152 {
		panic("scaled shape")
	}
	switch {
	case k <= 512:
		v.b, v.c, v.p, v.q, v.g = 800, 264, 1, 2, 16
		if stress {
			v.b, v.c = 1024, 320
		}
	case k <= 768:
		v.b, v.c, v.p, v.q, v.g, v.split = 392, 400, 2, 2, 12, 4
		if stress {
			v.b, v.c = 480, 464
		}
	default:
		v.b, v.c, v.p, v.q, v.g, v.split = 344, 351, 3, 3, 8, 3
		if stress {
			v.b, v.c = 576, 378
		}
	}
	power := 1
	for i := range v.g {
		v.weights[i] = power
		power *= v.q
		if i+1 == v.split {
			power *= power
		}
	}
	return
}
func (v scaledRule) limits() (int, int) {
	return (middleStep{b: v.b, c: v.c, p: v.p, q: v.q}).limits()
}
func (v scaledRule) valid() bool {
	if v.b < 128 || v.c < 128 || v.b%2 != 0 || v.b*v.c > 1<<22 || v.g < 1 || v.g > len(v.weights) {
		return false
	}
	factor, total := 1, 0
	for i := range v.g {
		if v.weights[i] != factor {
			return false
		}
		total += factor
		factor *= v.q
		if i+1 == v.split {
			factor *= factor
		}
	}
	if total >= 1<<24 || total*((v.c+1)/2) >= 1<<24 {
		return false
	}
	if v.p == 1 {
		return v.q == 2 && v.split == 0
	}
	if (v.p != 2 && v.p != 3) || v.p != v.q || v.split < 1 || v.split >= v.g {
		return false
	}
	half := v.weights[v.split-1] * v.p
	return v.c%half == 0 && (v.c/half)%v.p != 0 && v.c >= factor/(half*half)
}
