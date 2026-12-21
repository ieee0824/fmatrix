package main

import (
	"bytes"
	"crypto/sha256"
	matrixinput "fmatrix/internal/fixture"
	"fmt"
	"hash/crc32"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestColumnFileLayout(t *testing.T) {
	const m, n = 13, 17
	x := make([]float32, m*n)
	for i := range x {
		x[i] = float32(i-83) / 16
	}
	x[5] = math.Float32frombits(0x80000000)
	src := floats(nil, x)
	for _, w := range []int{1, 3, 8, 17} {
		dir := t.TempDir()
		out, err := os.CreateTemp(dir, "test")
		if err != nil {
			t.Fatal(err)
		}
		for j := 0; j < n; j += w {
			width := min(w, n-j)
			b, err := readColumns(bytes.NewReader(src), m, n, j, width)
			if err != nil {
				t.Fatal(err)
			}
			for i, v := range b {
				if math.Float32bits(v) != math.Float32bits(x[(i/width)*n+j+i%width]) {
					t.Fatal(w, i)
				}
			}
			if err := putColumns(out, floats(nil, b), m, n, j, width); err != nil {
				t.Fatal(err)
			}
		}
		target := filepath.Join(dir, "out")
		sum, err := publishTiles(out, target, len(src))
		if err != nil || sum != fmt.Sprintf("%x", sha256.Sum256(src)) {
			t.Fatal(err, sum)
		}
		buf, err := os.ReadFile(target)
		if err != nil || !bytes.Equal(src, buf) {
			t.Fatal(err)
		}
		second, err := os.CreateTemp(dir, "other")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := publishTiles(second, target, 0); err == nil {
			t.Fatal("replaced existing file")
		}
		if buf, err := os.ReadFile(target); err != nil || !bytes.Equal(src, buf) {
			t.Fatal("changed output")
		}
	}
}

func TestColumnRejections(t *testing.T) {
	for _, input := range [][]byte{nil, words(0x7fc12345), words(1), words(0xff800000)} {
		if _, err := readColumns(bytes.NewReader(input), 1, 1, 0, 1); err == nil {
			t.Fatal("accepted invalid B")
		}
	}
	for _, start := range []int{-1, 1} {
		if _, err := readColumns(bytes.NewReader(words(0)), 1, 1, start, 1); err == nil {
			t.Fatal(start)
		}
		if err := putColumns(nil, words(0), 1, 1, start, 1); err == nil {
			t.Fatal(start)
		}
	}
}

func TestTileShape(t *testing.T) {
	for _, tc := range []struct{ m, k, n, h, w, height, width int }{
		{8192, 8192, 8192, 2048, 2048, 2048, 2048},
		{8192, 8192, 8192, 0, 1024, 8192, 1024},
		{8192, 8192, 8192, 1024, 0, 1024, 8192},
		{7, 9, 11, 13, 15, 7, 11},
	} {
		h, w, err := tileShape(tc.m, tc.k, tc.n, tc.h, tc.w)
		if err != nil || h != tc.height || w != tc.width {
			t.Fatal(tc, h, w, err)
		}
	}
	for _, hw := range [][2]int{{0, 0}, {-1, 1}, {1, -1}, {0, 1025}, {1025, 0}, {1, 8193}} {
		if _, _, err := tileShape(8192, 8192, 8192, hw[0], hw[1]); err == nil {
			t.Fatal(hw)
		}
	}
	if _, _, err := tileShape(8192, 1, 8192, 4096, 4097); err == nil {
		t.Fatal("accepted more than 64 MiB of output")
	}
}

func TestReusedLeftEncoding(t *testing.T) {
	const m, k, n = 137, 129, 37
	a, b := matrixinput.Diagonal(m, k, n, rand.New(rand.NewPCG(2011, 9)))
	for _, format := range []string{"patch16", "patch16-combined", "patch8", "patch8-combined", "patch16-vector", "patch16-pipe", "patch8-scalar", "patch8-vector", "panel4", "panel4-24", "row16-combined", "combined", "vector4-w32h128", "memory", "auto"} {
		pack := tileEncoder(a, m, k, format, 29)
		for j := 0; j < n; j += 9 {
			nc := min(9, n-j)
			side, err := readColumns(bytes.NewReader(floats(nil, b)), k, n, j, nc)
			if err != nil {
				t.Fatal(err)
			}
			x := problem{a, side, m, k, nc, *span, *width}
			got, method, ok := pack.encode(x)
			ref, name, valid := x.chooseFor(format, 29)
			if !ok || !valid || name != method || !slices.Equal(got, ref) {
				t.Fatal(j, format, name, method, ok, valid)
			}
		}
	}
}

func TestTiledFileCommitAndFailure(t *testing.T) {
	m, k, n, w, f, af, bf, cf, verify, rtime := *rows, *depth, *cols, *tileCols, *format, *leftFile, *rightFile, *resultFile, *validate, readLimit
	defer func() {
		*rows, *depth, *cols, *tileCols, *format, *leftFile, *rightFile, *resultFile, *validate, readLimit = m, k, n, w, f, af, bf, cf, verify, rtime
	}()
	dir := t.TempDir()
	*rows, *depth, *cols, *tileCols, *format, *validate = 2, 2, 3, 2, "packed", true
	*leftFile, *rightFile, *resultFile = filepath.Join(dir, "a"), filepath.Join(dir, "b"), filepath.Join(dir, "c")
	a, b := []float32{1, 2, -3, 4}, []float32{5, 6, 7, 8, 9, 10}
	for file, data := range map[string][]float32{*leftFile: a, *rightFile: b} {
		if err := os.WriteFile(file, floats(nil, data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := tiledProduct(nil); err != nil {
		t.Fatal(err)
	}
	frame := func(data []byte) []byte {
		return append(words(0x31584d46, 0, uint32(len(data)), crc32.ChecksumIEEE(data)), data...)
	}
	for _, bad := range []bool{true, false} {
		var wire []byte
		for i, c := range [][]float32{{21, 24, 17, 18}, {27, 19}} {
			expectedLen := 24 + 4*(4+len(c))
			wire = append(wire, frame(words(uint32(expectedLen)))...)
			if bad && i == 1 {
				c[1]++
			}
			wire = append(wire, frame(floats(words(5, 1, 0, 27), c))...)
		}
		port := &fakePort{Reader: bytes.NewReader(wire)}
		err := product(port)
		buf, read := os.ReadFile(*resultFile)
		if bad {
			if err == nil || !strings.Contains(err.Error(), "columns 3..3: wrong product") || !os.IsNotExist(read) {
				t.Fatal("bad partial output", err, read)
			}
		} else if err != nil || read != nil || !bytes.Equal(buf, floats(nil, []float32{21, 24, 27, 17, 18, 19})) {
			t.Fatal(err, read)
		}
		if parts, err := filepath.Glob(filepath.Join(dir, ".fmtiles-*")); err != nil || len(parts) != 0 {
			t.Fatal(parts, err)
		}
	}
}

func TestGridReassemblyAndVersionChange(t *testing.T) {
	m, k, n, h, w, f := *rows, *depth, *cols, *tileRows, *tileCols, *format
	af, bf, cf, verify, rtime := *leftFile, *rightFile, *resultFile, *validate, readLimit
	defer func() {
		*rows, *depth, *cols, *tileRows, *tileCols, *format = m, k, n, h, w, f
		*leftFile, *rightFile, *resultFile, *validate, readLimit = af, bf, cf, verify, rtime
	}()
	dir := t.TempDir()
	*rows, *depth, *cols, *tileRows, *tileCols, *format, *validate = 2, 2, 3, 1, 2, "packed", true
	*leftFile, *rightFile, *resultFile = filepath.Join(dir, "a"), filepath.Join(dir, "b"), filepath.Join(dir, "c")
	a, b := []float32{1, 2, -3, 4}, []float32{5, 6, 7, 8, 9, 10}
	for file, data := range map[string][]float32{*leftFile: a, *rightFile: b} {
		if err := os.WriteFile(file, floats(nil, data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	frame := func(data []byte) []byte {
		return append(words(0x31584d46, 0, uint32(len(data)), crc32.ChecksumIEEE(data)), data...)
	}
	for _, change := range []bool{true, false} {
		var wire []byte
		for i, c := range [][]float32{{21, 24}, {27}, {17, 18}, {19}} {
			version := uint32(27)
			if i >= 2 && change {
				version = 25
			}
			wire = append(wire, frame(words(uint32(24+4*(2+2*len(c)))))...)
			wire = append(wire, frame(floats(words(5, 1, 0, version), c))...)
		}
		port := &fakePort{Reader: bytes.NewReader(wire)}
		err := product(port)
		buf, read := os.ReadFile(*resultFile)
		if change {
			if err == nil || !strings.Contains(err.Error(), "application changed") || !os.IsNotExist(read) {
				t.Fatal(err, read)
			}
		} else if err != nil || read != nil || !bytes.Equal(buf, floats(nil, []float32{21, 24, 27, 17, 18, 19})) {
			t.Fatal(err, read)
		}
	}
}
