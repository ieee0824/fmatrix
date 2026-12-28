package tritslim

import (
	"slices"
	"testing"
)

func TestWindows(t *testing.T) {
	for n := 2; n <= 3; n++ {
		codes := pairs[:]
		if n == 3 {
			codes = triples[:]
		}
		for i, v := range codes {
			j := i
			for r := range n {
				if int(sequence[int(v)+r]-'0') != j%3 {
					t.Fatal(i, v, n)
				}
				j /= 3
			}
		}
	}
	for q := range 243 {
		if q/9 != q*57>>9 {
			t.Fatal(q)
		}
	}
}
func check(t *testing.T, a []int8, m, k int) {
	t.Helper()
	p, e := Pack(a, m, k)
	if e != nil {
		t.Fatal(e)
	}
	want := []int{0, (m + 4) / 5, (m + 1) / 2, (5*m + 7) / 8}[k]
	if p.Bytes() != want || p.BackingBytes() != want || p.WorkLen4() > 116 {
		t.Fatal(m, k, p.Bytes(), p.BackingBytes())
	}
	for _, n := range []int{1, 2, 4} {
		b := make([]int8, k*n)
		for i := range b {
			b[i] = []int8{-128, 127, -3, 0, 121, 46, -82}[i%7]
		}
		count, run := p.WorkLen1(), p.Mul1
		if n == 2 {
			count, run = p.WorkLen2(), p.Mul2
		}
		if n == 4 {
			count, run = p.WorkLen4(), p.Mul4
		}
		w := make([]uint32, count+2)
		z := make([]int32, m*n+2)
		for i := range w {
			w[i] = 0xbad0beef
		}
		for i := range z {
			z[i] = 0x71dc0ffe
		}
		work, dst := w[1:count+1], z[1:m*n+1]
		if run(dst, b, work[:count-1]) != ErrShape || run(dst[1:], b, work) != ErrShape || run(dst, b[:len(b)-1], work) != ErrShape {
			t.Fatal("shape", m, k, n)
		}
		for repeat := range 2 {
			if err := run(dst, b, work); err != nil {
				t.Fatal(err)
			}
			for i, x := range dst {
				var want int32
				for h := range k {
					want += int32(a[i/n*k+h]) * int32(b[h*n+i%n])
				}
				if x != want {
					t.Fatalf("m=%d k=%d n=%d pass=%d at %d: %d != %d", m, k, n, repeat, i, x, want)
				}
			}
			slices.Reverse(b)
			b[0]++
		}
		if w[0] != 0xbad0beef || w[len(w)-1] != w[0] || z[0] != 0x71dc0ffe || z[len(z)-1] != z[0] {
			t.Fatal("outside buffer")
		}
	}
}
func TestAllWords(t *testing.T) {
	// All five-row streams, including partial final writes.
	for m := 1; m <= 5; m++ {
		for id := range 243 {
			a := make([]int8, m)
			q := id
			for i := range a {
				a[i] = int8(q%3) - 1
				q /= 3
			}
			check(t, a, m, 1)
		}
	}
	// Every two-row pair and every adjacent pair of three-digit rows.
	for _, k := range []int{2, 3} {
		c := 9
		if k == 3 {
			c = 27
		}
		for j := range c * c {
			a := make([]int8, 2*k)
			q := j
			for i := range a {
				a[i] = int8(q%3) - 1
				q /= 3
			}
			check(t, a, 2, k)
		}
	}
	for _, m := range []int{1, 3, 5, 7, 8, 9, 11, 13, 14, 15, 16, 17, 509, 4095, 4096} {
		for k := 1; k <= 3; k++ {
			a := make([]int8, m*k)
			v := uint32(750)
			for i := range a {
				v = v*1664525 + 1013904223
				a[i] = int8(v%3) - 1
			}
			check(t, a, m, k)
		}
	}
}
func TestGuard(t *testing.T) {
	if _, e := Pack(nil, 0, 1); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := Pack([]int8{1, 0, -128}, 1, 3); e != ErrShape {
		t.Fatal(e)
	}
	p, e := Pack([]int8{-1, 1, 0}, 3, 1)
	if e != nil {
		t.Fatal(e)
	}
	w := make([]uint32, p.WorkLen4())
	b := []int8{-128, -127, 0, 1}
	dst := make([]int32, 12)
	if testing.AllocsPerRun(50, func() {
		if p.Mul4(dst, b, w) != nil {
			panic("rejected")
		}
	}) != 0 {
		t.Fatal("allocated")
	}
}
