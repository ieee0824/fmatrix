// Package wm packs the Pixel A W2 / second-qv checkpoint for FMatrix.
// It has no build dependency on the training project or a GPU library.
package wm

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	Width      = 96
	Inner      = 320
	Vocab      = 4352
	Head       = 8
	KV         = 48
	Layers     = 5
	Length     = 64
	Parameters = 999492
	Tensors    = 66
)

type Checkpoint struct {
	data     map[string][]float32
	alphabet []rune
	index    map[rune]uint32
	Digest   [32]byte
	Metadata [32]byte
}

func shapes() map[string][]int {
	s := map[string][]int{
		"boundary": {2, 2, 1, 6, 1, 8}, "embed.weight": {Vocab, Width}, "final.weight": {Width},
		"kn.0.weight": {Head}, "kn.1.weight": {Head},
	}
	for i := range Layers {
		prefix := fmt.Sprintf("layers.%d.", i)
		rank := 1
		if i == 4 {
			rank = 2
		}
		for k, dims := range map[string][]int{
			"att": {Width}, "ff": {Width}, "q": {Width, Width}, "out": {Width, Width},
			"up": {Inner, Width}, "gate": {Inner, Width}, "down": {Width, Inner},
			"qa": {rank, Width}, "qb": {Width, rank},
		} {
			s[prefix+k+".weight"] = dims
		}
	}
	for _, mix := range []string{"kmix.", "vmix."} {
		s[mix+"pre.weight"] = []int{Width}
		s[mix+"post.weight"] = []int{Width}
		s[mix+"router.weight"] = []int{10, 3 * Width}
		s[mix+"router.bias"] = []int{10}
		for j := range 2 {
			prefix := fmt.Sprintf("%sproj.%d.", mix, j)
			s[prefix+"weight"] = []int{KV, Width}
			if mix == "vmix." {
				s[prefix+"a.weight"] = []int{6, Width}
				s[prefix+"b.weight"] = []int{KV, 6}
			}
		}
	}
	return s
}

func read(path string, maxSize int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxSize {
		return nil, fmt.Errorf("wrong checkpoint file type or size")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != st.Size() {
		return nil, fmt.Errorf("file changed while loading")
	}
	return data, nil
}

// Load reads just the two files at prefix. Training state, corpora and
// evaluation logs are never needed.
func Load(prefix string) (*Checkpoint, error) {
	if prefix == "" {
		return nil, fmt.Errorf("supply -checkpoint with a Pixel W2 prefix")
	}
	prefix = strings.TrimSuffix(prefix, ".safetensors")
	raw, err := read(prefix+".json", 1<<20)
	if err != nil {
		return nil, err
	}
	weights, err := read(prefix+".safetensors", (1<<20)+8+4*Parameters)
	if err != nil {
		return nil, err
	}
	return parse(raw, weights)
}

func parse(meta, src []byte) (*Checkpoint, error) {
	var info struct {
		Loop, QueryLoRA, Mode, Alphabet string
		FFNWidth                        int
	}
	if !utf8.Valid(meta) || json.Unmarshal(meta, &info) != nil || info.Loop != "W2" || info.Mode != "A" ||
		info.QueryLoRA != "second-qv" || (info.FFNWidth != 0 && info.FFNWidth != Inner) ||
		utf8.RuneCountInString(info.Alphabet) != Vocab-256 {
		return nil, fmt.Errorf("need Pixel A with loop W2, second-qv, 4,096 characters and width 320")
	}
	p := &Checkpoint{alphabet: []rune(info.Alphabet), index: make(map[rune]uint32, Vocab-256), data: map[string][]float32{}}
	for i, c := range p.alphabet {
		if _, ok := p.index[c]; ok {
			return nil, fmt.Errorf("duplicate character in alphabet")
		}
		p.index[c] = uint32(i + 256)
	}
	le := binary.LittleEndian
	if len(src) < 8 || le.Uint64(src) > 1<<20 || le.Uint64(src) > uint64(len(src)-8) {
		return nil, fmt.Errorf("invalid safetensors header")
	}
	end := 8 + int(le.Uint64(src))
	data := src[end:]
	if len(data) != 4*Parameters || !utf8.Valid(src[8:end]) {
		return nil, fmt.Errorf("unexpected checkpoint size")
	}
	expected := shapes()
	dec := json.NewDecoder(bytes.NewReader(src[8:end]))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, fmt.Errorf("expected tensor dictionary")
	}
	seen := map[string]bool{}
	spans := make([][2]int, 0, Tensors)
	for dec.More() {
		name, err := dec.Token()
		key, ok := name.(string)
		if err != nil || !ok || seen[key] {
			return nil, fmt.Errorf("invalid or duplicate tensor key")
		}
		seen[key] = true
		if key == "__metadata__" {
			var extra map[string]string
			if err := dec.Decode(&extra); err != nil {
				return nil, err
			}
			continue
		}
		shape, ok := expected[key]
		var t struct {
			Dtype string
			Shape []int
			Range []int `json:"data_offsets"`
		}
		if !ok || dec.Decode(&t) != nil || t.Dtype != "F32" || !slices.Equal(t.Shape, shape) || len(t.Range) != 2 {
			return nil, fmt.Errorf("unexpected F32 tensor or shape %.64q", key)
		}
		lo, hi := t.Range[0], t.Range[1]
		n := 1
		for _, d := range shape {
			n *= d
		}
		if lo < 0 || hi > len(data) || lo > hi || lo%4 != 0 || hi-lo != 4*n {
			return nil, fmt.Errorf("invalid tensor extent %s", key)
		}
		spans = append(spans, [2]int{lo, hi})
		a := make([]float32, n)
		for j := range a {
			b := le.Uint32(data[lo+4*j:])
			abs := b & 0x7fffffff
			if abs >= 0x7f800000 || (abs > 0 && abs < 0x00800000) {
				return nil, fmt.Errorf("invalid FP32 weight in %s", key)
			}
			a[j] = math.Float32frombits(b)
		}
		p.data[key] = a
	}
	if t, err := dec.Token(); err != nil || t != json.Delim('}') || len(p.data) != Tensors {
		return nil, fmt.Errorf("incomplete tensor set")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing header data")
	}
	slices.SortFunc(spans, func(a, b [2]int) int { return a[0] - b[0] })
	pos := 0
	for _, span := range spans {
		if span[0] != pos {
			return nil, fmt.Errorf("overlapping tensors or gap")
		}
		pos = span[1]
	}
	if pos != len(data) {
		return nil, fmt.Errorf("trailing weight data")
	}
	p.Digest = sha256.Sum256(src)
	p.Metadata = sha256.Sum256(meta)
	return p, nil
}

// Encode preserves dictionary characters as a single token and uses the
// byte alphabet for everything else. Bytes can split an unlisted character.
func (p *Checkpoint) Encode(text string) []uint32 {
	out := make([]uint32, 0, len(text))
	for len(text) > 0 {
		c, n := utf8.DecodeRuneInString(text)
		if v, ok := p.index[c]; ok {
			out = append(out, v)
		} else {
			for j := 0; j < n; j++ {
				out = append(out, uint32(text[j]))
			}
		}
		text = text[n:]
	}
	return out
}

func (p *Checkpoint) Decode(ids []uint32) ([]byte, error) {
	var b []byte
	for _, id := range ids {
		if id < 256 {
			b = append(b, byte(id))
		} else if id < Vocab {
			b = utf8.AppendRune(b, p.alphabet[id-256])
		} else {
			return nil, fmt.Errorf("invalid token %d", id)
		}
	}
	return b, nil
}
