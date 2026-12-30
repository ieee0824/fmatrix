package main

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// A single streamed symbol consists of two relative differences. The
// low and high lanes are independent inputs to the random linear form.
// Each physical column, including column zero, has two sign copies.
func shiftBitsSymbol(row, col int, negative bool) [2]uint64 {
	var a, b, c uint64
	if col != 0 {
		a = uint64(row+1)*0x9e3779b97f4a7c15 + uint64(col)
		b = uint64(row*row+col*row) - uint64(col)*0xdaba0b6eb09322e3
		c = uint64(col+row) << 61
		if col%5 == 0 {
			b, c = a+(1<<63), a
		}
	}
	if negative {
		a, b, c = -a, -b, -c
	}
	return [2]uint64{b - a, c - a}
}

// Reuse one random tape with a packed and a scalar calculation. Tiny
// sample denominators exercise the update more often than the proof's
// constants would. This test does not time the code or sample an MST.
func TestShiftBitsPacked(t *testing.T) {
	rng := rand.New(rand.NewPCG(7181, 9721))
	const rows, tests = 19, 11
	den := [...]int{2, 5, 9, 14}
	for _, n := range []int{1, 2, 31, 32, 33, 63, 64, 65, 131} {
		points, words := 2*n, (2*n+63)/64
		mask := make([]bool, len(den)*tests)
		packed := make([]uint64, words*len(mask))
		scalar := make([]bool, points*len(mask))
		reads, updates := 0, 0
		for row := range rows {
			plane := make([]uint64, 128*words)
			for i := range points {
				s := shiftBitsSymbol(row, i/2, i%2 != 0)
				reads++
				for q, x := range s {
					for bit := range 64 {
						plane[(64*q+bit)*words+i/64] |= ((x >> bit) & 1) << (i % 64)
					}
				}
			}
			for j := range tests {
				// Alternate the two source sequences in this fixed tape.
				if j%2 != row%2 {
					continue
				}
				prev := 1
				for stage, r := range den {
					if rng.IntN(r) >= prev {
						break
					}
					prev = r
					key := stage*tests + j
					coeff := [2]uint64{rng.Uint64(), rng.Uint64()}
					for q, x := range coeff {
						for x != 0 {
							start := (q*64 + bits.TrailingZeros64(x)) * words
							for w := range words {
								packed[key*words+w] ^= plane[start+w]
							}
							x &= x - 1
						}
					}
					for i := range points {
						v := shiftBitsSymbol(row, i/2, i%2 != 0)
						p := bits.OnesCount64(v[0]&coeff[0]) + bits.OnesCount64(v[1]&coeff[1])
						if p%2 == 1 {
							scalar[key*points+i] = !scalar[key*points+i]
						}
					}
					updates++
				}
			}
		}
		if reads != points*rows || updates == 0 {
			t.Fatal(n, reads, updates)
		}
		for key := range mask {
			mask[key] = (key%tests)%2 == 1 && rng.IntN(2) == 1
			for i := range points {
				got := (packed[key*words+i/64]>>(i%64))&1 == 1
				if got != scalar[key*points+i] {
					t.Fatal("left", n, key, i)
				}
				if mask[key] {
					packed[key*words+i/64] ^= uint64(1) << (i % 64)
				}
				right := (packed[key*words+i/64]>>(i%64))&1 == 1
				if right != (scalar[key*points+i] != mask[key]) {
					t.Fatal("right", n, key, i)
				}
			}
			if tail := points % 64; tail != 0 && packed[(key+1)*words-1]>>tail != 0 {
				t.Fatal("padding", n, key)
			}
		}
	}
}

// After freezing a four-bit table, compare repeated coordinate
// sampling with its exact collision law. Bit positions may repeat.
func TestShiftBitsResample(t *testing.T) {
	for mask := range 16 {
		for x := range 16 {
			for y := range 16 {
				bad := x ^ y ^ mask
				matches := 4 - bits.OnesCount(uint(bad))
				want := 1
				for k := 1; k <= 4; k++ {
					want *= matches
					got := 0
					for tape := range 1 << (2 * k) {
						var left, right int
						for j := range k {
							pos := (tape >> (2 * j)) & 3
							left |= ((x >> pos) & 1) << j
							right |= (((y ^ mask) >> pos) & 1) << j
						}
						if left == right {
							got++
						}
					}
					if got != want {
						t.Fatal(mask, x, y, k, got, want)
					}
				}
			}
		}
	}
}

// A right signature equals its left copy XOR a common mask. Compare
// both orientations against keeping only one of each bucket pair.
// Collapse signs ONLY when transferring an accepted edge to the tree.
func TestShiftBitsBucketMask(t *testing.T) {
	checked := 0
	for frame := range 1 << 12 {
		// 0, -0, x, -x, y, -y.
		s := [6]int{0, 0, frame & 7, frame >> 3 & 7, frame >> 6 & 7, frame >> 9 & 7}
		for flip := range 8 {
			var accept [6][6]bool
			for i, l := range s {
				for j, r := range s {
					accept[i][j] = bits.OnesCount(uint(l^r^flip)) <= 1
				}
			}
			for selectBits := range 8 {
				var full, half [3][3]bool
				for i, l := range s {
					for j, r := range s {
						if !accept[i][j] || (l^r^flip)&selectBits != 0 {
							continue
						}
						a, b := i/2, j/2
						full[a][b], full[b][a] = true, true
						left, other := l&selectBits, r&selectBits
						if left < other || left == other && i <= j {
							half[a][b], half[b][a] = true, true
						}
					}
				}
				if full != half {
					t.Fatal(frame, flip, selectBits)
				}
				checked++
			}
		}
	}
	if checked != 262144 {
		t.Fatal(checked)
	}
}
