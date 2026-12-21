package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	fm "fmatrix"
	"fmt"
	"math"
	"strconv"
	"testing"
)

func TestInput(t *testing.T) {
	buf := []byte{0, 0, 0, 128, 0, 0, 128, 63}
	values, sha, err := read(bytes.NewReader(buf), 2)
	if err != nil || math.Float32bits(values[0]) != 1<<31 || values[1] != 1 || sha != fmt.Sprintf("%x", sha256.Sum256(buf)) {
		t.Fatal(values, sha, err)
	}
	for _, bad := range [][]byte{buf[:7], append([]byte{0}, buf...), {1, 0, 0, 0, 0, 0, 0, 0}, {0, 0, 128, 127, 0, 0, 0, 0}} {
		if _, _, err := read(bytes.NewReader(bad), 2); err == nil {
			t.Fatal("bad FP32 input")
		}
	}
}

func TestCost(t *testing.T) {
	const m, k, n = 256, 65, 8192
	a := make([]float32, m*k)
	for i := range a {
		a[i] = 4
	}
	a[12*k+17]++
	d := fm.Patch(a, m, k, 64)
	basis, refs, corr := d.ProductsPerColumn()
	if basis != 65 || refs != 512 || corr != 1 {
		t.Fatalf("unexpected work %d %d %d", basis, refs, corr)
	}
	got, err := cost(a, m, k, n, 64)
	buf, count, ok := d.AppendPiPatch16(nil, make([]float32, k*7), 7, true)
	if err != nil || !ok || got[8] != strconv.Itoa(count) || binary.LittleEndian.Uint32(buf[4:]) != 1 ||
		got[13] != strconv.Itoa(n*(65+512+1)) {
		t.Fatal("inconsistent wire", got, err)
	}
	tiny := fm.Patch(a[:4], 1, 4, 4)
	if b, r, c := tiny.ProductsPerColumn(); b != 4 || r != 0 || c != 0 {
		t.Fatal("dense fallback")
	}
	if b, r, c := fm.Scaled(a[:8*k], 8, k, k).ProductsPerColumn(); b != k || r != 8 || c != 0 {
		t.Fatal("non-patch compression")
	}
}
