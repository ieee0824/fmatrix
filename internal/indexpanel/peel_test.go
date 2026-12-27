//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe)

package indexpanel

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"
)

// Reconstruct each binary coefficient as an ordinary integer sum.
// A correct product for one right hand side alone would not catch
// double coverage when two of its entries are equal.
func checkPeelPlan(t *testing.T, a []int8, m, k int, p *BitCutPlan) {
	t.Helper()
	n := p.Groups()
	if n < 1 || n > 16 {
		t.Fatal("groups", n)
	}
	at := stripHeader + 4*n
	step, end := int(binary.LittleEndian.Uint16(p.data[1:])), int(binary.LittleEndian.Uint16(p.data[3:]))
	slots := make([]bool, end)
	keys := make([][]peelMask, n)
	for j := range n {
		pos := stripHeader + j*4
		width := int(p.data[pos])
		off, q := int(p.data[pos+2]), int(p.data[pos+3])+1
		if width == 0 || width > k || off+q > 256 {
			t.Fatal("table bounds")
		}
		size := (width + 7) / 8
		ids := p.data[at : at+width]
		for h, c := range ids {
			if int(c) >= k || h > 0 && c <= ids[h-1] {
				t.Fatal("column order")
			}
		}
		at += 8 * size
		keys[j] = make([]peelMask, q)
		for i := range q {
			if slots[j*step+off+i] {
				t.Fatal("workspace alias")
			}
			slots[j*step+off+i] = true
			for h := range 8 * size {
				if p.data[at+h/8]>>(h%8)&1 != 0 {
					if h >= width {
						t.Fatal("pad")
					}
					keys[j][i].set(int(ids[h]))
				}
			}
			at += size
		}
	}
	if at+n*m != p.Bytes() {
		t.Fatal("record size")
	}
	for i := range m {
		var mask peelMask
		for j := range n {
			off := int(p.data[stripHeader+4*j+2])
			x := keys[j][int(p.data[at+i*n+j])-off]
			for h := range mask {
				if mask[h]&x[h] != 0 {
					t.Fatal("overlap", i, j)
				}
				mask[h] |= x[h]
			}
		}
		for j := range k {
			if int8(mask.bit(j)) != a[k*i+j] {
				t.Fatal("reconstruction", i, j)
			}
		}
	}
	b := make([]int8, 4*k)
	w := make([]uint32, p.WorkLen4()+1)
	dst := make([]int32, 4*m+1)
	w[len(w)-1], dst[4*m] = 0xfacadede, -112233
	clone := slices.Clone(p.data)
	for trial := range 3 {
		for i := range b {
			b[i] = [3]int8{-128, 127, int8(i*97 + i/3)}[trial]
		}
		for i := range w[:len(w)-1] {
			w[i] = 0x1278ee90
		}
		if err := p.Mul4(dst[:4*m], b, w[:len(w)-1]); err != nil {
			t.Fatal(err)
		}
		for i := range m {
			var x [4]int32
			for j, v := range a[i*k : (i+1)*k] {
				if v == 1 {
					for d := range 4 {
						x[d] += int32(b[4*j+d])
					}
				}
			}
			if !slices.Equal(x[:], dst[4*i:4*i+4]) {
				t.Fatal("product", i)
			}
		}
	}
	if !slices.Equal(clone, p.data) || w[len(w)-1] != 0xfacadede || dst[m*4] != -112233 {
		t.Fatal("mutation")
	}
	if testing.AllocsPerRun(1, func() { _ = p.Mul4(dst[:4*m], b, w[:len(w)-1]) }) != 0 {
		t.Fatal("allocated")
	}
}

func TestPeelShapes(t *testing.T) {
	a := make([]int8, 16)
	for _, v := range [][3]int{{1, 8, 0}, {0, 16, 0}, {2, 8, -1}, {2, 8, 8}, {1, 136, 0}, {1, 15, 0}, {65537, 8, 0}} {
		if _, err := PackPeel(a, v[0], v[1], v[2], false); err != ErrShape {
			t.Fatal(v)
		}
	}
	for _, b := range []int8{-128, -1, 2, 127} {
		a[11] = b
		if _, err := PackPeel(a, 2, 8, 0, true); err != ErrShape {
			t.Fatal(b)
		}
	}
}

func TestPeel(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261228, 127))
	for _, k := range []int{8, 16, 24, 40, 72, 120, 128} {
		for _, m := range []int{1, 256, 257, 1021} {
			a := make([]int8, k*m)
			if m != 1 {
				for i := range m {
					for j := range k {
						if j < 9 {
							a[i*k+j] = int8((i >> j) & 1)
						} else if j%5 != 0 {
							a[i*k+j] = int8(rng.Uint32() & 1)
						}
					}
				}
			}
			saved := slices.Clone(a)
			for _, start := range []int{0, k - 1} {
				for _, extend := range []bool{false, true} {
					p, err := PackPeel(a, m, k, start, extend)
					if err != nil || p.Groups() > k/8 || !slices.Equal(a, saved) {
						t.Fatal(k, m, start, extend, err)
					}
					checkPeelPlan(t, a, m, k, p)
				}
			}
		}
	}
}

func TestPeelFullAndPartial(t *testing.T) {
	// x,y byte masks with disjoint supports. At x=0 we see all y,
	// and every class contains y=0. A common hidden x contribution
	// in each mixed bit can be removed without knowing the factors.
	for _, complement := range []bool{false, true} {
		var a []int8
		k := 24
		for x := range 256 {
			for y := range 256 {
				if x&y != 0 {
					continue
				}
				for j := range 8 {
					a = append(a, int8(x>>j)&1)
				}
				for j := range 8 {
					a = append(a, int8(y>>j)&1)
				}
				for j := range 8 {
					bit := int8((x|y)>>j) & 1
					if complement {
						bit = int8(y>>j)&1 ^ 1
					}
					a = append(a, bit)
				}
			}
		}
		m := len(a) / k
		if m != 6561 {
			t.Fatal(m)
		}
		for _, extend := range []bool{false, true} {
			p, err := PackPeel(a, m, k, 0, extend)
			want := 3
			if extend != complement {
				want = 2
			}
			if err != nil || p.Groups() != want {
				t.Fatal(complement, extend, err, p.Groups(), want)
			}
			checkPeelPlan(t, a, m, k, p)
		}
	}
}
