//go:build darwin || linux

package tritspan

import (
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Flush slices against an inaccessible page. A sentinel cannot detect
// speculative widening that loads unused bytes across the end of a slice.
func guardedPage(t *testing.T) []byte {
	t.Helper()
	n := unix.Getpagesize()
	mem, err := unix.Mmap(-1, 0, 3*n, unix.PROT_NONE, unix.MAP_PRIVATE|unix.MAP_ANON)
	if err != nil {
		t.Skipf("mmap: %v", err)
	}
	t.Cleanup(func() {
		if err := unix.Munmap(mem); err != nil {
			t.Errorf("munmap: %v", err)
		}
	})
	mid := mem[n : 2*n : 2*n]
	if err := unix.Mprotect(mid, unix.PROT_READ|unix.PROT_WRITE); err != nil {
		t.Skipf("mprotect: %v", err)
	}
	return mid
}

func onEdge[T int8 | int32](buf []byte, n int, end bool) []T {
	var x T
	start := 0
	if end {
		start = len(buf) - n*int(unsafe.Sizeof(x))
	}
	return unsafe.Slice((*T)(unsafe.Pointer(&buf[start])), n)
}

func TestGuardPages(t *testing.T) {
	src, right, codes := guardedPage(t), guardedPage(t), guardedPage(t)
	out, workspace := guardedPage(t), guardedPage(t)
	for _, end := range []bool{true, false} {
		for m := 1; m <= 33; m++ {
			const k = 64
			a := onEdge[int8](src, m*k, end)
			b := onEdge[int8](right, 4*k, end)
			p := &Plan{m: m, k: k, data: onEdge[int8](codes, m*k/4, end)}
			d := onEdge[int32](out, 4*m, end)
			w := onEdge[int8](workspace, 4*k, end)
			for i := range a {
				a[i] = int8(i%3) - 1
			}
			for i := range b {
				b[i] = int8(i - 128)
			}
			if !pack(p.data, a, m, k) {
				t.Fatal("guard-page pack")
			}
			want := make([]int32, 4*m)
			mulGo(want, p.data, b, make([]int8, 4*k), m, k)
			for _, run := range []func([]int32, []int8, []int8) error{p.Mul4, p.Mul4Pair} {
				clear(d)
				if err := run(d, b, w); err != nil || !slices.Equal(d, want) {
					t.Fatalf("m=%d end=%v: %v", m, end, err)
				}
			}
		}
	}
}
