package main

import (
	"crypto/sha256"
	"encoding/binary"
	fm "fmatrix"
	"fmatrix/internal/fixture"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
)

// In a batch, successive products share A but read distinct B matrices.
// Every method overwrites the same output and uses the same order of B.
// Encoding the left operand once per batch is part of patch-cold.
type batch struct {
	problem
	rights [][]float32
	dict   *fm.Dictionary
}

func makeBatch(p problem, seed uint64, count, width int) batch {
	if p.kind != "diagonal" || count < 1 || count > 32 || max(p.m, p.k, p.n) > 8192 {
		panic("-rhs requires -kind diagonal, 1..32 right operands and dimensions up to 8192")
	}
	b := batch{problem: p, rights: [][]float32{p.b}, dict: fm.Patch(p.a, p.m, p.k, width)}
	rng := rand.New(rand.NewPCG(seed^0x52dcb58a, uint64(p.k*p.n)))
	for i := 1; i < count; i++ {
		// The independent random right operand has the same integral
		// bounds as the first one. The dummy left row is discarded.
		_, r := fixture.Diagonal(1, p.k, p.n, rng)
		b.rights = append(b.rights, r)
	}
	return b
}

func (b batch) execute(name string, width int, check func(int, []float32)) {
	d := b.dict
	if name == "patch-cold" {
		d = fm.Patch(b.a, b.m, b.k, width)
	}
	for j, right := range b.rights {
		switch name {
		case "accelerate":
			accelerate(b.c, b.a, right, b.m, b.k, b.n)
		case "mul":
			fm.Mul(b.c, b.a, right, b.m, b.k, b.n)
		case "patch", "patch-cold":
			d.Mul(b.c, right, b.n)
		default:
			panic("unknown batch method")
		}
		if check != nil {
			check(j, b.c)
		}
	}
}

func (b batch) methods(width int) []method {
	var list []method
	for _, name := range []string{"accelerate", "mul", "patch", "patch-cold"} {
		if name == "accelerate" && accelerate == nil {
			continue
		}
		list = append(list, method{name, func() { b.execute(name, width, nil) }, 1})
	}
	return list
}

type digest [sha256.Size]byte

// Use an independent integer triple loop for this bounded fixture.
// Every partial sum is at most k*57*15 < 2^24 in absolute value.
func (b batch) reference(right []float32) digest {
	h := sha256.New()
	y := make([]int8, len(right))
	for i, v := range right {
		if v < -15 || v > 15 || float32(int8(v)) != v {
			panic("right operand outside the exact fixture")
		}
		y[i] = int8(v)
	}
	row, raw := make([]int32, b.n), make([]byte, 4*b.n)
	for i := range b.m {
		clear(row)
		for l, v := range b.a[i*b.k : (i+1)*b.k] {
			if v < -57 || v > 57 || float32(int8(v)) != v {
				panic("left operand outside the exact fixture")
			}
			for j, w := range y[l*b.n : (l+1)*b.n] {
				row[j] += int32(v) * int32(w)
			}
		}
		for j, v := range row {
			binary.LittleEndian.PutUint32(raw[4*j:], math.Float32bits(float32(v)))
		}
		h.Write(raw)
	}
	return digest(h.Sum(nil))
}

func productHash(c []float32) digest {
	h := sha256.New()
	var buf [4096]byte
	for len(c) > 0 {
		n := min(len(c), len(buf)/4)
		for i, v := range c[:n] {
			binary.LittleEndian.PutUint32(buf[4*i:], math.Float32bits(v))
		}
		h.Write(buf[:4*n])
		c = c[n:]
	}
	return digest(h.Sum(nil))
}

func (b batch) verify(methods []method, seed uint64, width int) {
	log := os.Stderr
	fmt.Fprintf(log, " seed=%d rhs=%d left_bytes=%d groups=%d representatives=%d\n", seed, len(b.rights), b.dict.Bytes(), b.dict.Groups(), b.dict.Rows())
	ref := make([]digest, len(b.rights))
	for i, r := range b.rights {
		ref[i] = b.reference(r)
		fmt.Fprintf(log, "int32 shape=%dx%dx%d rhs=%d exact=%d sha256=%x\n", b.m, b.k, b.n, i, b.m*b.n, ref[i])
	}
	for _, method := range methods {
		for i := range b.c {
			b.c[i] = float32(math.NaN())
		}
		b.execute(method.name, width, func(i int, c []float32) {
			if productHash(c) != ref[i] {
				panic(fmt.Sprintf("different output for %s right operand %d", method.name, i))
			}
		})
		fmt.Fprintf(log, "verified %s outputs=%d\n", method.name, len(b.c)*len(b.rights))
	}
}
