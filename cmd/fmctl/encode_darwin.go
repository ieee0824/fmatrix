package main

import (
	fm "fmatrix"
	"slices"
)

// One encoder for the timed harness and file products. The numeric mode is
// the device ABI, independent of display order or CLI method names.
var modes = map[string]uint32{
	"ijk": 0, "ikj": 1, "panel": 2, "joined": 3, "literal": 3, "scaled": 3,
	"compact": 4, "vfp": 5, "compact32": 6, "dsp": 7, "fused": 9, "literal-fused": 9,
	"stripe": 10, "patch": 11, "wide": 12, "adaptive": 12, "packed": 13, "combined": 14, "scaled8": 15,
	"dsp-slab": 21, "scaled8-slab": 22, "adaptive24": 23,
}

type problem struct {
	a, b          []float32
	m, k, n, span int
}

func (x problem) encode(name string, reps int) ([]byte, int, bool) {
	id, ok := modes[name]
	if !ok || x.span < 1 || x.span > 8192 {
		return nil, 0, false
	}
	m, k, n := x.m, x.k, x.n
	req := words(id, uint32(m), uint32(k), uint32(n), uint32(reps), 0)
	switch name {
	case "scaled8", "scaled8-slab":
		pair, ok := fm.PackScaledBytes(x.a, x.b, m, k, n)
		if !ok {
			return nil, 0, false
		}
		return pair.AppendTo(req), pair.LeftBytes(), true
	case "dsp", "dsp-slab":
		req, ok = fm.AppendBytes(req, x.a, x.b, m, k, n)
		return req, ((m + 1) &^ 1) * ((k + 3) &^ 3), ok
	case "compact", "compact32", "wide", "adaptive", "adaptive24":
		left, right := fm.PackLeft, fm.PackRight
		if name == "adaptive" || name == "adaptive24" {
			left, right = fm.PackLeftAdaptive, fm.PackRightAdaptive
		}
		a, b := left(x.a, m, k), right(x.b, k, n)
		req = slices.Grow(req, 4+a.Bytes()+b.Bytes())
		req = le.AppendUint32(req, uint32(a.Bytes()))
		req = a.AppendTo(req)
		return b.AppendTo(req), a.Bytes(), true
	case "combined":
		return fm.Compress(x.a, m, k, 32).AppendPiCombined(req, x.b, n)
	case "ijk", "ikj", "panel", "vfp", "stripe", "packed":
		req = slices.Grow(req, 4*(len(x.a)+len(x.b)))
		req = floats(req, x.b)
		return floats(req, x.a), 4 * len(x.a), true
	}
	var d *fm.Dictionary
	switch name {
	case "joined", "fused":
		d = fm.Compress(x.a, m, k, 32)
	case "patch":
		d = fm.Patch(x.a, m, k, x.span)
	case "literal", "literal-fused":
		d = fm.Literal(x.a, m, k, x.span)
	case "scaled":
		d = fm.Scaled(x.a, m, k, x.span)
	default:
		return nil, 0, false
	}
	if d.Groups() == 0 {
		return nil, 0, false
	}
	req = slices.Grow(req, 4*len(x.b)+d.Bytes()+8*d.Groups())
	req = floats(req, x.b)
	if name == "patch" {
		req, ok = d.AppendPiPatch(req)
	} else {
		req, ok = d.AppendPi(req)
	}
	return req, len(req) - 24 - 4*len(x.b), ok
}

// auto prioritizes the inexpensive byte path or a highly compressible
// dictionary, then saves USB traffic where reversible panel coding pays.
// memory explicitly tries all listed families and minimizes payload bytes.
func (x problem) choose(format string) ([]byte, string, bool) {
	return x.chooseFor(format, true)
}
func (x problem) chooseFor(format string, scaled8 bool) ([]byte, string, bool) {
	switch format {
	case "dense":
		format = "vfp"
	case "dict":
		format = "joined"
	case "compact":
		format = "compact32"
	case "auto", "memory":
		dense := 24 + 4*(len(x.a)+len(x.b))
		bestSize := dense
		var best []byte
		selected := "stripe"
		for _, name := range []string{"dsp", "combined", "scaled8", "adaptive", "patch", "fused"} {
			if name == "scaled8" && (!scaled8 || selected == "dsp") {
				continue
			}
			if format == "auto" && (name == "patch" || name == "fused" || name == "combined" && (x.m < 24 || x.k < 8)) {
				continue
			}
			req, left, ok := x.encode(name, 1)
			if !ok || len(req) >= bestSize {
				continue
			}
			best, bestSize, selected = req, len(req), name
			if format == "auto" && (name == "dsp" || name == "scaled8" || name == "combined" && left < 2*len(x.a)) {
				break
			}
		}
		if best != nil {
			return best, selected, true
		}
		format = selected
	case "stripe", "packed", "fused", "patch", "dsp", "adaptive", "wide", "combined", "scaled8", "dsp-slab", "scaled8-slab", "adaptive24":
	default:
		return nil, "", false
	}
	req, _, ok := x.encode(format, 1)
	return req, format, ok
}
