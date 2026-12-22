package main

import (
	"fmatrix/internal/wm"
	"math"
	"slices"
	"testing"
)

func TestWMFullReply(t *testing.T) {
	seq := []uint32{0, 7, 4351}
	r := make([]byte, 16+4*(wm.Vocab+1)*len(seq))
	le.PutUint32(r[4:], 1)
	le.PutUint32(r[12:], 33)
	for i, j := range seq {
		le.PutUint32(r[16+4*(i*wm.Vocab+int(j)):], math.Float32bits(1))
		le.PutUint32(r[16+4*(len(seq)*wm.Vocab+i):], j)
	}
	var sum uint32
	for i := 4; i < len(r)/4; i++ {
		sum = sum*31 + word(r, i)
	}
	le.PutUint32(r[8:], sum)
	v, got, err := wmReply(r, 3)
	if err != nil || !slices.Equal(got, seq) || len(v) != 3*wm.Vocab*4 {
		t.Fatal(got, err)
	}
	for _, pos := range []int{4, 8, 12, 16, len(r) - 4} {
		z := slices.Clone(r)
		if pos == 12 {
			le.PutUint32(z[pos:], 32)
		} else {
			le.PutUint32(z[pos:], 0x7f800000)
		}
		if _, _, err := wmReply(z, 3); err == nil {
			t.Fatalf("accepted corruption at %d", pos)
		}
	}
	if _, _, err := wmReply(r[:8], 1); err == nil {
		t.Fatal("short reply")
	}
	if wmRecipe("w8-dual/original") != "w8" || wmRecipe("scalar/trim") != "fp32" {
		t.Fatal("recipe")
	}
}

func TestPhaseReply(t *testing.T) {
	saved := *wmPhases
	defer func() { *wmPhases = saved }()
	*wmPhases = true
	if s, e := wmPhaseValues(nil, true); e != nil || s != ",,,,,,,,,,,,," {
		t.Fatal("warm phases", s, e)
	}
	r := make([]byte, 4*23)
	le.PutUint32(r, 42)
	le.PutUint32(r[4*10:], 23)
	le.PutUint32(r[4*22:], 19)
	if s, e := wmPhaseValues(r, false); e != nil || s != ",23,0,0,0,0,0,0,0,0,0,0,0,19" {
		t.Fatal(s, e)
	}
	if _, e := wmPhaseValues(r[:40], false); e == nil {
		t.Fatal("short timing report")
	}
	le.PutUint32(r[4*20:], 1)
	if _, e := wmPhaseValues(r, false); e == nil {
		t.Fatal("inconsistent timing report")
	}
}
