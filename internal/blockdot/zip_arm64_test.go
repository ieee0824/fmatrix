//go:build chainbench && !purego

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

func TestZipTable(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no SDOT")
	}
	for k := 1; k <= 67; k++ {
		for offset := range 16 {
			b := make([]int8, k*4+offset)[offset:]
			for i := range b {
				b[i] = int8(67*i + 13*offset - 117)
			}
			width := (k + 15) &^ 15
			w := make([]uint32, width+2)
			for i := range w {
				w[i] = 0x55555555
			}
			zipRight4(b, w[1:width+1])
			if w[0] != 0x55555555 || w[width+1] != 0x55555555 {
				t.Fatal("table guard")
			}
			for j := range width {
				for c := range 4 {
					var want int8
					if j < k {
						want = b[4*j+c]
					}
					addr := 16*(j/4) + 8*(j%2) + 2*c + (j%4)/2
					if got := int8(w[1+addr/4] >> (8 * (addr % 4))); got != want {
						t.Fatalf("k=%d j=%d c=%d got %d want %d", k, j, c, got, want)
					}
				}
			}
		}
	}
}

func TestZipPlaneTail(t *testing.T) {
	for n := 0; n <= 4096; n++ {
		p := &Patch4{Slice4: Slice4{desc: []uint32{uint32(n)}, sparse: make([]uint32, n)}}
		for i := range n {
			p.sparse[i] = uint32(i)<<20 | uint32(uint16(i*517+128))
		}
		planeGroups(p)
		for i := range n {
			u, v := p.sparse[i]>>20, uint16(p.sparse[i])
			if i < n-n%4 {
				j := (i &^ 3) + (i%4)/2
				u = uint32(uint16(p.sparse[j+2] >> (16 * (i % 2))))
				v = uint16(p.sparse[j] >> (16 * (i % 2)))
			}
			if u != uint32(i) || v != uint16(i*517+128) {
				t.Fatalf("n=%d i=%d got u=%d value=%d", n, i, u, v)
			}
		}
	}
}

func TestZipProducts(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no SDOT")
	}
	const m = 27
	rng := rand.New(rand.NewPCG(9247, 725))
	for _, k := range []int{1, 2, 3, 4, 5, 14, 15, 16, 17, 19, 64, 94, 511, 8191, 8192, 8193, 16387, 65535, 65536, 65537, 131071} {
		a := make([]int8, m*k+1)[1:]
		b := make([]int8, 4*k+3)[3:]
		for j := range b {
			b[j] = int8(rng.Uint32())
			if j%4 == 0 {
				b[j] = -128
			}
		}
		for i := range m {
			for j := range k {
				if i < 18 {
					if (k-1-j)%29 == 0 && (k-1-j)/29 < i {
						a[i*k+j] = int8(91*j+67*i) | 1
					}
				} else if i == 18 {
					a[i*k+j] = -128
				} else if j%512 < 45 || rng.IntN(23) < i-19 {
					a[i*k+j] = int8(rng.Uint32()) | 1
				}
			}
		}
		want := oracle4(a, b, m, k)
		std, err := PackChain4(a, m, k, false, false)
		if err != nil {
			t.Fatal(err)
		}
		x, err := PackCSR3(a, m, k)
		if err != nil || x.Bytes() != 3*scalarNonzero(a)+4*m*((k+65535)/65536) {
			t.Fatal("CSR3 bytes", err)
		}
		check := func(name string, n int, mul func([]int32, []uint32) error) {
			buf := make([]uint32, n+2)
			buf[0], buf[n+1] = 900, 901
			y := make([]int32, m*4+2)
			for i := range y {
				y[i] = -9
			}
			run := func() {
				if err := mul(y[1:len(y)-1], buf[1:n+1]); err != nil {
					t.Fatal(name, err)
				}
			}
			run()
			for i, v := range want {
				if y[i+1] != v {
					t.Fatalf("k=%d %s element %d got %d want %d", k, name, i, y[i+1], v)
				}
			}
			if y[0] != -9 || y[len(y)-1] != -9 || buf[0] != 900 || buf[n+1] != 901 {
				t.Fatal(name, "sentinel")
			}
			if testing.AllocsPerRun(2, run) != 0 {
				t.Fatal(name, "allocation")
			}
		}
		check("csr3", 0, func(y []int32, _ []uint32) error { return x.Mul4(y, b) })
		for i, mode := range []string{"vote-one", "vote-16", "vote-4"} {
			z, err := PackZip4(a, m, k, mode)
			expected := []int{1, (k + 15) / 16, (k + 3) / 4}[i]
			if err != nil || z.WorkLen4() != std.WorkLen4() || len(z.order.codes) != expected ||
				z.Bytes() > std.Bytes()+expected || z.p.DensePairs() != std.DensePairs() ||
				z.p.ExtraRanges() != std.ExtraRanges() || z.p.MixedSegments() != std.MixedSegments() {
				t.Fatal("choices", mode, k, err)
			}
			check(mode, z.WorkLen4(), func(y []int32, w []uint32) error { return z.Mul4(y, b, w) })
		}
		for _, mode := range []string{"zip-words", "zip-four", "zip-eight", "zip-words8"} {
			z, err := PackZip4(a, m, k, mode)
			if err != nil || z.Bytes() != std.Bytes() || z.WorkLen4() != std.WorkLen4() ||
				!slices.Equal(z.p.desc, std.desc) || !slices.Equal(z.p.outside, std.outside) ||
				!slices.Equal(z.p.dense, std.dense) || (mode == "zip-words" || mode == "zip-words8") && !slices.Equal(z.p.sparse, std.sparse) {
				t.Fatal(mode, k, err)
			}
			check(mode, z.WorkLen4(), func(y []int32, w []uint32) error { return z.Mul4(y, b, w) })
			if z.Mul4(want, b[1:], nil) != ErrShape || z.Mul4(want, b, make([]uint32, z.WorkLen4()-1)) != ErrShape {
				t.Fatal("shape")
			}
		}
	}
}

func TestZipEmptyAndInvalid(t *testing.T) {
	for _, mode := range []string{"zip-four", "zip-words", "zip-eight", "other"} {
		if _, err := PackZip4(nil, 0, 7, mode); err != ErrShape {
			t.Fatal(mode)
		}
	}
	if _, err := PackCSR3(nil, 1, 1); err != ErrShape {
		t.Fatal("shape")
	}
	a, b := make([]int8, 15), make([]int8, 20)
	z, err := PackZip4(a, 3, 5, "zip-four")
	if !cpu.ARM64.HasASIMDDP {
		if err != ErrShape {
			t.Fatal("accepted unsupported feature")
		}
		return
	}
	if err != nil || z.WorkLen4() != 0 {
		t.Fatal(err)
	}
	x, err := PackCSR3(a, 3, 5)
	if err != nil {
		t.Fatal(err)
	}
	y := make([]int32, 12)
	y[3] = 1
	if x.Mul4(y, b) != nil || y[3] != 0 {
		t.Fatal("CSR3 zero")
	}
	y[3] = 1
	if z.Mul4(y, b, nil) != nil || y[3] != 0 {
		t.Fatal("zip zero")
	}
	if _, err := PackZip4(a, 3, 5, "other"); err != ErrShape {
		t.Fatal("unknown layout")
	}
}
