package tritspan

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"testing"
)

func wideExpected(a, b []int8, m, k, n int) []int32 {
	d := make([]int32, m*n)
	for i := range m {
		for t := range k {
			x := int32(a[i*k+t])
			for c := range n {
				d[i*n+c] += x * int32(b[t*n+c])
			}
		}
	}
	return d
}

func TestWideRows(t *testing.T) {
	var counts []int
	for m := 1; m <= 33; m++ {
		counts = append(counts, m)
	}
	counts = append(counts, 39, 40, 41, 63, 64, 65, 79, 80, 81, 509)
	for _, m := range counts {
		k := 128 * (1 + m%3)
		src := make([]int8, m*k+3)
		a := src[3:]
		seed := uint32(71399 + m)
		next := func() uint32 { seed = 1664525*seed + 1013904223; return seed >> 8 }
		for i := range a {
			a[i] = int8(next()%3) - 1
		}
		p, e := Pack(a, m, k)
		if e != nil || p.Bytes() != m*k/4 || p.BackingBytes() != p.Bytes() {
			t.Fatal(m, k, e)
		}
		packed := slices.Clone(p.data)
		for _, n := range []int{6, 8, 4, 6} {
			if p.WorkLen(n) != k*n {
				t.Fatal("work", n)
			}
			right := make([]int8, k*n+5)
			b := right[5:]
			for j := range b {
				b[j] = int8(next())
			}
			b[0], b[len(b)-1] = -128, 127
			want := wideExpected(a, b, m, k, n)
			old := slices.Clone(right)
			out := make([]int32, m*n+2)
			space := make([]int8, k*n+6)
			for j := range out {
				out[j] = -717
			}
			for j := range space {
				space[j] = 115
			}
			dst := out[1 : len(out)-1]
			work := space[3:]
			if err := p.MulWide(dst, b, work, n); err != nil {
				t.Fatal(m, k, n, err)
			}
			for j, v := range want {
				if dst[j] != v {
					t.Fatalf("m=%d k=%d n=%d at=%d got %d want %d", m, k, n, j, dst[j], v)
				}
			}
			if out[0] != -717 || out[len(out)-1] != -717 || space[2] != 115 || space[3+n*k] != 115 ||
				!slices.Equal(old, right) || !slices.Equal(packed, p.data) {
				t.Fatal("guard or input mutation", m, n)
			}
			for i, v := range b {
				row, col := i/n, i%n
				if work[(row&^7)*n+col*8+row%8] != v {
					t.Fatal("right packing", m, n, i)
				}
			}
			if n != 4 {
				test := make([]int32, len(dst))
				wideGo(test, p.data, work, m, k, n)
				if !slices.Equal(test, dst) {
					t.Fatal("Go mismatch", m, k, n)
				}
			}
			if got := testing.AllocsPerRun(2, func() {
				if p.MulWide(dst, b, work, n) != nil {
					panic("unexpected shape")
				}
			}); got != 0 || !slices.Equal(dst, want) {
				t.Fatal("reuse", m, k, n, got)
			}
		}
	}
}

func TestWideInvalid(t *testing.T) {
	p, e := Pack(make([]int8, 128), 1, 128)
	if e != nil {
		t.Fatal(e)
	}
	for _, n := range []int{-1, 0, 1, 2, 3, 5, 7, 9, 10} {
		if p.WorkLen(n) != 0 || p.MulWide(nil, nil, nil, n) != ErrShape {
			t.Fatal(n)
		}
	}
	q, _ := Pack(make([]int8, 64), 1, 64)
	for _, n := range []int{6, 8} {
		if q.WorkLen(n) != 0 || q.MulWide(nil, nil, nil, n) != ErrShape {
			t.Fatal("short k", n)
		}
	}
	for _, n := range []int{4, 6, 8} {
		y := make([]int32, n)
		b, w := make([]int8, 128*n), make([]int8, 128*n)
		if p.MulWide(y[:n-1], b, w, n) != ErrShape || p.MulWide(y, b[:len(b)-1], w, n) != ErrShape ||
			p.MulWide(y, b, w[:len(w)-1], n) != ErrShape || (*Plan)(nil).MulWide(nil, nil, nil, n) != ErrShape ||
			(&Plan{}).MulWide(nil, nil, nil, n) != ErrShape {
			t.Fatal(n)
		}
	}
}

// The last prefix exceeds int32 for k=262144. MLS in 32-bit lanes
// still recovers the exact answer; test both full and residual rows.
func TestWideWrapped(t *testing.T) {
	for _, k := range []int{65408, 262144} {
		const m = 27
		a := make([]int8, m*k)
		for i := range a {
			a[i] = -1
		}
		p, e := Pack(a, m, k)
		if e != nil {
			t.Fatal(e)
		}
		for _, n := range []int{6, 8} {
			b := make([]int8, k*n)
			for i := range b {
				b[i] = [8]int8{-128, 127, 126, -127, 1, 0, -1, 99}[i%n]
			}
			dst := make([]int32, m*n)
			if err := p.MulWide(dst, b, make([]int8, p.WorkLen(n)), n); err != nil {
				t.Fatal(k, n, err)
			}
			for j, x := range dst {
				if int(x) != -k*int(b[j%n]) {
					t.Fatalf("k=%d n=%d j=%d got %d", k, n, j, x)
				}
			}
		}
	}
}

func TestWideDigest(t *testing.T) {
	h := sha256.New()
	for _, m := range []int{1, 2, 7, 8, 9, 10, 15, 16, 17, 23, 31, 32, 33, 79, 80, 81, 509} {
		k := 128 * (1 + m%3)
		a := make([]int8, m*k)
		for i := range a {
			a[i] = int8((97*i+19*(i/11)+21*(i%31))%251%3) - 1
		}
		p, e := Pack(a, m, k)
		if e != nil {
			t.Fatal(e)
		}
		for _, n := range []int{4, 6, 8} {
			b := make([]int8, k*n)
			for i := range b {
				b[i] = int8(115*i + 29*(i%13) - 128)
			}
			w := make([]int8, k*n)
			y := make([]int32, m*n)
			if err := p.MulWide(y, b, w, n); err != nil {
				t.Fatal(m, n, err)
			}
			for _, src := range [][]int8{p.data, w} {
				buf := make([]byte, len(src))
				for i, x := range src {
					buf[i] = byte(x)
				}
				h.Write(buf)
			}
			for _, x := range y {
				h.Write(binary.LittleEndian.AppendUint32(nil, uint32(x)))
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "5ee90f8b24311f0f99d7385f0c3bebe66e67db9b34bf70631a18a426fbf24046" {
		t.Fatalf("left, right or output digest: %s", got)
	}
}
