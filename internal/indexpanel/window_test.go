//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"slices"
	"testing"
)

func windowRight(seed int) []int8 {
	b := make([]int8, 512)
	for i := range b {
		b[i] = int8((i+seed)*(i*13+seed*7) ^ ((i + seed) >> 3))
		if i%4 == 0 {
			b[i] = -128
		}
		if i%4 == 1 {
			b[i] = 127
		}
	}
	return b
}

func TestWindowTable(t *testing.T) {
	for seed := range 5 {
		b := windowRight(seed + 3)
		w := make([]uint32, 4098)
		for i := range w {
			w[i] = 0x55555555
		}
		winFill(w[1:4097:4097], b, quotaNative(b, w[1:]))
		if w[0] != 0x55555555 || w[4097] != 0x55555555 {
			t.Fatal("outside workspace")
		}
		for i := range 2048 {
			x := i % 128
			for j := range 4 {
				sum := int(b[4*x+j])
				if i < 1920 {
					sum += int(b[4*((x+i/128+1)%128)+j])
				} else {
					for k := 1; k < 24; k++ {
						sum += int(b[4*((x+k)%128)+j])
					}
				}
				if int(int16(w[1+2*i+j/2]>>(16*(j&1)))) != sum {
					t.Fatal("table", i, j)
				}
			}
		}
	}
}

func checkWinProduct(t *testing.T, cols []byte, seed int, exhaustive bool) {
	t.Helper()
	m := len(cols) / 16
	b := windowRight(seed)
	expected := make([]int32, 4*m)
	for i, v := range cols {
		for j := range 4 {
			expected[4*(i/16)+j] += int32(b[4*int(v)+j])
		}
	}
	for _, width := range []int{4, 6, 8} {
		p, err := PackWindow(cols, m, 128, 16, width)
		if err != nil || p.Bytes() != width*m || p.WorkLen4() != 4096 {
			t.Fatal("pack", width, err)
		}
		if exhaustive {
			for i := range m {
				w := p.words[i*p.stride : (i+1)*p.stride]
				x, ids := winDecode(w)
				var got uint32 = 1<<24 - 1
				for j, id := range ids {
					if id >= 1920 || (width != 4 && j > 0 && id >= 1024) {
						t.Fatal("bad rank", ids)
					}
					a := (id - x) & 127
					c := a + 1 + (id >> 7)
					if c >= 24 || got>>a&1 == 0 || got>>c&1 == 0 {
						t.Fatal("holes", a, c, ids)
					}
					got &^= 1<<a | 1<<c
				}
				for _, index := range cols[16*i : 16*i+16] {
					got &^= 1 << ((uint32(index) - x) & 127)
				}
				if got != 0 {
					t.Fatal("wrong support", i, width)
				}
			}
		}
		work := make([]uint32, 4097)
		out := make([]int32, len(expected)+2)
		for i := range out {
			out[i] = 0x33333333
		}
		work[4096] = 0x77777777
		err = p.Mul4(out[1:1+4*m:1+4*m], b, work[:4096:4096])
		if err != nil || work[4096] != 0x77777777 || out[0] != 0x33333333 || out[len(out)-1] != 0x33333333 {
			t.Fatal("guard", m, width, err)
		}
		if !slices.Equal(out[1:1+4*m], expected) {
			t.Fatal("output", m, width)
		}
		if !exhaustive {
			for i := range b {
				prev := b[i]
				b[i] = 0
				for j := range 4 * m {
					out[1+j] = 11
				}
				if p.Mul4(out[1:1+4*m], b, work) != nil {
					t.Fatal("rhs")
				}
				for j := range 4 * m {
					val := expected[j]
					if j%4 == i%4 && slices.Contains(cols[16*(j/4):16*(j/4)+16], byte(i/4)) {
						val -= int32(prev)
					}
					if out[j+1] != val {
						t.Fatal("changed RHS", width, i, j)
					}
				}
				b[i] = prev
			}
		}
	}
}

// A support has a unique long empty gap. Anchor the first selected
// position after it. Every relative support is then 0 plus 15 of 1..23.
func TestWindowEverySupport(t *testing.T) {
	eachLocalShape(t, 0, func(cols []byte, count int) { checkWinProduct(t, cols, count, true) })
}

func eachLocalShape(t *testing.T, extra int, fn func([]byte, int)) {
	count := 0
	cols := make([]byte, 0, 4093*16)
	var positions [24]int
	for mask := uint32(1<<15 - 1); mask < 1<<23; {
		rot := (count + extra) & 127
		for j := range 24 {
			positions[j] = (j + rot) & 127
		}
		occupied := mask<<1 | 1
		for _, start := range []int{128 - rot, 0} {
			end := min(start+24, 24)
			if start == 0 {
				end = min(end, 128-rot)
			}
			for j := start; j < end; j++ {
				if occupied>>j&1 != 0 {
					cols = append(cols, byte(positions[j]))
				}
			}
		}
		count++
		if len(cols) == cap(cols) {
			fn(cols, count)
			cols = cols[:0]
		}
		x := mask & -mask
		y := mask + x
		mask = y | ((y ^ mask) >> (2 + bits.TrailingZeros32(x)))
	}
	if len(cols) != 0 {
		fn(cols, count)
	}
	if count != 490314 {
		t.Fatal("relative supports", count)
	}
}

func TestWindowEdges(t *testing.T) {
	for _, a := range [][]byte{
		{0, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		{0, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 23},
		{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 127},
	} {
		checkWinProduct(t, a, 1, false)
		checkWinProduct(t, append(slices.Clone(a), a...), 3, false)
	}
}

func TestWindowInvalid(t *testing.T) {
	good := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	for _, x := range []byte{14, 24, 64, 128} {
		a := slices.Clone(good)
		a[15] = x
		if _, err := PackWindow(a, 1, 128, 16, 6); err != ErrShape {
			t.Fatal("accepted", x)
		}
	}
	for _, v := range [][4]int{{1, 128, 16, 5}, {2, 128, 16, 6}, {1, 127, 16, 6}, {1, 128, 15, 6}, {0, 128, 16, 8}} {
		if _, err := PackWindow(good, v[0], v[1], v[2], v[3]); err != ErrShape {
			t.Fatal("dimensions", v)
		}
	}
	p, _ := PackWindow(good, 1, 128, 16, 6)
	dst, b, work := make([]int32, 4), windowRight(2), make([]uint32, 4096)
	for _, err := range []error{(*Window)(nil).Mul4(dst, b, work), new(Window).Mul4(dst, b, work), p.Mul4(dst[:3], b, work),
		p.Mul4(dst, b[:511], work), p.Mul4(dst, b, work[:4095])} {
		if err != ErrShape {
			t.Fatal("invalid multiplication", err)
		}
	}
}
