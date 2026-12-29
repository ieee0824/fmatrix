//go:build arm64 && !purego && (darwin || linux)

package tritdense

import (
	"golang.org/x/sys/unix"
	"slices"
	"testing"
	"unsafe"
)

func rowsPage[T int8 | int32](t *testing.T, n int, end bool) []T {
	t.Helper()
	size := unix.Getpagesize()
	mem, err := unix.Mmap(-1, 0, 3*size, unix.PROT_NONE, unix.MAP_PRIVATE|unix.MAP_ANON)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() {
		if err := unix.Munmap(mem); err != nil {
			t.Error(err)
		}
	})
	page := mem[size : 2*size : 2*size]
	if err = unix.Mprotect(page, unix.PROT_READ|unix.PROT_WRITE); err != nil {
		t.Skip(err)
	}
	start := 0
	var item T
	if end {
		start = size - n*int(unsafe.Sizeof(item))
	}
	return unsafe.Slice((*T)(unsafe.Pointer(&page[start])), n)
}

func TestRowsBounds(t *testing.T) {
	for _, m := range []int{4, 5, 6, 7, 8, 9, 11} {
		for _, k := range []int{32, 33, 63, 64, 128} {
			for _, n := range []int{1, 2} {
				for _, end := range []bool{false, true} {
					a := rowsPage[int8](t, m*k, end)
					b := rowsPage[int8](t, k*n, end)
					c := rowsPage[int32](t, m*n, end)
					for i := range a {
						a[i] = int8(i * 13)
					}
					for i := range b {
						b[i] = int8(7 - i*23)
					}
					if err := MulRows(c, a, b, m, k, n); err != nil || !slices.Equal(c, direct(a, b, m, k, n)) {
						t.Fatal(m, k, n, end, err)
					}
				}
			}
		}
	}
}
