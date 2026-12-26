package main

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"

	"fmatrix/panel"
)

type problem struct {
	m, k, n, count int
	a, b           []int8
	want           []int32
	inputs, answer string
}

// Read a single zero-offset, little-endian PMM1 problem. Byte copies
// and the generation of alternate right operands are outside timing.
func decode(raw []byte, rotate bool) (*problem, error) {
	bad := errors.New("invalid PMM1 input")
	// The host's 1,048,583-by-128 join fixture plus its reference is
	// just over 144 MiB. Keep the smaller bound when sixteen copies
	// of the output will be made. Guest arena limits are unchanged.
	if len(raw) < 64 || len(raw) > 160<<20 || rotate && len(raw) > 96<<20 {
		return nil, bad
	}
	word := func(i int) int { return int(binary.LittleEndian.Uint32(raw[i*4:])) }
	m, k, n := word(9), word(10), word(11)
	if word(0) != 0x314d4d50 || word(1) != len(raw) || word(2) != 1 || word(3) != 0 || word(8) != len(raw)-32 || word(12) != 0 ||
		m < 1 || k < 1 || k > panel.MaxInner || n < 1 || m > len(raw)/k || n > len(raw)/k || m > len(raw)/4/n || rotate && n != 4 {
		return nil, bad
	}
	pad := func(n int) int { return (n + 31) &^ 31 }
	b0 := 64 + pad(m*k)
	c0 := b0 + pad(k*n)
	if c0+pad(4*m*n) != len(raw) {
		return nil, bad
	}
	p := &problem{m: m, k: k, n: n, count: 1}
	if rotate {
		p.count = 16
	}
	a, b, out := raw[64:64+m*k], raw[b0:b0+k*n], raw[c0:c0+4*m*n]
	h := sha256.New()
	h.Write(a)
	h.Write(b)
	p.inputs = fmt.Sprintf("%x", h.Sum(nil))
	p.answer = fmt.Sprintf("%x", sha256.Sum256(out))
	p.a = make([]int8, m*k)
	p.b = make([]int8, k*n*p.count)
	p.want = make([]int32, m*n*p.count)
	for i, v := range a {
		p.a[i] = int8(v)
	}
	for seq := range p.count {
		perm := [4]int{0, 1, 2, 3}
		// The factoradic rank enumerates permutations in lexical order.
		if rotate {
			t := seq
			for i, step := range []int{6, 2, 1} {
				j := i + t/step
				t %= step
				x := perm[j]
				copy(perm[i+1:j+1], perm[i:j])
				perm[i] = x
			}
		}
		for col := range n {
			from := col
			if rotate {
				from = perm[col]
			}
			for j := range k {
				p.b[(seq*k+j)*n+col] = int8(b[j*n+from])
			}
			for i := range m {
				p.want[(seq*m+i)*n+col] = int32(binary.LittleEndian.Uint32(out[4*(i*n+from):]))
			}
		}
	}
	return p, nil
}

func (p *problem) right(i int) []int8     { return p.b[i*p.k*p.n : (i+1)*p.k*p.n] }
func (p *problem) expected(i int) []int32 { return p.want[i*p.m*p.n : (i+1)*p.m*p.n] }

// Every intermediate sum is exactly representable in FP32 under this
// sufficient bound, in any addition order.
func (p *problem) exactFloat() bool {
	abs := func(x int8) int64 { return max(int64(x), -int64(x)) }
	var b int64
	for _, v := range p.b {
		b = max(b, abs(v))
	}
	for i := range p.m {
		var a int64
		for _, v := range p.a[i*p.k : (i+1)*p.k] {
			a += abs(v)
		}
		if a*b > 1<<24 {
			return false
		}
	}
	return true
}
