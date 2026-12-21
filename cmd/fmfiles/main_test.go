package main

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	for _, kind := range []string{"blocks", "axes", "random", "normal", "diagonal"} {
		dst := filepath.Join(dir, kind)
		if err := create(dst, kind, 7, 13, 21, 8, 4, 271); err != nil {
			t.Fatal(err)
		}
		if err := create(dst, kind, 7, 13, 21, 8, 4, 271); err == nil {
			t.Fatal("overwrote directory")
		}
		for side, words := range map[string]int{"a": 7 * 13, "b": 13 * 21} {
			buf, err := os.ReadFile(filepath.Join(dst, side+".f32"))
			if err != nil || len(buf) != words*4 {
				t.Fatal(err, len(buf))
			}
			for i := range words {
				v := math.Float32frombits(binary.LittleEndian.Uint32(buf[4*i:]))
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					t.Fatal(v)
				}
				if kind == "blocks" && side == "a" && (v == 0 || v > 64 || v < -64 || float32(int(v*2)) != v*2) {
					t.Fatal(v)
				}
				if kind == "blocks" && side == "b" && (v < -8 || v > 7 || float32(int(v)) != v) {
					t.Fatal(v)
				}
			}
		}
	}
	for _, bad := range []string{"unknown", "blocks"} {
		if err := create(filepath.Join(dir, "bad"), bad, 7, 13, 21, 3, 2, 1); err == nil {
			t.Fatal("invalid generator options")
		}
	}
}
