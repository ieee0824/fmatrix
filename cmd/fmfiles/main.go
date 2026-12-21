// Command fmfiles writes reproducible input files for the Pi Zero client.
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"flag"
	"fmatrix/internal/fixture"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
)

func matrix(dir, name string, n int, value func(int) float32) error {
	path := filepath.Join(dir, name+".f32")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	h := sha256.New()
	out := io.MultiWriter(f, h)
	const block = 16384
	var data [block * 4]byte
	for start := 0; start < n; start += block {
		count := min(n-start, block)
		for i := range count {
			binary.LittleEndian.PutUint32(data[4*i:], math.Float32bits(value(start+i)))
		}
		if _, err = out.Write(data[:count*4]); err != nil {
			f.Close()
			return err
		}
	}
	if err = f.Close(); err != nil {
		return err
	}
	fmt.Printf("%x  %s\n", h.Sum(nil), path)
	return nil
}
func create(dir, kind string, m, k, n, vocab, span int, seed uint64) error {
	if min(m, k, n) < 1 || max(m, k, n) > 8192 || uint64(m)*uint64(k)*uint64(n) > 1<<36 || m*n > 1<<24 || seed == 0 || seed > math.MaxUint32 {
		return fmt.Errorf("check nonzero seed, dimensions and device output limits")
	}
	if kind != "axes" && kind != "blocks" && kind != "random" && kind != "normal" && kind != "diagonal" && kind != "chess" && kind != "mnist" && kind != "mnist-cross" && kind != "mnist-tail" {
		return fmt.Errorf("unknown input kind %q", kind)
	}
	if kind == "blocks" && (span < 1 || span > 128 || vocab < 1 || vocab > 16 || vocab&(vocab-1) != 0) {
		return fmt.Errorf("invalid width or vocabulary")
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	var left, right func(int) float32
	rng := rand.New(rand.NewPCG(seed, uint64(m*k+n)))
	switch kind {
	case "chess", "mnist", "mnist-cross", "mnist-tail":
		source := fixture.Chess
		if kind == "mnist" {
			source = fixture.MNIST
		} else if kind == "mnist-cross" {
			source = fixture.MNISTCross
		} else if kind == "mnist-tail" {
			source = fixture.MNISTTail
		}
		a, b, err := source(m, k, n)
		if err != nil {
			return err
		}
		left = func(i int) float32 { return a[i] }
		right = func(i int) float32 { return b[i] }
	case "blocks":
		a, b := fixture.Blocks(m, k, n, vocab, span, uint32(seed))
		left = func(i int) float32 { return float32(a[i]) * .5 }
		right = func(i int) float32 { return float32(b[i]) }
	case "axes":
		a, b := fixture.Axes(m, k, n, rng)
		left = func(i int) float32 { return a[i] }
		right = func(i int) float32 { return b[i] }
	case "normal":
		a, b := fixture.Normal(m, k, n, rng)
		left = func(i int) float32 { return a[i] }
		right = func(i int) float32 { return b[i] }
	case "diagonal":
		a, b := fixture.Diagonal(m, k, n, rng)
		left = func(i int) float32 { return a[i] }
		right = func(i int) float32 { return b[i] }
	case "random":
		left = func(int) float32 { return rng.Float32()*2 - 1 }
		right = left
	}
	if err := matrix(dir, "a", m*k, left); err != nil {
		return err
	}
	return matrix(dir, "b", k*n, right)
}
func main() {
	dir := flag.String("dir", "build/example", "new directory for a.f32 and b.f32")
	kind := flag.String("kind", "blocks", "blocks, axes, random, normal, diagonal, chess, mnist, mnist-cross, mnist-tail")
	m := flag.Int("m", 64, "rows of A")
	k := flag.Int("k", 64, "inner dimension")
	n := flag.Int("n", 64, "columns of B")
	vocab := flag.Int("vocab", 8, "templates per block (1,2,4,8,16)")
	span := flag.Int("span", 64, "block width in 1..128")
	seed := flag.Uint64("seed", 271, "input seed in 1..4294967295")
	flag.Parse()
	if err := create(*dir, *kind, *m, *k, *n, *vocab, *span, *seed); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
