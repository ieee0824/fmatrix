package main

import (
	fm "fmatrix"
	"fmt"
	"io"
	"math"
	"time"
)

func consensusWidth(version uint32) int {
	if version < 29 {
		return 16
	}
	return 0
}

func consensusCodec(p *fm.PatchLeft) bandCodec {
	name := "patch16-combined"
	if p.ReferenceBits() == 8 {
		name = "patch8-combined"
	}
	return patchCodec(p, name)
}

func patchCodec(p *fm.PatchLeft, name string) bandCodec {
	return bandCodec{patch: p, encode: func(x problem) ([]byte, string, bool) {
		if p == nil {
			return nil, name, false
		}
		req := words(modes[name], uint32(x.m), uint32(x.k), uint32(x.n), 1, 0)
		req, ok := p.AppendPi(req, x.b, x.n, name != "patch8" && name != "patch16")
		return req, name, ok
	}}
}

// Each row band is one independent view of A. For consensus products
// profiling includes reading the source once, without allocating m*k.
// The optional verifier reads the original file again. It must not use
// the output of the compressor as its own reference.
func readBand(src io.ReaderAt, m, k int, name string, version uint32) (bandCodec, []float32, time.Duration, error) {
	if name == "consensus" {
		start := time.Now()
		left, err := fm.ReadPatchConsensus(src, m, k, *span, consensusWidth(version))
		if err != nil {
			return bandCodec{}, nil, 0, fmt.Errorf("consensus: %w (try -format panel4-24)", err)
		}
		return consensusCodec(left), nil, time.Since(start), nil
	}
	a, err := readColumns(src, m, k, 0, k)
	if err != nil {
		return bandCodec{}, nil, 0, err
	}
	start := time.Now()
	codec := tileEncoder(a, m, k, name, version)
	return codec, a, time.Since(start), nil
}

// A small, reusable verifier buffer. For ordinary jobs the original
// matrix is already in memory. File-backed jobs read at most 128 rows.
type checkBand struct {
	src io.ReaderAt
	a   []float32
	k   int
	tmp []byte
}

const checkRows = 128

func newCheckBand(x problem, src io.ReaderAt) *checkBand {
	b := &checkBand{src: src, a: x.a, k: x.k}
	if src != nil {
		b.a = make([]float32, min(checkRows, x.m)*x.k)
		b.tmp = make([]byte, 4*x.k)
	}
	return b
}
func (b *checkBand) read(first, count int) ([]float32, error) {
	if b.src == nil {
		return b.a[first*b.k : (first+count)*b.k], nil
	}
	dst := b.a[:count*b.k]
	for i := range count {
		offset := (first + i) * b.k
		got, err := b.src.ReadAt(b.tmp, int64(4*offset))
		if err != nil && err != io.EOF {
			return nil, err
		}
		if got != len(b.tmp) {
			return nil, io.ErrUnexpectedEOF
		}
		for j := range b.k {
			u := word(b.tmp, j)
			if u&0x7fffffff >= 0x7f800000 || u&0x7fffffff != 0 && u&0x7f800000 == 0 {
				return nil, fmt.Errorf("invalid FP32 in source at %d", offset+j)
			}
			dst[i*b.k+j] = math.Float32frombits(u)
		}
	}
	return dst, nil
}
