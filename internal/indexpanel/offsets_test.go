//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"slices"
	"testing"
)

// Define every physical atom by its original support. Unused gaps
// are distinguished from valid zero masks.
func offsetReference(t *testing.T, mode OffsetMode) ([]foldSet, []bool) {
	t.Helper()
	size := [...]int{3124, 10384, 1461, 9678, 9678}
	v := make([]foldSet, size[mode])
	valid := make([]bool, len(v))
	put := func(at int, s foldSet) {
		if valid[at] {
			t.Fatal("duplicate", mode, at)
		}
		v[at], valid[at] = s, true
	}
	if mode >= Rank5 {
		full := foldReference(3)
		start, a, b := 0, 0, 8192
		for j := range 14 {
			n := 128*(j+1)/14 - start
			for range 1 << n {
				put(a, full[0])
				a++
				full = full[1:]
			}
			start += n
			for len(full) > 0 && full[0] != (foldSet{}) {
				put(b, full[0])
				b++
				full = full[1:]
			}
		}
		if a != 8192 || b != len(v) {
			t.Fatal(a, b)
		}
		return v, valid
	}
	mask := func(x, m int) (s foldSet) {
		for m != 0 {
			s.add(x + bits.TrailingZeros(uint(m)))
			m &= m - 1
		}
		return
	}
	width := [...]int{7, 9, 5}[mode]
	h := [...]int{148, 641, 49}[mode]
	last := [...]int{21, 16, 29}[mode]
	q := [...]int{4, 3, 5}[mode]
	for i := 0; i <= last; i++ {
		w := width
		if i == last {
			w = [...]int{4, 7, 5}[mode]
		}
		for m := range 1 << w {
			put(i*h+m, mask(i*width, m))
		}
	}
	if mode == Stride5 {
		for m := range 8 {
			put(1453+m, mask(150, m))
		}
	}
	for j := range [...]int{18, 14, 26}[mode] {
		at := j*h + (1 << width)
		if mode == Stride7 {
			at += 3 * h
			for m := 1; m < 16; m++ {
				put(at, mask(7*j+3, m))
				at++
			}
		}
		end := width * (j + q)
		for x := width*(j+1) - 1; x+23 >= end; x-- {
			for sel := range 1 << (width*(j+1) - x - 1) {
				left := mask(x, 2*sel+1)
				for tail := 1; tail < 1<<(x+24-end); tail++ {
					right := mask(end, tail)
					put(at, foldSet{left[0] | right[0], left[1] | right[1]})
					at++
				}
			}
		}
	}
	return v, valid
}

func TestOffsetAtoms(t *testing.T) {
	for mode := Stride7; mode <= Rank5Pad; mode++ {
		ref, valid := offsetReference(t, mode)
		b := windowRight(38 + int(mode))
		p := Offsets{mode: mode}
		w := make([]uint32, p.WorkLen4())
		if len(ref)*2 != len(w) {
			t.Fatal("size", mode)
		}
		for _, native := range []bool{false, quotaNative(b, w)} {
			for i := range w {
				w[i] = 0xc0de1234
			}
			p.fill(w, b, native)
			for i, s := range ref {
				if !valid[i] {
					if w[2*i] != 0xc0de1234 || w[2*i+1] != 0xc0de1234 {
						t.Fatal("unexpected write", mode, i)
					}
					continue
				}
				for j := range 4 {
					var want int16
					for g, m := range s {
						for m != 0 {
							want += int16(b[4*(64*g+bits.TrailingZeros64(m))+j])
							m &= m - 1
						}
					}
					got := int16(w[2*i+j/2] >> (16 * (j & 1)))
					if got != want {
						t.Fatal(mode, native, i, s, j, got, want)
					}
				}
			}
		}
	}
}

func TestOffsetEverySupport(t *testing.T) {
	for mode := Stride7; mode <= Rank5Pad; mode++ {
		ref, valid := offsetReference(t, mode)
		used := make([]bool, len(ref))
		for rot := range localRotations() {
			eachLocalShape(t, rot, func(cols []byte, count int) {
				m := len(cols) / 16
				p, err := PackOffsets(cols, m, 128, 16, mode)
				if err != nil || p.Bytes() != m*[5]int{4, 4, 4, 5, 6}[mode] {
					t.Fatal(mode, m, err)
				}
				for i := range m {
					ids, n := p.ranks(i)
					var got, target foldSet
					for _, x := range cols[i*16 : i*16+16] {
						target.add(int(x))
					}
					for _, v := range ids[:n] {
						s := ref[v]
						if !valid[v] || s[0]&got[0] != 0 || s[1]&got[1] != 0 {
							t.Fatal(mode, i, ids, "invalid or duplicate")
						}
						used[v] = true
						got[0] |= s[0]
						got[1] |= s[1]
					}
					if target != got {
						t.Fatal(mode, i, ids, target, got)
					}
				}
				checkLocalProduct(t, "offset", p, cols, count+rot)
			})
		}
		if mode < Rank5 && localRotations() == 128 {
			n := 0
			for _, b := range used {
				if b {
					n++
				}
			}
			if n != [3]int{3048, 10124, 1388}[mode] {
				t.Fatal(mode, n)
			}
		}
	}
}

func TestOffsetEdges(t *testing.T) {
	var f *Offsets
	if f.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	for mode := Stride7; mode <= Rank5Pad; mode++ {
		for x := range 128 {
			row := make([]byte, 16)
			for j := range 16 {
				row[j] = byte((x + j) & 127)
			}
			row[15] = byte((x + 23) & 127)
			slices.Sort(row)
			for _, cols := range [][]byte{row, append(slices.Clone(row), row...)} {
				p, err := PackOffsets(cols, len(cols)/16, 128, 16, mode)
				if err != nil {
					t.Fatal(err)
				}
				if len(cols) == 16 {
					checkLocalInvalid(t, p, len(cols)/16)
				}
				checkLocalProduct(t, "offset edge", p, cols, x)
			}
		}
		for _, x := range []byte{14, 24, 75, 128} {
			if _, err := PackOffsets([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, x}, 1, 128, 16, mode); err != ErrShape {
				t.Fatal(mode, x)
			}
		}
	}
	for _, mode := range []OffsetMode{-1, Rank5Pad + 1} {
		if _, err := PackOffsets([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}, 1, 128, 16, mode); err != ErrShape {
			t.Fatal(mode)
		}
	}
}
