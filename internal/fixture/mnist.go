package fixture

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// MNIST uses only the official test images. Rows of A are the first m
// images in IDX order; columns of B contain the first n images.
func MNIST(m, k, n int) ([]float32, []float32, error) {
	return mnist(m, k, n, 0, 0)
}

// MNISTCross uses the next n images after the first m, avoiding the shared
// input and the symmetry of a Gram matrix.
func MNISTCross(m, k, n int) ([]float32, []float32, error) {
	return mnist(m, k, n, 0, m)
}

// MNISTTail takes the last m+n images as two disjoint groups, holding
// them out of the prefix-based experiments used to pick the heuristics.
func MNISTTail(m, k, n int) ([]float32, []float32, error) {
	if min(m, n) < 1 || max(m, n) > 10000 || m+n > 10000 {
		return nil, nil, fmt.Errorf("need two disjoint MNIST groups")
	}
	return mnist(m, k, n, 10000-m-n, 10000-n)
}

func mnist(m, k, n, first, skip int) ([]float32, []float32, error) {
	if k != 784 || min(m, n) < 1 || max(m, n) > 10000 || n+skip > 10000 || first < 0 || m+first > 10000 {
		return nil, nil, fmt.Errorf("mnist needs k=784 and up to 10000 images")
	}
	raw, err := os.ReadFile("build/t10k-images-idx3-ubyte.gz")
	if err != nil {
		return nil, nil, fmt.Errorf("run sh tools/mnist.sh: %w", err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != "8d422c7b0a1c1c79245a5bcf07fe86e33eeafee792b84584aec276f5a2dbc4e6" {
		return nil, nil, fmt.Errorf("unexpected MNIST checksum")
	}
	reader, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, 17+784*10000))
	if err != nil {
		return nil, nil, err
	}
	return imageRange(data, m, k, n, 10000, 28, 28, first, skip)
}

func imageRange(data []byte, m, k, n, count, height, width, first, skip int) ([]float32, []float32, error) {
	if len(data) != 16+count*k || k != height*width || min(m, n) < 1 || max(m, n) > count || first < 0 || first > count-m || skip < 0 || skip > count-n {
		return nil, nil, fmt.Errorf("wrong image count or shape")
	}
	for i, v := range []int{2051, count, height, width} {
		if int(binary.BigEndian.Uint32(data[4*i:])) != v {
			return nil, nil, fmt.Errorf("unexpected IDX header")
		}
	}
	a, b := make([]float32, m*k), make([]float32, k*n)
	for i, x := range data[16+first*k : 16+first*k+len(a)] {
		a[i] = float32(x)
	}
	for j := range n {
		for l, x := range data[16+(skip+j)*k : 16+(skip+j+1)*k] {
			b[l*n+j] = float32(x)
		}
	}
	return a, b, nil
}
