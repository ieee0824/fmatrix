package indexpanel

import (
	"bytes"
	"math/bits"
	"math/rand/v2"
	"testing"
)

func shiftRow(t *testing.T, row []int8) {
	t.Helper()
	k := len(row)
	var packed [16]byte
	for j, x := range row {
		packed[j/8] |= byte(x) << (j & 7)
	}
	v := turnMark(packed[:(k+7)/8])
	f, n := bestTail(row, v.minus)
	if v.plus+v.minus != f {
		t.Fatal("cost", row)
	}
	var valid [4]uint32
	var starts [2]int
	cover := func(j int) int {
		return int((v.raw[j/32] ^ v.singles[j/32]) >> (j & 31) & 1)
	}
	// Directly price the two changed unary costs and the two edges.
	for j := 1; j+1 < k; j++ {
		z := cover(j)
		if z != cover(j+1) {
			continue
		}
		right := 0
		if j+2 < k {
			right = cover(j + 2)
		}
		price := (z ^ int(row[j])) + (z ^ int(row[j+1])) + (z ^ cover(j-1)) + (z ^ right)
		if price == 2 {
			valid[j/32] |= 1 << (j & 31)
			starts[z]++
		}
	}
	for j, mask := range valid {
		if v.adjustable(j) != mask {
			t.Fatal("mask", row, j, v.adjustable(j), mask)
		}
	}
	for mode := ShiftSingle; mode <= ShiftCached; mode++ {
		got := v
		got.adjust(mode)
		expect := n
		if mode <= ShiftBatch {
			expect = v.minus
			for d := 1; d <= 3; d++ {
				if mode == ShiftSingle && d > 1 {
					break
				}
				switch {
				case d <= starts[1] && (v.minus-d)&3 <= f&3:
					expect = v.minus - d
				case d <= starts[0] && (v.minus+d)&3 <= f&3:
					expect = v.minus + d
				}
				if expect != v.minus {
					break
				}
			}
			if v.minus&3 <= f&3 {
				expect = v.minus
			}
		}
		if got.minus != expect || got.plus != f-expect {
			t.Fatal("wrong count", row, mode, v.minus, got.minus, expect, n)
		}
		if got.minus == v.minus && got != v {
			t.Fatal("failed rollback", row, mode)
		}
		var total, negative int
		var next uint32
		for j := 3; j >= 0; j-- {
			s, e := got.singles[j], got.ends[j]
			u := got.raw[j] ^ s
			if e != u^(u>>1|next<<31) || e&s != 0 {
				t.Fatal("coefficient", row, mode)
			}
			total += bits.OnesCount32(s | e)
			negative += bits.OnesCount32((s | e) &^ got.raw[j])
			next = u
		}
		if total != f || negative != got.minus {
			t.Fatal("symbols", row, mode)
		}
	}
}

func TestShiftMoves(t *testing.T) {
	for _, word := range []string{"1010101", "10110101", "0111001010101011"} {
		a := make([]int8, len(word))
		for i, c := range word {
			a[i] = int8(c - '0')
		}
		shiftRow(t, a)
	}
	rng := rand.New(rand.NewPCG(32, 3))
	for k := 1; k <= 128; k++ {
		m := 151
		if k <= 14 {
			m = 1 << k
		}
		a := make([]int8, m*k)
		b := make([]int8, 4*k)
		for j := range b {
			b[j] = [...]int8{-128, 127, int8(j), int8(rng.Uint32())}[j%4]
		}
		for i := range m {
			row := a[i*k : i*k+k]
			for j := range row {
				switch {
				case k <= 14:
					row[j] = int8(i>>j) & 1
				case i < 2:
					row[j] = int8(i)
				case i < 5:
					row[j] = int8(i+j) & 1
				case i < 29:
					if (j-i)&7 == 0 {
						row[j] = 1
					}
				default:
					row[j] = int8(rng.IntN(2))
				}
			}
			shiftRow(t, row)
		}
		want := reference(a, b, m, k)
		for mode := ShiftSingle; mode <= ShiftCached; mode++ {
			p, e := PackShifts(a, m, k, mode)
			if e != nil {
				t.Fatal(k, mode, e)
			}
			check(t, p, b, want)
			if mode == ShiftCached {
				q, e := PackSignedWindow(a, m, k, WindowBook)
				if e != nil {
					t.Fatal(e)
				}
				a, b := p.streams()
				x, y := q.streams()
				if !bytes.Equal(b, y) || len(a) != len(x) {
					t.Fatal("different headers", k)
				}
			}
		}
	}
}

func TestShiftReject(t *testing.T) {
	a := make([]int8, 128)
	for _, v := range [][3]int{{1, 0, 0}, {0, 128, 0}, {1, 129, 1}, {1, 128, 6}, {2, 128, 0}, {-1, 1, 0}} {
		if _, e := PackShifts(a, v[0], v[1], ShiftMode(v[2])); e == nil {
			t.Fatal(v)
		}
	}
	for j := range a {
		a[j] = 2
		if _, e := PackShifts(a, 1, 128, ShiftLocal); e == nil {
			t.Fatal(j)
		}
		a[j] = 0
	}
}
