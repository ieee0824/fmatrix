//go:build (darwin || linux) && !purego

package tritright

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

func rightPage(t *testing.T) []int8 {
	t.Helper()
	size := unix.Getpagesize()
	all, e := unix.Mmap(-1, 0, 3*size, unix.PROT_NONE, unix.MAP_ANON|unix.MAP_PRIVATE)
	if e != nil {
		t.Skipf("mmap: %v", e)
	}
	t.Cleanup(func() {
		if e := unix.Munmap(all); e != nil {
			t.Error(e)
		}
	})
	buf := all[size : 2*size : 2*size]
	if e := unix.Mprotect(buf, unix.PROT_READ|unix.PROT_WRITE); e != nil {
		t.Skipf("mprotect: %v", e)
	}
	return unsafe.Slice((*int8)(unsafe.Pointer(&buf[0])), len(buf))
}

func TestRightGuard(t *testing.T) {
	src, dst := rightPage(t), rightPage(t)
	for _, n := range []int{4, 6, 8} {
		for _, k := range []int{128, 384} {
			s := k * n
			for _, ends := range []int{0, 1, 2, 3} {
				i, j := 0, 0
				if ends&1 != 0 {
					i = len(src) - s
				}
				if ends&2 != 0 {
					j = len(dst) - s
				}
				verifyRight(t, dst[j:j+s:j+s], src[i:i+s:i+s], k, n)
			}
		}
	}
}
