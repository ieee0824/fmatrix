//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

func mmPage(t *testing.T) []byte {
	t.Helper()
	n := unix.Getpagesize()
	region, err := unix.Mmap(-1, 0, 3*n, unix.PROT_NONE, unix.MAP_PRIVATE|unix.MAP_ANON)
	if err != nil {
		t.Skipf("mmap: %v", err)
	}
	t.Cleanup(func() {
		if err := unix.Munmap(region); err != nil {
			t.Errorf("munmap: %v", err)
		}
	})
	buf := region[n : 2*n : 2*n]
	if err := unix.Mprotect(buf, unix.PROT_READ|unix.PROT_WRITE); err != nil {
		t.Skipf("mprotect: %v", err)
	}
	return buf
}

func mmEdge[T int8 | int32 | uint16 | uint64](page []byte, length int, last bool) []T {
	var value T
	i := 0
	if last {
		i = len(page) - length*int(unsafe.Sizeof(value))
	}
	return unsafe.Slice((*T)(unsafe.Pointer(&page[i])), length)
}

func TestMMGuard(t *testing.T) {
	codes, right, work, out := mmPage(t), mmPage(t), mmPage(t), mmPage(t)
	for _, last := range []bool{false, true} {
		for _, n := range []int{2, 4} {
			for _, m := range []int{10, 20, 30, 40} {
				const k = 256
				checkMM(t, mmEdge[int32](out, m*n, last),
					mmEdge[int8](codes, m/5*k, last), mmEdge[int8](right, k*n, last),
					mmEdge[int8](work, k*n, last), m, k, n)
			}
		}
	}
}
