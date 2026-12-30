//go:build !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestNineRemapRecipes(t *testing.T) {
	// Every table has 255 originals and one extra using either its
	// first entry or its original all-zero entry (old ID 254).
	const m = 512
	var s relayBuild
	s.drop = 9
	a, b := make([]int8, 128*m), make([]int8, 128*4)
	for j := range b {
		b[j] = int8(j*71 + 128)
	}
	s.groups[9].code = make([]byte, m)
	s.groups[9].terms = []peelMask{{}, {2: 256}}
	for j := range 9 {
		g := &s.groups[j]
		g.terms = make([]peelMask, 255)
		g.code = make([]byte, m)
		id := byte((j & 1) * 254)
		s.links[j].extra = []uint16{256 + uint16(id)}
		for i := range 255 {
			g.terms[i][j/4] = uint32((i+1)%255) << (8 * (j % 4))
		}
		for i := range m {
			x := byte(i % 255)
			g.code[i] = x
			if i == j {
				g.code[i], x = 255, id
				a[i*128+72] = 1
			}
			for z := range 8 {
				a[i*128+j*8+z] = int8(((int(x) + 1) % 255) >> z & 1)
			}
		}
	}
	src, err := s.emit(10, m, 128)
	if err != nil {
		t.Fatal(err)
	}
	p, err := nineConvert(src, NineZero)
	if err != nil {
		t.Fatal(err)
	}
	for h := 1; h < 8; h += 2 {
		if p.relay.data[relayHeader+h*relayMeta+2] != 0 {
			t.Fatal("unnecessary shift", h)
		}
	}
	dst := make([]int32, 4*m)
	if p.Mul4(dst, b, make([]uint32, p.WorkLen4())) != nil || !slices.Equal(dst, relayDirect(a, b, m, 128)) {
		t.Fatal("recipe permutation")
	}
}
