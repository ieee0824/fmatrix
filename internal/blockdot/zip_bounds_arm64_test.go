//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"fmt"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/cpu"
	"golang.org/x/sys/unix"
)

// Finish a payload exactly at an inaccessible page. Unlike a canary
// this also detects reads past the end by an assembly load.
func zipBounded[T int8 | uint8 | uint16 | uint32 | int32](t *testing.T, data []T) []T {
	t.Helper()
	if len(data) == 0 {
		return nil
	}
	n := len(data) * int(unsafe.Sizeof(data[0]))
	page := unix.Getpagesize()
	end := (n + page - 1) / page * page
	raw, err := unix.Mmap(-1, 0, end+page, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_ANON|unix.MAP_PRIVATE)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := unix.Munmap(raw); err != nil {
			t.Error(err)
		}
	})
	if err := unix.Mprotect(raw[end:], unix.PROT_NONE); err != nil {
		t.Fatal(err)
	}
	out := unsafe.Slice((*T)(unsafe.Pointer(&raw[end-n])), len(data))
	copy(out, data)
	return out
}

func TestZipReadBounds(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no SDOT")
	}
	for n := 0; n < 18; n++ {
		for _, k := range []int{507, 8192, 65537} {
			t.Run(fmt.Sprintf("n%d-k%d", n, k), func(t *testing.T) {
				const m = 2
				a := make([]int8, m*k)
				for j := range 96 {
					a[j] = -128
				}
				for j := range n {
					a[m*k-1-23*j] = int8(113*j+29) | 1
				}
				b := zipBounded(t, make([]int8, 4*k))
				for j := range b {
					b[j] = int8(53*j + 11)
				}
				want := oracle4(a, b, m, k)
				dst := zipBounded(t, make([]int32, 4*m))
				for _, mode := range []string{"zip-words", "zip-four", "zip-eight", "zip-words8", "vote-one", "vote-16", "vote-4"} {
					q, err := PackZip4(a, m, k, mode)
					if err != nil {
						t.Fatal(err)
					}
					q.p.desc = zipBounded(t, q.p.desc)
					q.p.sparse = zipBounded(t, q.p.sparse)
					q.p.dense = zipBounded(t, q.p.dense)
					q.p.outside = zipBounded(t, q.p.outside)
					q.order.codes = zipBounded(t, q.order.codes)
					w := zipBounded(t, make([]uint32, q.WorkLen4()))
					for i, v := range want {
						dst[i] = ^v
					}
					if q.Mul4(dst, b, w) != nil || !slices.Equal(dst, want) {
						t.Fatal(mode)
					}
				}
				p, err := PackCSR3(a, m, k)
				if err != nil {
					t.Fatal(err)
				}
				p.col = zipBounded(t, p.col)
				p.val = zipBounded(t, p.val)
				p.ends = zipBounded(t, p.ends)
				for i, v := range want {
					dst[i] = ^v
				}
				if p.Mul4(dst, b) != nil || !slices.Equal(dst, want) {
					t.Fatal("CSR3")
				}
			})
		}
	}
}
