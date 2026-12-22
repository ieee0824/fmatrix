package wm

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
)

// Same public schema, deliberately synthetic weights. No user data needed.
func sample(t *testing.T) ([]byte, []byte) {
	t.Helper()
	var alphabet []rune
	for i := range 4096 {
		alphabet = append(alphabet, rune(0x4e00+i))
	}
	meta, _ := json.Marshal(map[string]string{"Loop": "W2", "Mode": "A", "QueryLoRA": "second-qv", "Alphabet": string(alphabet)})
	fields := map[string]any{}
	raw := make([]byte, 0, 4*Parameters)
	for _, key := range sortedKeys(shapes()) {
		dims := shapes()[key]
		begin := len(raw)
		n := 1
		for _, d := range dims {
			n *= d
		}
		for i := range n {
			raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(float32((i+begin)%53-26)/128))
		}
		fields[key] = map[string]any{"dtype": "F32", "shape": dims, "data_offsets": []int{begin, len(raw)}}
	}
	h, _ := json.Marshal(fields)
	return meta, append(append(binary.LittleEndian.AppendUint64(nil, uint64(len(h))), h...), raw...)
}
func sortedKeys(x map[string][]int) []string {
	var keys []string
	for k := range x {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func TestWMProtocol(t *testing.T) {
	a, b := sample(t)
	p, e := parse(a, b)
	if e != nil {
		t.Fatal(e)
	}
	const sampleText = "一万0あ☃"
	ids := p.Encode(sampleText)
	r, err := p.Decode(ids)
	if err != nil || string(r) != sampleText || ids[0] != 256 || ids[2] != '0' {
		t.Fatal(ids)
	}
	for method, size := range map[string]int{"fp32": 3997968, "scalar": 3997968, "w8": 1067152, "w8-dual": 1067152, "w4": 572560, "w4g32": 659472, "w8g32": 1154064} {
		for _, suffix := range []string{"", "/original"} {
			profile, err := Select(method + suffix)
			if err != nil {
				t.Fatal(err)
			}
			z, e := p.Build(profile)
			if e != nil || z.Bytes() != size {
				t.Fatal(method, e, z.Bytes(), size)
			}
			q, e := z.Request(ids, 64)
			if e != nil || len(q) != Header+RotationBytes+size+len(ids)*4 {
				t.Fatal(e)
			}
			if binary.LittleEndian.Uint32(q[24:]) != Magic || binary.LittleEndian.Uint32(q[28:]) != uint32(size) {
				t.Fatal("header")
			}
			for _, s := range []int{0, 1, 65} {
				if _, err := z.Request(ids, s); err == nil {
					t.Fatal("steps", s)
				}
			}
			if _, err := z.Request([]uint32{Vocab}, 1); err == nil {
				t.Fatal("id")
			}
		}
	}
	if _, e := Select("w8/unknown"); e == nil {
		t.Fatal("bad profile")
	}
	if _, e := parse([]byte(strings.Replace(string(a), "second-qv", "none", 1)), b); e == nil {
		t.Fatal("metadata")
	}
	for _, x := range [][]byte{nil, b[:8], b[:len(b)-4], append(slices.Clone(b), 0, 0, 0, 0)} {
		if _, e := parse(a, x); e == nil {
			t.Fatal("bad size")
		}
	}
	binary.LittleEndian.PutUint32(b[len(b)-4:], 0x7f800000)
	if _, e := parse(a, b); e == nil {
		t.Fatal("infinite weight")
	}
}
func TestLocalCheckpoint(t *testing.T) {
	prefix := os.Getenv("FMATRIX_TEST_W2")
	if prefix == "" {
		t.Skip("optional W2 tensor validation")
	}
	p, e := Load(prefix)
	if e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"fp32", "w8", "w4", "mixed"} {
		v, _ := Select(name)
		z, e := p.Build(v)
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("%s %d bytes", name, z.Bytes())
	}
}

func TestDecodeSchedules(t *testing.T) {
	for name, flags := range map[string]uint32{
		"w8": Optimized, "w8/table": Optimized | Table, "w8/tiles": Optimized | Tiles,
		"w8/both": Optimized | Table | Tiles, "w8/tail": Optimized | Tail, "w8/decode": Decode,
	} {
		p, e := Select(name)
		if e != nil || p.Flags != flags || p.Kernel[Embedding] != 97 {
			t.Fatal(name, e, p)
		}
	}
	for _, bad := range []string{"w8/table/tiles", "w8/tile", "w8/both/tail"} {
		if _, e := Select(bad); e == nil {
			t.Fatal(bad)
		}
	}
}

func TestStreamSchedule(t *testing.T) {
	for name, id := range map[string]uint32{"w8/stream": 108, "w4/stream": 109, "w8-16/stream": 105, "w4-16/stream": 106, "w8-16/wide": 107, "w8-fit16/wide": 107, "w4-fit/stream": 109} {
		p, err := Select(name)
		if err != nil || p.Flags != Decode {
			t.Fatal(name, p, err)
		}
		for _, op := range p.Kernel {
			if op != id || layout(op) == 0 {
				t.Fatal(name, op)
			}
		}
	}
	for _, bad := range []string{"w8/wide", "w4/wide", "w4g32/stream", "fp32/stream", "mixed/stream", "w8-pair/stream"} {
		if _, err := Select(bad); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestHistorySchedules(t *testing.T) {
	a, b := sample(t)
	p, e := parse(a, b)
	if e != nil {
		t.Fatal(e)
	}
	for name, extra := range map[string]uint32{"half": Half, "front": Front, "route": Route, "routed": Front | Route, "shared": Half | Front | Route} {
		v, e := Select("w8-16/" + name)
		if e != nil || v.Flags != Decode|extra {
			t.Fatal(name, v, e)
		}
		z, e := p.Build(v)
		if e != nil || z.Bytes() != 1067152 {
			t.Fatal(name, e)
		}
		req, e := z.Request([]uint32{42}, 1)
		if e != nil || binary.LittleEndian.Uint32(req[8:]) != v.Flags {
			t.Fatal(name, e)
		}
	}
	for _, flags := range []uint32{Half, Optimized | Half, Schedules + 1} {
		if _, err := p.Build(Profile{Flags: flags}); err == nil {
			t.Fatal("invalid schedule", flags)
		}
	}
}

func TestCombinedSchedule(t *testing.T) {
	for name, id := range map[string]uint32{"w8-16/shared+wide": 107, "w4-fit16/routed+stream": 106, "w6-16/shared+linear": 111, "w6-fit16/shared+twice": 115} {
		p, e := Select(name)
		if e != nil || p.Flags&(Front|Route|Decode) != Front|Route|Decode || p.Kernel[Embedding] != id {
			t.Fatal(name, p, e)
		}
	}
	for _, bad := range []string{"w8-16/route+", "w4-16/shared+wide", "w8/shared+wide+stream", "w8/trim+stream", "w6-16/shared+stream"} {
		if _, err := Select(bad); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestMinimumVersion(t *testing.T) {
	cases := map[string]uint32{"fp32": 33, "w8/decode": 36, "w8-16": 38, "w8-16/wide": 39, "w8-16/shared+wide": 40, "w6-16/shared+twice": 41, "w6-fit16/routed+duo": 43, "w4-fit16/shared+line": 43, "w6-16/literalduo": 43, "fp32/math": 44, "w4-16/mathfull+line": 44, "w8-16/reciprocal+wide": 44, "w6-16/quartic+duo": 44}
	for k, v := range cases {
		p, e := Select(k)
		if e != nil || p.MinimumVersion() != v {
			t.Fatal(k, p, e)
		}
	}
	for _, bad := range []string{"w6-16/line", "w4-16/duo", "w4/line", "w6-16/shared+literal+duo", "fp32/duo"} {
		if _, err := Select(bad); err == nil {
			t.Fatal(bad)
		}
	}
}
