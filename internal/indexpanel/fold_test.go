//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"slices"
	"testing"
)

type foldSet [2]uint64

func (s *foldSet) add(i int) { s[(i&127)>>6] |= 1 << (i & 63) }

// Enumerate the represented subsets without calling foldLayout,
// foldOuter, or either product implementation.
func foldReference(q int) []foldSet {
	n := map[int]int{0: 16, 3: 14, 4: 19, 5: 24}[q]
	start := func(i int) int { return i * 128 / n }
	var v []foldSet
	for i := range n {
		a, b := start(i), start(i+1)
		for mask := 0; mask < 1<<(b-a); mask++ {
			var s foldSet
			for u := mask; u != 0; u &= u - 1 {
				s.add(a + bits.TrailingZeros(uint(u)))
			}
			v = append(v, s)
		}
		if q == 0 {
			continue
		}
		c := start(i + q)
		for x := b - 1; x+23 >= c; x-- {
			for sel := 0; sel < 1<<(b-x-1); sel++ {
				var head foldSet
				head.add(x)
				for u := sel; u != 0; u &= u - 1 {
					head.add(x + 1 + bits.TrailingZeros(uint(u)))
				}
				for tail := 1; tail < 1<<(x+24-c); tail++ {
					s := head
					for u := tail; u != 0; u &= u - 1 {
						s.add(c + bits.TrailingZeros(uint(u)))
					}
					v = append(v, s)
				}
			}
		}
	}
	return v
}

func TestFoldEveryAtom(t *testing.T) {
	for q, length := range map[int]int{0: 4096, 3: 9678, 4: 2387, 5: 1112} {
		ref := foldReference(q)
		var l foldLayout
		l.init(q, true)
		p := &Fold{reads: q}
		if len(ref) != length || l.total != length || p.WorkLen4() != 2*length {
			t.Fatal(q, len(ref), l.total)
		}
		seen := make(map[foldSet]bool)
		b := windowRight(71 + q)
		want := make([]uint32, 2*length)
		for i, s := range ref {
			seen[s] = true
			for j := range 4 {
				var val int16
				for k, u := range s {
					for ; u != 0; u &= u - 1 {
						val += int16(b[4*(k*64+bits.TrailingZeros64(u))+j])
					}
				}
				want[2*i+j/2] |= uint32(uint16(val)) << (16 * (j & 1))
			}
		}
		if len(seen) != length-l.n+1 {
			t.Fatal("distinct", q, len(seen))
		}
		for _, native := range []bool{false, quotaNative(b, want)} {
			got := make([]uint32, len(want))
			for i := range got {
				got[i] = 0x11111111
			}
			p.fill(got, b, native)
			if !slices.Equal(got, want) {
				for i, x := range got {
					if x != want[i] {
						t.Fatal("fill", q, native, i/2, x, want[i])
					}
				}
			}
		}
	}
}

func TestFoldEverySupport(t *testing.T) {
	for _, mode := range []int{0, 3, 4, 5, 6} {
		q, direct := mode, mode == 6
		if direct {
			q = 4
		}
		ref := foldReference(q)
		width, extra, reads := 4, 1024, q
		if q == 0 {
			reads, extra = 4, 0
		}
		if direct {
			width, extra = 6, 0
		}
		var used [128]bool
		for rot := range localRotations() {
			eachLocalShape(t, rot, func(cols []byte, count int) {
				m := len(cols) / 16
				p, err := PackFold(cols, m, 128, 16, q, direct)
				if err != nil || p.Bytes() != width*m+extra {
					t.Fatal(mode, err)
				}
				for i := range m {
					c := p.codes[i*p.stride:]
					if extra != 0 {
						used[c[1]>>9] = true
					}
					ids := p.ranks(c)
					var target, got foldSet
					for _, x := range cols[16*i : 16*i+16] {
						target.add(int(x))
					}
					for _, id := range ids[:reads] {
						v := ref[id]
						if v[0]&got[0] != 0 || v[1]&got[1] != 0 {
							t.Fatal(mode, i, "overlap", ids)
						}
						got[0] |= v[0]
						got[1] |= v[1]
					}
					if got != target {
						t.Fatal(mode, i, cols[16*i:16*i+16], ids, got, target)
					}
				}
				checkLocalProduct(t, "fold", p, cols, count+rot)
			})
		}
		n := 0
		for _, v := range used {
			if v {
				n++
			}
		}
		if n != map[int]int{3: 98, 4: 97, 5: 96}[mode] {
			t.Fatal(mode, "tags", n)
		}
	}
}

func TestFoldInvalid(t *testing.T) {
	var p *Fold
	if p.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	row := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	for _, q := range []int{-1, 0, 1, 2, 3, 4, 5, 6, 7} {
		for _, direct := range []bool{false, true} {
			p, err := PackFold(row, 1, 128, 16, q, direct)
			if (direct && q != 4) || (q != 0 && (q < 3 || q > 5)) {
				if err != ErrShape {
					t.Fatal("unexpected mode", q, direct)
				}
				continue
			}
			if err != nil {
				t.Fatal(q, direct, err)
			}
			checkLocalInvalid(t, p, 1)
			checkLocalProduct(t, "single", p, row, 0)
			for _, v := range []byte{14, 24, 64, 128} {
				row[15] = v
				if _, err := PackFold(row, 1, 128, 16, q, direct); err != ErrShape {
					t.Fatal(v)
				}
			}
			row[15] = 15
		}
	}
}
