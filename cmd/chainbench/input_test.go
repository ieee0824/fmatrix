package main

import (
	"encoding/binary"
	"slices"
	"testing"

	"fmatrix/internal/single"
)

func sample() []byte {
	raw := make([]byte, 160)
	for i, v := range []uint32{0x314d4d50, 160, 1, 0, 0, 0, 0, 0, 128, 2, 3, 4} {
		binary.LittleEndian.PutUint32(raw[i*4:], v)
	}
	copy(raw[64:], []byte{3, 254, 0, 0, 127, 128})
	for j := range 12 {
		raw[96+j] = byte(37 * j)
	}
	for i := range 2 {
		for c := range 4 {
			var v int32
			for j := range 3 {
				v += int32(int8(raw[64+i*3+j])) * int32(int8(raw[96+4*j+c]))
			}
			binary.LittleEndian.PutUint32(raw[128+4*(4*i+c):], uint32(v))
		}
	}
	return raw
}

func TestSequence(t *testing.T) {
	defer single.Start()()
	for _, mode := range []string{"fresh", "first", "rotate"} {
		p, err := decode(sample(), mode == "rotate")
		if err != nil || !p.exactFloat() {
			t.Fatal(err)
		}
		for i := 1; i < p.count; i++ {
			if slices.Compare(p.right(i - 1)[:4], p.right(i)[:4]) >= 0 {
				t.Fatal("order", i)
			}
		}
		for _, tr := range methods(p, mode, single.SGEMM != nil) {
			tr.method.Run()
			tr.check()
			if mode == "first" && tr.method.Cap <= 0 {
				t.Fatal("no allocation cap")
			}
			if mode != "first" && tr.method.Name != "sgemm" && testing.AllocsPerRun(3, tr.method.Run) != 0 {
				t.Fatal(tr.method.Name)
			}
		}
	}
}

func TestCorruptOrTruncated(t *testing.T) {
	raw := sample()
	for i := range len(raw) {
		if _, err := decode(raw[:i], false); err == nil {
			t.Fatal(i)
		}
	}
	for _, i := range []int{0, 1, 2, 3, 8, 9, 10, 11, 12} {
		raw := sample()
		binary.LittleEndian.PutUint32(raw[i*4:], 0xffffffff)
		if _, err := decode(raw, false); err == nil {
			t.Fatal(i)
		}
	}
	p := problem{m: 1, k: 1025, a: make([]int8, 1025), b: []int8{-128}}
	for i := range p.a {
		p.a[i] = -128
	}
	if p.exactFloat() {
		t.Fatal("rounded")
	}
	p.k--
	if !p.exactFloat() {
		t.Fatal("boundary")
	}
}
