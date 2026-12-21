package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadMatrixTail(t *testing.T) {
	const size = (1 << 15) + 7
	tmp := filepath.Join(t.TempDir(), "input.f32")
	b := make([]byte, 4*size)
	le.PutUint32(b[4:], 0x80000000)
	le.PutUint32(b[len(b)-4:], math.Float32bits(-3.5))
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		t.Fatal(err)
	}
	a, err := readMatrix(tmp, size)
	if err != nil || a[size-1] != -3.5 || math.Float32bits(a[1]) != 0x80000000 {
		t.Fatal(err)
	}
	if _, err = readMatrix(tmp, size-1); err == nil {
		t.Fatal("wrong length")
	}
	for _, bits := range []uint32{0x7f800000, 0xffc00000, 0x00000001} {
		le.PutUint32(b[len(b)-4:], bits)
		if err = os.WriteFile(tmp, b, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = readMatrix(tmp, size); err == nil || !strings.Contains(err.Error(), "[32774]") {
			t.Fatal(err)
		}
	}
}
func TestStreamBoundaries(t *testing.T) {
	old := *stream
	defer func() { *stream = old }()
	*stream = false
	if usesStream(0x7ffff8, 1, 1, 1) || !usesStream(0x7ffff9, 1, 1, 1) || !usesStream(24, 1024, 2000, 1024) || !usesStream(24, 2048, 1, 1024) {
		t.Fatal("incorrect stream selection")
	}
	*stream = true
	if !usesStream(32, 1, 1, 1) {
		t.Fatal("explicit streaming ignored")
	}
}
