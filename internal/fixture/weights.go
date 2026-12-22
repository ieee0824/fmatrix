package fixture

import (
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

//go:embed weight_samples.json
var samples []byte

type sample struct {
	Columns int    `json:"columns"`
	Bytes   int    `json:"bytes"`
	Hash    string `json:"sha256"`
}

// WeightSample reads k leading columns of the first 384 rows of a
// pinned public BF16 slice. Labels must exist in the embedded manifest.
func WeightSample(name string, k int) ([]float32, error) {
	var manifest map[string]sample
	if err := json.Unmarshal(samples, &manifest); err != nil {
		return nil, err
	}
	v, ok := manifest[name]
	if !ok || k < 1 || k > v.Columns || v.Bytes != 384*v.Columns*2 {
		return nil, errors.New("unknown public tensor or unsupported shape")
	}
	data, err := os.ReadFile(filepath.Join("build", "weight-samples", name+".bf16"))
	if err != nil {
		return nil, fmt.Errorf("run python3 tools/fetch_weight_samples.py: %w", err)
	}
	if len(data) != v.Bytes || fmt.Sprintf("%x", sha256.Sum256(data)) != v.Hash {
		return nil, errors.New("wrong public BF16 sample")
	}
	x := make([]float32, 384*k)
	for i := range 384 {
		for j := range k {
			p := 2 * (i*v.Columns + j)
			x[i*k+j] = math.Float32frombits(uint32(binary.LittleEndian.Uint16(data[p:p+2])) << 16)
		}
	}
	return x, nil
}

// Group4 uses the same FP32 peak, division and ties-to-even rule as
// the project's symmetric four-bit projection. A group never spans
// rows. The last group in a row can be shorter than group.
func Group4(w []float32, m, k, group int) ([]int8, []float32, error) {
	if m <= 0 || k <= 0 || group <= 0 || group > k || len(w)/k != m || len(w)%k != 0 {
		return nil, nil, errors.New("invalid group dimensions")
	}
	n := 1 + (k-1)/group
	out := make([]int8, len(w))
	scale := make([]float32, m*n)
	for i := range m {
		for g := range n {
			start := i*k + g*group
			end := start + min(group, k-g*group)
			var peak float32
			for _, v := range w[start:end] {
				peak = max(peak, v, -v)
			}
			s := peak / 7
			if peak == 0 {
				continue
			}
			if s == 0 || math.IsInf(float64(s), 0) || math.IsNaN(float64(s)) {
				return nil, nil, errors.New("invalid group scale")
			}
			scale[i*n+g] = s
			for j, v := range w[start:end] {
				q := math.RoundToEven(float64(v / s))
				if q > 7 || q < -7 {
					return nil, nil, errors.New("digit out of range")
				}
				out[start+j] = int8(q)
			}
		}
	}
	return out, scale, nil
}
