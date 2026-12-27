package main

import (
	"math/bits"
	"testing"
)

// one/PARTIAL.md §§5.2, 5.4. A word holds all four output lanes. The two
// arrays include their zero entries and are also the construction workspace.
type halvesWord [4]int16
type halvesTable [2][256]halvesWord
type halvesRight [128][4]int8

// Check the signed range before narrowing. The builder counts each call once.
func halvesCombine(a, b halvesWord, subtract bool) (out halvesWord) {
	for lane := range out {
		x, y := int32(a[lane]), int32(b[lane])
		if subtract {
			y = -y
		}
		if x+y != int32(int16(x+y)) {
			panic("halves: int16 overflow")
		}
		out[lane] = int16(x + y)
	}
	return out
}

func (tab *halvesTable) build(rhs *halvesRight) (halvesWord, int) {
	ops := 0
	combine := func(a, b halvesWord, subtract bool) halvesWord {
		ops++
		return halvesCombine(a, b, subtract)
	}
	load := func(col int) (out halvesWord) {
		for lane, x := range rhs[col] {
			out[lane] = int16(x)
		}
		return out
	}
	var total halvesWord
	for side := range tab {
		base, dst := side*64, &tab[side]
		clear(dst[:64])
		for i := 1; i <= 60; i++ {
			dst[i] = load(base + i - 1)
		}
		// The two pairs after 1..60 are (64,65) and (128,129).
		// With the upper bits clear, only the odd member can contribute.
		for _, col := range []int{61, 63} {
			dst[1] = combine(dst[1], load(base+col), false)
		}
		if side == 1 {
			dst[1] = combine(dst[1], total, false)
		}
		for step := 1; step < 64; step *= 2 {
			for i := 0; i < 64; i++ {
				if i&step != 0 {
					continue
				}
				x, y := dst[i], dst[i+step]
				dst[i] = combine(x, y, false)
				dst[i+step] = combine(x, y, true)
			}
		}
		w0 := dst[0]
		if side == 0 {
			total = combine(w0, load(60), false)
			total = combine(total, load(62), false)
		}
		dst[0] = halvesWord{}
		for i := 1; i < 64; i++ {
			d := combine(w0, dst[i], true)
			for lane, x := range d {
				if x&1 != 0 {
					panic("halves: nonintegral subset sum")
				}
				dst[i][lane] = x >> 1
			}
		}
		for pair, col := range []int{60, 62} {
			x, y := load(base+col), load(base+col+1)
			delta := [2]halvesWord{combine(x, y, false), combine(x, y, true)}
			n := 64 << pair
			for i := 0; i < n; i++ {
				dst[n+i] = combine(dst[i], delta[i&1], false)
			}
		}
	}
	return total, ops
}

// Reuse the same 4096 bytes for an independent sign bit. Originally
// U_i = S_i, V_j = H_j + (j&1)*T. The new entries are 2*S_i-T and
// 2*H_j+T+1. The +1 compensates for XOR with an all-ones halfword.
func (tab *halvesTable) independent(total halvesWord) {
	for i := range 256 {
		u, v := tab[0][i], tab[1][i]
		tab[0][i] = halvesCombine(halvesCombine(u, u, false), total, true)
		g := halvesCombine(halvesCombine(v, v, false), total, i&1 != 0)
		tab[1][i] = halvesCombine(g, halvesWord{1, 1, 1, 1}, false)
	}
}

// Direct oracle for (6). Each low column is accumulated exactly once,
// in either the ordinary or the complemented selection. The high half
// uses the ordinary selection without any correction. All sums are int32.
func halvesOracle(rhs *halvesRight) (want [3][256][4]int32) {
	for col := range 64 {
		z := col + 1
		if col >= 60 {
			z = [4]int{64, 65, 128, 129}[col-60]
		}
		for i := range 256 {
			active := bits.OnesCount8(uint8(i&z)) & 1
			for lane := range 4 {
				want[1-active][i][lane] += int32(rhs[col][lane])
				if active != 0 {
					want[2][i][lane] += int32(rhs[col+64][lane])
				}
			}
		}
	}
	return want
}

func checkHalves(t *testing.T, rhs *halvesRight, batch int) {
	t.Helper()
	var tab halvesTable
	total, ops := tab.build(rhs)
	if ops != 1293 {
		t.Fatalf("batch=%d preparation used %d additions/subtractions, want 1293", batch, ops)
	}
	want := halvesOracle(rhs)
	for j := range 256 {
		for i := range 256 {
			value := halvesCombine(tab[1][j], tab[0][i], j&1 != 0)
			for lane, x := range value {
				y := want[j&1][i][lane] + want[2][j][lane]
				if int32(x) != y {
					t.Fatalf("batch=%d i=%d j=%d lane=%d signed=%d want=%d", batch, i, j, lane, x, y)
				}
			}
		}
	}
	tab.independent(total)
	for sign := range 2 {
		mask := -int16(sign)
		for j := range 256 {
			for i := range 256 {
				for lane, f := range tab[0][i] {
					g := tab[1][j][lane]
					num := int32(g) + int32(f^mask)
					y := want[sign][i][lane] + want[2][j][lane]
					if num != int32(int16(num)) || num>>1 != y {
						t.Fatalf("batch=%d i=%d j=%d sign=%d lane=%d half=%d/2 want=%d", batch, i, j, sign, lane, num, y)
					}
				}
			}
		}
	}
}

func TestHalves4KiB(t *testing.T) {
	// Each of 128 unit inputs is checked on all 65536 signed rows and
	// on both choices of the independent sign. Four columns per batch.
	for batch := range 32 {
		var rhs halvesRight
		for lane := range 4 {
			rhs[4*batch+lane][lane] = 1
		}
		checkHalves(t, &rhs, batch)
	}
	var rhs halvesRight
	for i := range rhs {
		rhs[i] = [4]int8{-128, 127, int8(i*83 + 61), int8(255*(i&1) - 128)}
	}
	checkHalves(t, &rhs, 32)
	for i := range rhs {
		rhs[i] = [4]int8{0, int8(i - 64), int8(63 - i), int8(i*i - 123)}
	}
	checkHalves(t, &rhs, 33)
}

// The Walsh family cannot select all high columns together. Use an
// unrestricted mask pair to reach the -32768 endpoint of the numerator.
func TestHalves4KiBBoundary(t *testing.T) {
	var tab halvesTable
	low := halvesWord{-8192, 8128, -1, 0}
	high := halvesWord{-8192, 8128, 0, -1}
	tab[1][0] = high
	tab[1][1] = halvesCombine(high, low, false)
	tab.independent(low)
	for j := range 2 {
		for lane, f := range tab[0][0] {
			g := int32(tab[1][j][lane])
			same := g + int32(f)
			flip := g + int32(^f)
			want := int32(low[lane]) + int32(high[lane])
			if same != 2*int32(high[lane])+1 || flip != 2*want || flip != int32(int16(flip)) {
				t.Fatalf("j=%d lane=%d numerators=%d,%d", j, lane, same, flip)
			}
		}
	}
}
