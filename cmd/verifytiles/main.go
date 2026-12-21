// Command verifytiles computes independent reference digests for the
// full-rank square file trial. It never opens a serial device. It uses no
// dictionary, no floating point multiplication and no output tiling.
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
)

type reference struct {
	N         int      `json:"n"`
	Width     int      `json:"tile_cols"`
	Left      string   `json:"a_sha256"`
	Right     string   `json:"b_sha256"`
	Output    string   `json:"output_sha256"`
	Checksums []string `json:"checksums"`
}

func row(r io.Reader, buf []byte, out []int8, i, bound int) error {
	if _, err := io.ReadFull(r, buf); err != nil {
		return err
	}
	for j := range out {
		v := math.Float32frombits(binary.LittleEndian.Uint32(buf[j*4:]))
		if !(v >= -float32(bound) && v <= float32(bound)) || float32(int8(v)) != v ||
			(int8(v)&1 == 1) != (i == j) {
			return fmt.Errorf("unexpected value at (%d,%d): %g", i, j, v)
		}
		out[j] = int8(v)
	}
	return nil
}

func compute(left, right io.Reader, n, width int, progress io.Writer) (reference, error) {
	if n < 1 || n > 8192 || width < 1 || width > n {
		return reference{}, fmt.Errorf("require 1 <= tile-cols <= n <= 8192")
	}
	ha, hb, hc := sha256.New(), sha256.New(), sha256.New()
	ra, rb := io.TeeReader(left, ha), io.TeeReader(right, hb)
	a, b := make([]int8, n), make([]int8, n*n)
	c, buf := make([]int32, n), make([]byte, 4*n)
	for i := range n {
		if err := row(rb, buf, b[i*n:(i+1)*n], i, 15); err != nil {
			return reference{}, fmt.Errorf("B: %w", err)
		}
	}
	// At most 8192*57*15=7004160 in absolute value for every partial
	// sum. Int32 is safe and conversion to IEEE binary32 is exact.
	sums := make([]uint32, (n+width-1)/width)
	for i := range n {
		if err := row(ra, buf, a, i, 57); err != nil {
			return reference{}, fmt.Errorf("A: %w", err)
		}
		clear(c)
		for p, v := range a {
			for j, w := range b[p*n : (p+1)*n] {
				c[j] += int32(v) * int32(w)
			}
		}
		for j, v := range c {
			if (v&1 == 1) != (i == j) {
				return reference{}, fmt.Errorf("unexpected output parity at (%d,%d)", i, j)
			}
			bits := math.Float32bits(float32(v))
			binary.LittleEndian.PutUint32(buf[4*j:], bits)
			sums[j/width] = sums[j/width]*16777619 ^ bits
		}
		hc.Write(buf)
		if (i+1)%256 == 0 {
			fmt.Fprintf(progress, "verified rows %d/%d\n", i+1, n)
		}
	}
	for _, r := range []io.Reader{ra, rb} {
		if k, err := r.Read(buf[:1]); k != 0 || err != io.EOF {
			return reference{}, fmt.Errorf("expected EOF after %d elements", n*n)
		}
	}
	result := reference{N: n, Width: width, Left: fmt.Sprintf("%x", ha.Sum(nil)),
		Right: fmt.Sprintf("%x", hb.Sum(nil)), Output: fmt.Sprintf("%x", hc.Sum(nil))}
	for _, sum := range sums {
		result.Checksums = append(result.Checksums, fmt.Sprintf("%08x", sum))
	}
	return result, nil
}

func run() error {
	left := flag.String("a", "build/tiles-8192/a.f32", "left square file")
	right := flag.String("b", "build/tiles-8192/b.f32", "right square file")
	n := flag.Int("n", 8192, "order of diagonal fixture")
	width := flag.Int("tile-cols", 1024, "columns per additional checksum")
	flag.Parse()
	a, err := os.Open(*left)
	if err != nil {
		return err
	}
	defer a.Close()
	b, err := os.Open(*right)
	if err != nil {
		return err
	}
	defer b.Close()
	result, err := compute(a, b, *n, *width, os.Stderr)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
