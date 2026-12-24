//go:build !purego

package blockdot

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

func TestDotCSRIndexAndTail(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no ASIMDDP")
	}
	const k, m = 65536, 18
	a := make([]int8, m*k)
	b := make([]int8, k*4+1)[1:]
	for i := range b {
		b[i] = int8(i*75 + 11*(i>>8) + 7)
	}
	for i := range m {
		for j := range i {
			a[(i+1)*k-1-j*2049] = int8(j*79 - 128)
		}
	}
	p, err := PackCSR(a, m, k)
	if err != nil {
		t.Fatal(err)
	}
	dst := make([]int32, m*4+1)[1:]
	want := oracle4(a, b, m, k)
	if !streamRaw(dst, b, p.items, p.ends, false) || !slices.Equal(want, dst) {
		t.Fatal(dst, want)
	}
}

// Every one of the 4096 byte offsets, both signs and all four
// remainders of the sparse loop. Use no dense data or extension words.
func TestDotExceptionPositions(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no ASIMDDP")
	}
	const m, k = sliceSlots, 2 * sliceSlots
	b := make([]int8, 4*k+3)[3:]
	for j := range b {
		b[j] = int8(93*j + 35*(j>>8) + 1)
	}
	a := &Slice4{m: m, k: k, slots: m, stride: m, desc: make([]uint32, m)}
	want := make([]int32, 4*m)
	for i := range m {
		a.desc[i] = uint32(1 + i%9)
		for j := range int(a.desc[i]) {
			u := (i + 17*j) % m
			x, y := int8(i+128), int8(7*j+127)
			a.sparse = append(a.sparse, uint32(u)<<20|uint32(uint8(x))|uint32(uint8(y))<<8)
			start := 4*(u/2) + (u & 1)
			for c := range 4 {
				want[4*i+c] += int32(x)*int32(b[4*start+c]) + int32(y)*int32(b[4*start+8+c])
			}
		}
	}
	if a.WorkLen4() != k {
		t.Fatal("compact table required")
	}
	dst := make([]int32, 4*m+1)[1:]
	w := make([]uint32, k+1)[1:]
	if a.Right4(b, w) != nil || !a.stream(dst, w, nil) || !slices.Equal(dst, want) {
		t.Fatal("wrong sparse placement")
	}
}

func TestDotFullSegmentsAndTail(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no ASIMDDP")
	}
	const m, k = 6, 131071
	a := make([]int8, m*k)
	b := make([]int8, 4*k+7)[7:]
	for j := range k {
		a[j] = -128
		if j%32 < 16 {
			a[k+j] = 127
		}
		if j%8192 < 31 || j%8192 > 8171 || j%8192 == 49 {
			a[2*k+j] = int8(j*7 + 1)
		}
		if (j/8192)%3 == 1 && j%4 == 3 {
			a[3*k+j] = -3
		}
		if j%8192 == 8191 || j == k-1 {
			a[4*k+j] = 84
		}
		for c := range 4 {
			b[4*j+c] = int8(33*j + 37*c + 55*(j/8192))
		}
		b[4*j] = -128
	}
	want := oracle4(a, b, m, k)
	for _, space := range []bool{false, true} {
		p, err := PackChain4(a, m, k, false, space)
		if err != nil || p.WorkLen4() != k+1 || p.ExtraRanges() < 4000 || p.MixedSegments() == 0 {
			t.Fatal("unexpected stream", err)
		}
		buf := make([]uint32, p.WorkLen4()+2)
		dst := make([]int32, 4*m+2)
		buf[0], buf[len(buf)-1] = 31, 47
		dst[0], dst[len(dst)-1] = -91, 45
		w, out := buf[1:len(buf)-1], dst[1:len(dst)-1]
		if p.Right4(b, w) != nil || !p.stream(out, w, p.outside) || !slices.Equal(out, want) ||
			dst[0] != -91 || dst[len(dst)-1] != 45 || buf[0] != 31 || buf[len(buf)-1] != 47 {
			t.Fatal(space, out, want)
		}
	}
}
