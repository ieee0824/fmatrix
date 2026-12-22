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
	"row16": 24, "literal-row16": 24, "row16-combined": 25, "ternary": 26, "signs": 27, "affine8": 29, "affine8-slab": 30,
	"csr8": 31, "tile8": 32, "tile8-16": 32, "tile8-64": 32, "tile8-128": 32, "tile8-separate": 32,
	"pair8": 33, "pair8-full": 34, "pair8-match": 33,
	"scalar4": 35, "vector4": 36, "scalar4-24": 37, "vector4-24": 38,
	"vector4-w16": 39, "vector4-w32": 40, "vector4-w64": 41, "vector4-w32h16": 42, "vector4-w32h128": 43, "scalar4-w32": 44, "vector4-w16-24": 45, "vector4-w32-24": 46, "vector4-w64-24": 47, "vector4-w32h16-24": 48,
	"vector4-w32h128-24": 49, "panel4": 50, "panel4-24": 51,
	"pair8-2x2": 52, "pair8-match-2x2": 52,
	"patch16": 53, "patch16-combined": 54,
	"patch8": 55, "patch8-combined": 56, "patch16-vector": 57, "patch16-pipe": 58, "patch8-scalar": 59, "patch8-vector": 60,
}

type problem struct {
	a, b                 []float32
	m, k, n, span, width int
}

func (x problem) encode(name string, reps int) ([]byte, int, bool) {
	id, ok := modes[name]
	if !ok || x.width < 1 || x.width > 8192 || x.span < 1 || x.span > 8192 {
		return nil, 0, false
	}
	m, k, n := x.m, x.k, x.n
	req := words(id, uint32(m), uint32(k), uint32(n), uint32(reps), 0)
	if sumMode(id) {
		d := sumModes[id-sumStart]
		return fm.AppendPiSlabs(req, x.a, x.b, m, k, n, d.depth, d.layout)
	}
	if blockMode(id) {
		return fm.AppendPiSlabs(req, x.a, x.b, m, k, n, blockDepth(id), fm.SlabPanels)
	}
	if slabMode(id) {
		s := slabs[id-slabStart]
		return fm.AppendPiSlabs(req, x.a, x.b, m, k, n, s.depth, s.layout)
	}
	if batchMode(id) {
		return fm.AppendPiBatch(req, x.a, x.b, m, k, n, batchLayout(id))
	}
	if projectionMode(id) {
		return x.encodeProjection(req, id)
	}
	switch patchWidth(id) {
	case 8:
		return fm.Patch(x.a, m, k, x.span).AppendPiPatch8(req, x.b, n, id != 55)
	case 16:
		return fm.Patch(x.a, m, k, x.span).AppendPiPatch16(req, x.b, n, id != 53)
	}
	switch name {
	case "panel4", "panel4-24":
		return fm.AppendPiPanel4(req, x.a, x.b, m, k, n, name == "panel4-24")
	case "pair8", "pair8-full", "pair8-match", "pair8-2x2", "pair8-match-2x2":
		pack := fm.PackPairedBytes
		if name == "pair8-match" || name == "pair8-match-2x2" {
			pack = fm.PackMatchedBytes
		}
		pair, ok := pack(x.a, x.b, m, k, n, true)
		if !ok {
			return nil, 0, false
		}
		le.PutUint32(req[8:], uint32(pair.WireDepth()))
		return pair.AppendTo(req), pair.LeftBytes(), true
	case "csr8":
		pair, ok := fm.PackCSRBytes(x.a, x.b, m, k, n)
		if !ok {
			return nil, 0, false
		}
		return pair.AppendTo(req), pair.LeftBytes(), true
	case "tile8", "tile8-16", "tile8-64", "tile8-128", "tile8-separate":
		tile := 32
		switch name {
		case "tile8-16":
			tile = 16
		case "tile8-64":
			tile = 64
		case "tile8-128":
			tile = 128
		}
		pair, ok := fm.PackTileBytes(x.a, x.b, m, k, n, tile, name != "tile8-separate")
		if !ok {
			return nil, 0, false
		}
		return pair.AppendTo(req), pair.LeftBytes(), true
	case "affine8", "affine8-slab":
		pair, ok := fm.PackAffineBytes(x.a, x.b, m, k, n)
		if !ok {
			return nil, 0, false
		}
		return pair.AppendTo(req), pair.LeftBytes(), true
	case "ternary", "signs":
		encode := fm.PackSigns
		if name == "ternary" {
			encode = fm.PackTernary
		}
		pair, ok := encode(x.a, x.b, m, k, n)
		if !ok {
			return nil, 0, false
		}
		return pair.AppendTo(req), pair.LeftBytes(), true
	case "scaled8", "scaled8-slab":
		pair, ok := fm.PackScaledBytes(x.a, x.b, m, k, n)
		if !ok {
			return nil, 0, false
		}
		return pair.AppendTo(req), pair.LeftBytes(), true
	case "dsp", "dsp-slab":
		req, ok = fm.AppendBytes(req, x.a, x.b, m, k, n)
		return req, ((m + 1) &^ 1) * ((k + 3) &^ 3), ok
	case "compact", "compact32", "wide", "adaptive", "adaptive24", "scalar4-24", "vector4-24", "vector4-w16-24", "vector4-w32-24", "vector4-w64-24", "vector4-w32h16-24", "vector4-w32h128-24":
		left, right := fm.PackLeft, fm.PackRight
		if name == "adaptive" || name == "adaptive24" || name == "scalar4-24" || name == "vector4-24" || id >= 45 && id <= 49 {
			left, right = fm.PackLeftAdaptive, fm.PackRightAdaptive
		}
		a, b := left(x.a, m, k), right(x.b, k, n)
		req = slices.Grow(req, 4+a.Bytes()+b.Bytes())
		req = le.AppendUint32(req, uint32(a.Bytes()))
		req = a.AppendTo(req)
		return b.AppendTo(req), a.Bytes(), true
	case "row16-combined":
		return fm.Compress(x.a, m, k, x.width).AppendPiRow16Combined(req, x.b, n)
	case "combined":
		return fm.Compress(x.a, m, k, x.width).AppendPiCombined(req, x.b, n)
	case "ijk", "ikj", "panel", "vfp", "stripe", "packed", "scalar4", "vector4", "vector4-w16", "vector4-w32", "vector4-w64", "vector4-w32h16", "vector4-w32h128", "scalar4-w32":
		req = slices.Grow(req, 4*(len(x.a)+len(x.b)))
		req = floats(req, x.b)
		return floats(req, x.a), 4 * len(x.a), true
	}
	var d *fm.Dictionary
	switch name {
	case "joined", "fused", "row16":
		d = fm.Compress(x.a, m, k, x.width)
	case "patch":
		d = fm.Patch(x.a, m, k, x.span)
	case "literal", "literal-fused", "literal-row16":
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
	} else if name == "row16" || name == "literal-row16" {
		req, ok = d.AppendPiRow16(req)
	} else {
		req, ok = d.AppendPi(req)
	}
	return req, len(req) - 24 - 4*len(x.b), ok
}

// auto prioritizes the inexpensive byte path or a highly compressible
// dictionary, then saves USB traffic where reversible panel coding pays.
// memory explicitly tries all listed families and minimizes payload bytes.
func (x problem) choose(format string) ([]byte, string, bool) {
	return x.chooseFor(format, 27)
}
func (x problem) chooseFor(format string, version uint32) ([]byte, string, bool) {
	switch format {
	case "consensus":
		if version < 27 {
			return nil, "", false
		}
		p, ok := fm.PackPatchConsensus(x.a, x.m, x.k, x.span, consensusWidth(version))
		if !ok {
			return nil, "", false
		}
		return consensusCodec(p).encode(x)
	case "dense":
		format = "vfp"
	case "dict":
		format = "joined"
	case "compact":
		format = "compact32"
	case "auto", "memory":
		// Thresholds from the v23 density sweep. Restrict the heuristic
		// to sufficiently wide images; exact work does not imply exact time.
		if format == "auto" && version >= 22 && min(x.m, x.n) >= 128 && x.k >= 64 {
			if work, ok := fm.EstimateByteWork(x.a, x.b, x.m, x.k, x.n, true); ok {
				preferCSR := 15*work.CSR <= work.Dense
				preferPair := version >= 23 && 12*work.Paired <= work.Dense
				if preferCSR && (!preferPair || 4*work.CSR <= 3*work.Paired) {
					return x.chooseFor("csr8", version)
				}
				if preferPair {
					if min(x.m, x.n) >= 512 && x.k >= 128 {
						return x.chooseFor("pair8-match", version)
					}
					return x.chooseFor("pair8", version)
				}
			}
		}
		dense := 24 + 4*(len(x.a)+len(x.b))
		bestSize := dense
		var best []byte
		selected := "stripe"
		combo, leftOnly := "combined", "fused"
		if version >= 18 {
			combo, leftOnly = "row16-combined", "row16"
		}
		plain, scaled, packed := "dsp", "scaled8", "adaptive"
		if version >= 16 && x.k >= 61 {
			// Both kernels consume the same input. The expanded halfword
			// slab begins at a padded depth of 64.
			plain, scaled = "dsp-slab", "scaled8-slab"
		}
		if version >= 17 {
			packed = "adaptive24"
		}
		// Same wire bytes, faster VFP11 loop on the independent v25
		// strip tests. Leave tiny and narrow operands on their old paths.
		if version >= 25 && min(x.m, x.n) >= 128 && x.k >= 64 {
			packed = "vector4-w32-24"
			selected = "vector4-w32h128"
		}
		candidates := []string{"signs", plain, combo, scaled, "affine8-slab", packed}
		if format == "memory" {
			candidates = append(candidates, "ternary", "patch", "patch16", "patch16-combined", "patch8-combined", "panel4-24", leftOnly, "pair8-match", "csr8", "tile8-128", "tile8-64", "tile8", "tile8-16")
		}
		for _, name := range candidates {
			if version < minimumVersion(name) || name == scaled && selected == plain {
				continue
			}
			if format == "auto" && (name == "signs" && x.k < 32 || name == combo && (x.m < 24 || x.k < 8)) {
				continue
			}
			req, left, ok := x.encode(name, 1)
			if !ok || len(req) >= bestSize {
				continue
			}
			if format == "auto" && name == "signs" {
				// The all-ternary case pays for two full bit planes.
				// Prefer this loop when zeros fit in padding or one mask
				// word is amortized across at least 256 features.
				h := int(word(req, 6))
				padding := (-x.k) & 31
				if h > padding && !(h <= 32 && x.k >= 256) {
					continue
				}
			}
			best, bestSize, selected = req, len(req), name
			if format == "auto" && (name == plain || name == scaled || name == "signs" || name == "affine8-slab" || name == combo && left < 2*len(x.a)) {
				break
			}
		}
		if best != nil {
			return best, selected, true
		}
		format = selected
	case "stripe", "packed", "fused", "patch", "dsp", "adaptive", "wide", "combined", "scaled8", "dsp-slab", "scaled8-slab", "adaptive24", "row16", "row16-combined", "ternary", "signs", "affine8", "affine8-slab", "csr8", "tile8", "tile8-16", "tile8-64", "tile8-128", "tile8-separate", "pair8", "pair8-full", "pair8-match", "scalar4", "vector4", "scalar4-24", "vector4-24", "vector4-w16", "vector4-w32", "vector4-w64", "vector4-w32h16", "vector4-w32h128", "scalar4-w32", "vector4-w16-24", "vector4-w32-24", "vector4-w64-24", "vector4-w32h16-24", "vector4-w32h128-24", "panel4", "panel4-24", "pair8-2x2", "pair8-match-2x2":
	default:
		if (patchWidth(modes[format]) == 0 && !projectionMode(modes[format]) && !batchMode(modes[format]) && !slabMode(modes[format]) && !blockMode(modes[format]) && !sumMode(modes[format])) || version < minimumVersion(format) {
			return nil, "", false
		}
	}
	req, _, ok := x.encode(format, 1)
	return req, format, ok
}
