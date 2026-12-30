package main

import (
	"math"
	"math/bits"
	"testing"
)

// Finite oracles for ORBIT_SHIFT_BITS.md. A coordinate is an entire
// symbol. Its bit Hamming weight must not multiply its distance.
func shiftBitsPow(a int64, k int) int64 {
	p := int64(1)
	for range k {
		p *= a
	}
	return p
}

// Each position has 4*R equally probable outcomes (one selection
// residue and a fresh two-bit coefficient). Count by XOR parity.
func shiftBitsCount(diff, length int, r int64) (int64, int) {
	even, odd := int64(1), int64(0)
	d := 0
	for range length {
		x := diff & 3
		diff >>= 2
		if x != 0 {
			d++
		}
		var flips int64
		for c := range 4 {
			flips += int64(bits.OnesCount(uint(c&x)) & 1)
		}
		stays := 4*r - flips
		even, odd = even*stays+odd*flips, odd*stays+even*flips
	}
	return even, d
}

func TestShiftBitsParity(t *testing.T) {
	tests := 0
	for length := 0; length <= 6; length++ {
		for r := int64(2); r <= 8; r++ {
			trials := shiftBitsPow(4*r, length)
			for x := range 1 << (2 * length) {
				same, d := shiftBitsCount(x, length, r)
				rd := shiftBitsPow(r, d)
				if 2*same*rd != trials*(rd+shiftBitsPow(r-1, d)) {
					t.Fatal("parity", length, r, x, same, d)
				}
				tests++
			}
		}
	}
	if tests != 38227 {
		t.Fatal(tests)
	}
}

// Count the H dummy coordinates as an independent common right mask.
// The sign of the negative term must persist even at H=0.
func TestShiftBitsRightMask(t *testing.T) {
	for r := int64(2); r <= 5; r++ {
		total := shiftBitsPow(4*r, 4)
		for u := range 5 {
			evenU, _ := shiftBitsCount((1<<(2*u))-1, 4, r)
			for v := range 5 {
				evenV, _ := shiftBitsCount((1<<(2*v))-1, 4, r)
				even, odd := int64(1), int64(0)
				for h := range 5 {
					negative := even*(total-evenV) + odd*evenV
					sum := negative + evenU*(even+odd)
					degree := max(u, v+h)
					scale := shiftBitsPow(r, degree)
					want := 2*scale + shiftBitsPow(r-1, u)*shiftBitsPow(r, degree-u) -
						shiftBitsPow(r-1, v+h)*shiftBitsPow(r, degree-v-h)
					if 2*sum*scale != want*total*(even+odd) {
						t.Fatal("right mask", r, u, v, h)
					}
					even, odd = even*(2*r-1)+odd, odd*(2*r-1)+even
				}
			}
		}
	}
}

// Enumerate every residue at every stage, including the unused suffix.
// Sampling the levels independently and stopping on a failure would
// incorrectly multiply the marginal probabilities.
func TestShiftBitsNested(t *testing.T) {
	r := [...]int{3, 7, 13, 21}
	all := 1
	for _, x := range r {
		all *= x
	}
	var hits [len(r)]int
	attempts := 0
	for tape := range all {
		draw, prev := tape, 1
		for i, den := range r {
			attempts++
			if draw%den >= prev {
				break
			}
			hits[i]++
			draw /= den
			prev = den
		}
	}
	want := all
	for i, den := range r {
		if hits[i]*den != all {
			t.Fatal("marginal", i, hits[i], all, den)
		}
		if i+1 < len(r) {
			want += all / den
		}
	}
	if attempts != want {
		t.Fatal(attempts, want)
	}
}

func TestShiftBitsScaleAndGap(t *testing.T) {
	tests := 0
	for _, pair := range [][2]int64{{1, 2}, {3, 10}, {1, 4}, {1, 5}, {1, 10}, {3, 100}, {1, 100}} {
		a, b := pair[0], pair[1] // xi = a/b
		xi := float64(a) / float64(b)
		for _, c := range []int64{1, 2, 3, 5, 10, 50, 100, 1000} {
			for _, s0 := range []int64{1, 2, 3, 5, 61, 1000} {
				s := s0 * ((100*b + a*s0 - 1) / (a * s0))
				for d := int64(1); d <= 1024; d++ {
					unit := s * d
					h := (2*b + a) * unit / (2 * b)
					r := c*unit + 1
					// Bound U from above and V+H-U from below, separately.
					lead := h*64*b - (64*b+a)*unit
					if 3*lead < 64*a*unit || 64*b*b*h >= (64*b-a)*(b+a)*unit {
						t.Fatal("near or far", pair, c, s, d)
					}
					logA := math.Log1p(-1 / float64(r))
					gap := math.Exp(float64(r-1)*logA) *
						(-math.Expm1(float64(lead) / float64(64*b) * logA)) / 4
					if !(gap >= xi/(48*float64(c))) {
						t.Fatal("gap", pair, c, s, d, gap)
					}
					tests++
				}
			}
		}
		for _, last := range []int64{1, 2, 3, 10, 31, 64, 1009, 65535} {
			var sum int64
			var inverse float64
			for d := int64(1); ; {
				sum += d
				inverse += 1 / float64(d)
				if d == last {
					break
				}
				next := min(last, (a+b)*(d+1)/b)
				if next <= d || next*b > (a+b)*(d+1) || next != last && next*b <= (a+b)*d {
					t.Fatal("stage", pair, d, next)
				}
				d = next
			}
			if inverse > 2+1/xi+1e-10 || sum*a > (2*a+b)*last {
				t.Fatal("stage totals", pair, sum, inverse)
			}
		}
	}
	if tests != 344064 {
		t.Fatal(tests)
	}
}
