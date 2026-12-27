//go:build !armprobe || (paintprobe && zerofastprobe && rows23probe)

package indexpanel

import (
	"slices"
	"testing"
)

func TestOrbit19EntireAlphabet(t *testing.T) {
	seen := make([]bool, 1<<19)
	var rows [5][3]byte
	n := 0
	check := func(r [3]byte) {
		q := orbit19(r)
		if q >= 1<<19 || seen[q] {
			t.Fatal("code out of range or reused", r, q)
		}
		seen[q] = true
		x, y, z := fromOrbit19(q)
		got := [3]byte{byte(x), byte(y), byte(z)}
		if r[2] == 0 {
			slices.Sort(got[:2])
			if q>>13 != 0 {
				t.Fatal("missing term", r, q)
			}
		} else {
			slices.Sort(got[:])
			if q>>13 == 0 {
				t.Fatal("missing gap", r, q)
			}
		}
		if got != r {
			t.Fatal("round trip", q, r, got)
		}
		rows[n%5] = r
		n++
		if n%5 == 0 || n == 349504 {
			var data [12]byte
			packOrbit19(data[:], rows)
			if data[11]&128 != 0 {
				t.Fatal("spare bit")
			}
			for j, word := range unpackOrbit19(data[:]) {
				if word != orbit19(rows[j]) {
					t.Fatal("block", j, rows[j], word)
				}
			}
		}
	}
	for x := 0; x < 128; x++ {
		for y := x + 1; y < 128; y++ {
			check([3]byte{byte(x), byte(y)})
			for z := y + 1; z < 128; z++ {
				check([3]byte{byte(x), byte(y), byte(z)})
			}
		}
	}
	if n != 349504 {
		t.Fatal(n)
	}
}

func TestRows23Modes(t *testing.T) {
	for _, kind := range []int{0, 1, 2} {
		// Every pattern of present or missing third terms in a four-row block.
		a := make([]int8, 128*64)
		for i := range 64 {
			r := a[128*i : 128*(i+1)]
			x := 37 * i % 128
			r[x], r[(x+64)%128] = 1, 1
			if kind == 1 || (kind == 2 && (i/4)&(1<<(i%4)) != 0) {
				r[(x+127)%128] = 1
			}
		}
		for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 16, 17, 19, 20, 21, 60, 61, 62, 63, 64} {
			third, extra, words := 0, 0, 0
			left := a[:128*m]
			for i := 0; i < m; i += 4 {
				count := 0
				for j := i; j < min(m, i+4); j++ {
					ones := 0
					for _, v := range left[128*j : 128*j+128] {
						ones += int(v)
					}
					count += ones - 2
				}
				if i+4 <= m && count != 0 {
					extra += count
					words++
				}
				third += count
			}
			for mode := Rows23ELL; mode <= Rows23Orbit; mode++ {
				p, err := PackRows23(left, m, 128, mode)
				if err != nil {
					t.Fatal(err)
				}
				size, work := 3*m, 0
				switch mode {
				case Rows23ELL:
					if third == 0 {
						size = 2 * m
					} else if third < m {
						work = 129
					}
				case Rows23Block:
					size = 8*(m/4) + 4*words + 3*(m%4)
				case Rows23Split:
					size = 8*(m/4) + extra + 3*(m%4)
				case Rows23Orbit:
					size = 12*(m/5) + 3*(m%5)
				}
				if p.Bytes() != size || p.WorkLen4() != work || cap(p.code) != size {
					t.Fatal(m, mode, size, p.Bytes(), work, p.WorkLen4())
				}
				orig := p.code
				for _, shift := range [][2]int{{0, 0}, {1, 0}, {2, 0}, {3, 0}, {0, 1}, {0, 2}, {0, 3}} {
					p.code = pickZeroAligned[byte](size, shift[0])
					copy(p.code, orig)
					b := pickZeroAligned[int8](512, shift[1])
					for j := range 128 {
						b[4*j], b[4*j+1], b[4*j+2], b[4*j+3] = -128, 127, int8(37*j), int8(21-15*j)
					}
					before := slices.Clone(b)
					want := make([]int32, 4*m)
					for q, v := range left {
						for lane := range 4 {
							want[4*(q/128)+lane] += int32(v) * int32(b[4*(q%128)+lane])
						}
					}
					dst, w := make([]int32, 4*m+2), make([]uint32, work+2)
					for i := range dst {
						dst[i] = -12345
					}
					for i := range w {
						w[i] = 0x99ff7733
					}
					err = p.Mul4(dst[1:1+4*m], b, w[1:1+work])
					if err != nil || !slices.Equal(dst[1:1+4*m], want) {
						t.Fatalf("mode=%v kind=%d m=%d shift=%v err=%v: got %v want %v", mode, kind, m, shift, err, dst, want)
					}
					if !slices.Equal(b, before) || !slices.Equal(p.code, orig) || dst[0] != -12345 || dst[4*m+1] != -12345 || w[0] != 0x99ff7733 || w[1+work] != 0x99ff7733 {
						t.Fatal("guard", mode, m)
					}
				}
			}
		}
	}
}

func TestRows23RejectsInvalidShapes(t *testing.T) {
	a := make([]int8, 128*7)
	for i := range 7 {
		a[128*i], a[128*i+1] = 1, 1
	}
	a[2] = 1
	for mode := Rows23ELL; mode <= Rows23Orbit; mode++ {
		p, err := PackRows23(a, 7, 128, mode)
		if err != nil {
			t.Fatal(err)
		}
		b, d, w := make([]int8, 512), make([]int32, 28), make([]uint32, p.WorkLen4())
		if p.Mul4(d, b[:511], w) != ErrShape || p.Mul4(d[:27], b, w) != ErrShape || len(w) > 0 && p.Mul4(d, b, w[:len(w)-1]) != ErrShape {
			t.Fatal("bad product accepted")
		}
		for _, r := range [][4]int8{{}, {0, 0, 1, 0}, {1, 1, -1, 0}, {1, 1, 2, 0}, {1, 1, 1, 1}} {
			for i := range 7 {
				src := slices.Clone(a)
				copy(src[128*i:], r[:])
				if _, err = PackRows23(src, 7, 128, mode); err != ErrShape {
					t.Fatal("bad row", mode, i, r)
				}
			}
		}
	}
	for _, shape := range [][3]int{{0, 128, 0}, {6, 128, 1}, {7, 129, 1}, {7, 128, 6}, {-1, 128, 3}} {
		if _, err := PackRows23(a, shape[0], shape[1], Rows23Mode(shape[2])); err != ErrShape {
			t.Fatal("bad shape", shape)
		}
	}
	if (*Rows23Plan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil plan")
	}
}
