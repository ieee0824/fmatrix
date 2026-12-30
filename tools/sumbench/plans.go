package main

import (
	"strconv"
	"unsafe"

	"fmatrix/rowsum"
	"fmatrix/rowtrie"
	"fmatrix/tools/sumbench/internal/ddc"
)

type plan struct {
	mul               func([]int64, []int64, int, []int64) error
	payload, retained uint64
	words, adds, muls int
	summary           rowsum.Stats
	blocks            int
	fixed             bool // scratch is shared across right-hand sides
}

// The variants of each family use the same A. DDC reads packed bits
// for binary data and signed bytes otherwise. Hardware-tuned routines
// are restricted to the optional dense FP32 reference.
func recipes(d sample) []string {
	names := []string{"dense", "csr", "mode"}
	if d.binary {
		names = append(names, "bits")
	}
	names = append(names, "ddc4", "ddc8", "ddc16", "ddc32", "whole", "prefix", "trie", "priced")
	if d.group == "grid" || d.group == "smoke" {
		names = append(names, "free")
	}
	return append(names, "nosplit", "rowsum")
}

func compile(d sample, name string) plan {
	m, k := d.m, d.k
	switch name {
	case "dense":
		// Retain a reference to the same row-major array.
		a := d.a
		return plan{payload: uint64(len(a)), retained: uint64(cap(a)) + uint64(unsafe.Sizeof(a)),
			adds: m * (k - 1), muls: m * k,
			mul: func(z, b []int64, n int, w []int64) error { dense(z, a, b, m, k, n); return nil }}
	case "csr", "mode":
		return csr(d, name == "mode")
	case "bits":
		return bitrows(d)
	case "ddc4", "ddc8", "ddc16", "ddc32", "whole":
		width := k
		if name != "whole" {
			var err error
			width, err = strconv.Atoi(name[3:])
			die(err)
		}
		pack := ddc.Pack
		if d.binary {
			pack = ddc.PackBinary
		}
		p, err := pack(d.a, m, k, min(width, k))
		die(err)
		s, err := p.Stats(1)
		die(err)
		return plan{mul: func(z, b []int64, n int, w []int64) error { return p.Mul(z, b, w, n) },
			adds: int(s.Additions), muls: int(s.Multiplications), words: s.WorkWords,
			payload: s.PayloadBytes, retained: s.RetainedBytes, blocks: s.Groups}
	case "prefix", "trie", "priced", "free":
		var opt rowtrie.Options
		if name == "prefix" {
			opt.PerBlock = uint32(m*k + 1)
		}
		if name == "priced" {
			opt.PerPayloadByte = 1
		}
		var p *rowtrie.Matrix
		var v rowtrie.Layout
		var err error
		if name == "free" {
			p, v, err = rowtrie.CompileFree(d.a, m, k, opt, 4096)
		} else {
			p, v, err = rowtrie.Compile(d.a, m, k, opt)
		}
		die(err)
		check(name != "prefix" || len(v.Blocks) == 1, "one interval")
		return plan{mul: p.Mul, adds: int(v.Additions), muls: int(v.Multiplies), words: p.WorkLen(1),
			payload: p.PayloadBytes(), retained: p.RetainedBytes(), blocks: len(v.Blocks)}
	case "nosplit", "rowsum":
		var opt rowsum.Options
		if name == "nosplit" {
			opt.WedgeBudget = -1
		}
		p, s, err := rowsum.Compile(d.a, m, k, opt)
		die(err)
		return plan{mul: p.Mul, adds: s.Additions, muls: s.Multiplies, words: p.WorkLen(1),
			payload: p.PayloadBytes(), retained: p.RetainedBytes(), summary: s}
	}
	panic("unknown method " + name)
}
