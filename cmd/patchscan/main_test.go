package main

import (
	"encoding/binary"
	"fmatrix/internal/fixture"
	"math"
	"math/rand/v2"
	"os"
	"testing"
)

func TestScan(t *testing.T) {
	const m, k = 131, 1088
	a, _ := fixture.Diagonal(m, k, 1, rand.New(rand.NewPCG(2031, 33)))
	buf := make([]byte, 4*m*k)
	for i, x := range a {
		binary.LittleEndian.PutUint32(buf[4*i:], math.Float32bits(x))
	}
	f, err := os.CreateTemp(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err = f.Write(buf); err != nil {
		t.Fatal(err)
	}
	for _, bits := range []int{0, 8, 16} {
		r, e := scan(f, m, k, 64, bits)
		if e != nil || r.ReferenceBits != max(8, bits) || r.Reads != m*17 || r.BytesRead != m*k*4 ||
			r.Staged != 4*(m+1)*64 || r.Restored != r.Digest || len(r.Payload) != 64 || r.Layout.Corrections != m {
			t.Fatal(e, r)
		}
	}
	if _, err = scan(f, m-1, k, 64, 0); err == nil {
		t.Fatal("bad size")
	}
}
