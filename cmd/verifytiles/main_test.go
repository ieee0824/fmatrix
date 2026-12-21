package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"slices"
	"testing"
)

func data(values ...float32) []byte {
	var b bytes.Buffer
	if err := binary.Write(&b, binary.LittleEndian, values); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func TestIndependentHashes(t *testing.T) {
	a := data(3, -2, 4, 2, 1, 0, -4, 6, -5)
	b := data(-1, 2, 6, 4, 5, -2, 0, 4, 3)
	c := data(-11, 12, 34, 2, 9, 10, 28, 2, -51)
	digest := func(buf []byte) string { return fmt.Sprintf("%x", sha256.Sum256(buf)) }
	sum := func(values ...float32) string {
		var h uint32
		for _, v := range values {
			h = h*16777619 ^ math.Float32bits(v)
		}
		return fmt.Sprintf("%08x", h)
	}
	got, err := compute(bytes.NewReader(a), bytes.NewReader(b), 3, 2, io.Discard)
	want := []string{sum(-11, 12, 2, 9, 28, 2), sum(34, 10, -51)}
	if err != nil || got.Left != digest(a) || got.Right != digest(b) ||
		got.Output != digest(c) || !slices.Equal(got.Checksums, want) {
		t.Fatal(got, err)
	}
}

func TestBoundsAndParity(t *testing.T) {
	for _, a := range [][]byte{nil, data(2), data(1, 1), data(1.5), data(59), data(float32(math.NaN()))} {
		if _, err := compute(bytes.NewReader(a), bytes.NewReader(data(-3)), 1, 1, io.Discard); err == nil {
			t.Fatal(a)
		}
	}
	for _, b := range [][]byte{nil, data(0), data(17), data(-17), data(1, 1)} {
		if _, err := compute(bytes.NewReader(data(-1)), bytes.NewReader(b), 1, 1, io.Discard); err == nil {
			t.Fatal(b)
		}
	}
}
