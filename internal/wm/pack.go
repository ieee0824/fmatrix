package wm

import (
	"encoding/binary"
	fm "fmatrix"
	"fmt"
	"math"
	"slices"
	"strings"
)

const (
	Operation     = 110
	Magic         = 0x31574d46
	Header        = 64
	RotationBytes = 4 * Length * Head
	Trim          = 1
	ReuseQuery    = 2
	Combine       = 4
	ShareNorm     = 8
	Optimized     = Trim | ReuseQuery | Combine | ShareNorm
	Table         = 16
	Tiles         = 32
	Tail          = 64
	Decode        = Optimized | Table | Tiles | Tail
	Half          = 128
	Front         = 256
	Route         = 512
	Quartic       = 1024
	Reciprocal    = 2048
	Shared        = Decode | Half | Front | Route
	Schedules     = Shared | Quartic | Reciprocal
)
const (
	Embedding = iota
	Query
	Output
	Expand
	Contract
	Memory
	Kinds
)
const Raw = -1

type Profile struct {
	Kernel    [Kinds]uint32
	Flags     uint32
	Fit       bool
	BothSigns bool
}

// A suffix names an evaluation schedule. Layout and arithmetic precision
// are explicitly selected and are never inferred from the checkpoint.
func Select(name string) (Profile, error) {
	method, schedule, _ := strings.Cut(name, "/")
	base, kernel, combined := strings.Cut(schedule, "+")
	if combined {
		if !slices.Contains([]string{"routed", "shared", "quartic", "reciprocal", "math", "mathfull"}, base) || kernel != "stream" && kernel != "wide" && !slices.Contains([]string{"twice", "linear", "literal", "duo", "literalduo", "line"}, kernel) {
			return Profile{}, fmt.Errorf("unknown combined schedule %q", schedule)
		}
		schedule = base
	}
	p := Profile{Flags: Optimized}
	switch schedule {
	case "", "fast":
	case "table":
		p.Flags |= Table
	case "tiles":
		p.Flags |= Tiles
	case "both":
		p.Flags |= Table | Tiles
	case "tail":
		p.Flags |= Tail
	case "decode", "stream", "wide", "linear", "twice", "literal", "duo", "literalduo", "line":
		p.Flags = Decode
	case "route":
		p.Flags = Decode | Route
	case "front":
		p.Flags = Decode | Front
	case "half":
		p.Flags = Decode | Half
	case "routed":
		p.Flags = Decode | Route | Front
	case "shared":
		p.Flags = Shared
	case "quartic":
		p.Flags = Shared | Quartic
	case "reciprocal":
		p.Flags = Shared | Reciprocal
	case "math":
		p.Flags = Shared | Quartic | Reciprocal
	case "mathfull":
		p.Flags = Shared&^Half | Quartic | Reciprocal
	case "original":
		p.Flags = 0
	case "trim":
		p.Flags = Trim
	case "reuse":
		p.Flags = Trim | ReuseQuery
	case "pair":
		p.Flags = Trim | ReuseQuery | Combine
	default:
		return Profile{}, fmt.Errorf("unknown schedule %q", schedule)
	}
	if combined {
		schedule = kernel
	}
	switch method {
	case "w4-l2":
		p.Fit = true
		method = "w4"
	case "w8-fit", "w4-fit", "w4g32-fit":
		p.Fit, p.BothSigns = true, true
		method = strings.TrimSuffix(method, "-fit")
	case "w4-fit16", "w8-fit16", "w6-fit16":
		p.Fit, p.BothSigns = true, true
		method = strings.TrimSuffix(method, "-fit16") + "-16"
	}
	id, ok := map[string]uint32{"scalar": 0, "fp32": 91, "fp32-nohint": 90,
		"w8-dual": 95, "w8-pair": 96, "w8": 97, "w4-pair": 99, "w4": 100,
		"w4g32": 101, "w8g32": 102, "mixed": 97, "w8-16": 103, "w4-16": 104, "w6-16": 114}[method]
	if !ok {
		return Profile{}, fmt.Errorf("unknown profile %q", method)
	}
	if code, ok := map[string]uint32{"linear": 111, "twice": 115, "literal": 116, "duo": 117, "literalduo": 118}[schedule]; ok {
		if id != 114 {
			return Profile{}, fmt.Errorf("kernel %s requires W6A16", schedule)
		}
		id = code
	} else if schedule == "line" {
		if id != 104 {
			return Profile{}, fmt.Errorf("line requires W4A16")
		}
		id = 119
	} else if schedule == "stream" {
		x, ok := map[uint32]uint32{97: 108, 100: 109, 103: 105, 104: 106}[id]
		if !ok || method == "mixed" {
			return Profile{}, fmt.Errorf("stream requires row-scaled w8 or w4")
		}
		id = x
	} else if schedule == "wide" {
		if id != 103 {
			return Profile{}, fmt.Errorf("wide requires w8 and 16-bit activations")
		}
		id = 107
	}
	for i := range p.Kernel {
		p.Kernel[i] = id
	}
	if method == "mixed" {
		p.Kernel[Expand], p.Kernel[Contract] = 100, 100
	}
	return p, nil
}

// MinimumVersion covers all matrices, including mixed precision.
func (p Profile) MinimumVersion() uint32 {
	v := uint32(33)
	if p.Flags&^Optimized != 0 {
		v = 36
	}
	if p.Flags&^Decode != 0 {
		v = 40
	}
	if p.Flags&^Shared != 0 {
		v = 44
	}
	for _, id := range p.Kernel {
		switch {
		case id >= 116:
			v = max(v, 43)
		case id >= 111:
			v = max(v, 41)
		case id >= 105:
			v = max(v, 39)
		case id >= 103:
			v = max(v, 38)
		}
	}
	return v
}

func layout(id uint32) fm.ProjectionLayout {
	switch id {
	case 90, 91, 93:
		return fm.FP32x8
	case 92:
		return fm.FP32x16
	case 94, 95:
		return fm.Q8Row
	case 96, 97, 103, 105, 107, 108:
		return fm.Q8Pair
	case 98:
		return fm.Q4Row
	case 99, 100, 104, 106, 109, 119:
		return fm.Q4Pair
	case 101:
		return fm.Q4Pair32
	case 102:
		return fm.Q8Pair32
	case 116:
		return fm.Q6Literal
	case 117:
		return fm.Q6RotatePair
	case 118:
		return fm.Q6LiteralPair
	case 111:
		return fm.Q6Linear
	case 112, 113, 114, 115:
		return fm.Q6Rotate
	}
	return 0
}

type Packed struct {
	Profile Profile
	weights []byte
}

func (z *Packed) Bytes() int { return len(z.weights) }

func addFloats(out []byte, w []float32) []byte {
	for _, v := range w {
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(v))
	}
	return out
}

// Build stores only one representation for each tensor. The shared
// embedding comes first; the firmware reads the exact same bytes both ways.
func (p *Checkpoint) Build(profile Profile) (*Packed, error) {
	if profile.Flags&^Schedules != 0 || (profile.Flags&(Half|Quartic|Reciprocal) != 0 && profile.Flags&Tiles == 0) {
		return nil, fmt.Errorf("invalid schedule flags")
	}
	for _, id := range profile.Kernel {
		if id != 0 && layout(id) == 0 {
			return nil, fmt.Errorf("unsupported projection %d", id)
		}
	}
	var data []byte
	count := 0
	var err error
	emit := func(kind, k int, names ...string) {
		if err != nil {
			return
		}
		var vals []float32
		if len(names) == 1 {
			vals = p.data[names[0]]
		} else {
			vals = slices.Concat(p.data[names[0]], p.data[names[1]])
		}
		if len(vals) == 0 {
			err = fmt.Errorf("missing %s", names[0])
			return
		}
		count += len(vals)
		if kind == Raw || profile.Kernel[kind] == 0 {
			data = addFloats(data, vals)
			return
		}
		var q *fm.Projection
		var ok bool
		if profile.Fit {
			q, ok = fm.PackProjectionL2(vals, len(vals)/k, k, layout(profile.Kernel[kind]), profile.BothSigns)
		} else {
			q, ok = fm.PackProjection(vals, len(vals)/k, k, layout(profile.Kernel[kind]))
		}
		if !ok {
			err = fmt.Errorf("cannot encode %s", names[0])
			return
		}
		data = q.AppendTo(data)
	}
	raw := func(names ...string) {
		for _, name := range names {
			emit(Raw, 0, name)
		}
	}
	emit(Embedding, Width, "embed.weight")
	raw("boundary", "final.weight", "kn.0.weight", "kn.1.weight")
	for i := range Layers {
		key := func(s string) string { return fmt.Sprintf("layers.%d.%s.weight", i, s) }
		raw(key("att"), key("ff"))
		emit(Query, Width, key("q"))
		raw(key("qa"), key("qb"))
		emit(Output, Width, key("out"))
		if profile.Flags&Combine != 0 {
			emit(Expand, Width, key("up"), key("gate"))
		} else {
			emit(Expand, Width, key("up"))
			emit(Expand, Width, key("gate"))
		}
		emit(Contract, Inner, key("down"))
	}
	for _, prefix := range []string{"kmix.", "vmix."} {
		raw(prefix+"pre.weight", prefix+"post.weight")
		if profile.Flags&Route == 0 {
			raw(prefix + "router.weight")
		} else {
			// Eight output lanes, then two ordinary router rows.
			const cols = 3 * Width
			v := p.data[prefix+"router.weight"]
			if len(v) != 10*cols {
				return nil, fmt.Errorf("bad %srouter dimensions", prefix)
			}
			proj, ok := fm.PackProjection(v[:8*cols], 8, cols, fm.FP32x8)
			if !ok {
				return nil, fmt.Errorf("router layout")
			}
			data = addFloats(proj.AppendTo(data), v[8*cols:])
			count += len(v)
		}
		raw(prefix + "router.bias")
		for i := range 2 {
			stem := fmt.Sprintf("%sproj.%d.", prefix, i)
			emit(Memory, Width, stem+"weight")
			if prefix == "vmix." {
				raw(stem+"a.weight", stem+"b.weight")
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if count != Parameters {
		return nil, fmt.Errorf("encoded %d parameters", count)
	}
	return &Packed{profile, data}, nil
}

// Request generates len(ids) teacher-forced inputs followed by additional
// greedy inputs, up to steps positions. Prefix is nonempty. The response
// includes every logit and argmax, even on the final position.
func (z *Packed) Request(ids []uint32, steps int) ([]byte, error) {
	if steps < 1 || steps > Length || len(ids) < 1 || len(ids) > steps {
		return nil, fmt.Errorf("need 1..64 steps with a nonempty prefix")
	}
	b := make([]byte, 0, Header+RotationBytes+len(z.weights)+4*len(ids))
	for _, v := range []uint32{Operation, uint32(steps), z.Profile.Flags, uint32(len(ids)), 1, 0, Magic, uint32(len(z.weights))} {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	for _, v := range z.Profile.Kernel {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	b = append(b, make([]byte, Header-len(b))...)
	b = append(b, z.weights...)
	for pos := range Length {
		for j := 0; j < Head; j += 2 {
			s, c := math.Sincos(float64(pos) * math.Pow(10000, -float64(j)/Head))
			b = addFloats(b, []float32{float32(c), float32(s)})
		}
	}
	for _, id := range ids {
		if id >= Vocab {
			return nil, fmt.Errorf("token out of range")
		}
		b = binary.LittleEndian.AppendUint32(b, id)
	}
	return b, nil
}
