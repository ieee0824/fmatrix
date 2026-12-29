//go:build darwin || linux

package tritvector

import (
	"golang.org/x/sys/unix"
	"testing"
	"unsafe"
)

func TestAdd2GuardPages(t *testing.T) {
	size := unix.Getpagesize()
	pbuf, err := unix.Mmap(-1, 0, 2*size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANON)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Munmap(pbuf)
	if err = unix.Mprotect(pbuf[size:], unix.PROT_NONE); err != nil {
		t.Fatal(err)
	}
	for m := 1; m <= 33; m++ {
		d := unsafe.Slice((*int32)(unsafe.Pointer(&pbuf[size-8*m])), m*2)
		for i := range d {
			d[i] = int32(i + 1)
		}
		a := make([]int8, 128*m)
		b := make([]int8, 256)
		for i := range a {
			a[i] = -1
		}
		for i := range b {
			b[i] = -128
		}
		p, err := Pack(a, m, 2048)
		if err != nil {
			t.Fatal(err)
		}
		if err = p.Add2(d, b); err != nil {
			t.Fatal(err)
		}
		for i, v := range d {
			if v != int32(16384+i+1) {
				t.Fatal(m, i, v)
			}
		}
	}
}
