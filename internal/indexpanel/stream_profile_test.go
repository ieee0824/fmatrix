//go:build !armprobe

package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Read the predictor as signed coefficients, independently of the packing
// masks, table builders and product kernels. Consume the copied triples in
// exactly (row, column) order, repeating a signed ID twice only for +/-2.
func profilePatchTail(t *testing.T, label string, x []int8, m, k int, p *InsidePlan, mode AxisMode, dual bool) map[string]int {
	t.Helper()
	count := make(map[string]int)
	data := p.p.data
	if !p.Encoded() {
		if p.Span() != 0 || p.Corrections() != 0 {
			t.Fatalf("%s: nonempty fallback", label)
		}
		return count
	}
	if len(data) < 4 || data[0] != byte(mode) || p.HasDigits() {
		t.Fatalf("%s: unexpected predictor header", label)
	}
	q := int(binary.LittleEndian.Uint16(data[1:]))
	if q < 2 || q >= m || q != p.Span() || p.WorkLen4() != 0 {
		t.Fatalf("%s: invalid inside span %d", label, q)
	}
	a := (m + q - 1) / q
	lines := make([]int8, (1+a+q)*k)
	upper := make([]bool, k)
	pos := 3
	for i := 0; i <= a+q; i++ {
		if pos >= len(data) {
			t.Fatalf("%s: no length for predictor line %d", label, i)
		}
		n := int(data[pos])
		pos++
		if n > k || pos+n > len(data) {
			t.Fatalf("%s: invalid length %d on line %d", label, n, i)
		}
		line := lines[i*k : (i+1)*k]
		last := -1
		for _, id := range data[pos : pos+n] {
			j := int(id & 127)
			if j >= k || int(id) <= last || line[j] != 0 || i == 0 && id >= 128 {
				t.Fatalf("%s: invalid or repeated ID %#x on line %d", label, id, i)
			}
			last = int(id)
			if i > 0 && i <= a {
				upper[j] = true
			} else if i > a && !dual && upper[j] {
				t.Fatalf("%s: column %d on both axes", label, j)
			}
			if id < 128 {
				line[j] = 1
				count["positive"]++
			} else {
				line[j] = -1
				count["negative"]++
			}
		}
		pos += n
	}
	count["refs"] = count["positive"] + count["negative"]
	tail := bytes.Clone(data[pos:])
	if len(tail)%3 != 0 || 4+a+q+count["refs"]+len(tail) != p.Bytes() {
		t.Fatalf("%s: invalid predictor or patch length", label)
	}
	at := 0
	for r := range m {
		h := (1 + r/q) * k
		l := (1 + a + r%q) * k
		for j, v := range x[r*k : (r+1)*k] {
			y := lines[j] + lines[h+j] + lines[l+j]
			if y < -1 || y > 2 || !dual && (y < 0 || y > 1) {
				t.Fatalf("%s: prediction %d at (%d,%d)", label, y, r, j)
			}
			d, id := v-y, byte(j)
			if d < 0 {
				d, id = -d, id|128
			}
			for ; d > 0; d-- {
				if at+3 > len(tail) || int(binary.LittleEndian.Uint16(tail[at:])) != r || tail[at+2] != id {
					t.Fatalf("%s: triple %d must be row %d, signed ID %#x (actual %d, predicted %d)", label, at/3, r, id, v, y)
				}
				at += 3
			}
		}
	}
	if at != len(tail) || at/3 != p.Corrections() {
		t.Fatalf("%s: expected %d units, got %d bytes, reported %d units", label, at/3, len(tail), p.Corrections())
	}

	// Classify rows from the actual stream. The first delta is measured
	// from row zero. The next deltas are measured from the prior row.
	pairs := make(map[[2]byte]bool)
	prev := 0
	for len(tail) > 0 {
		r := int(binary.LittleEndian.Uint16(tail))
		gap := r - prev
		prev = r
		count["gaps127"] += (gap/127 + 511) / 512
		count["gaps4095"] += gap / 4096
		count["rows"]++
		units, cells := 0, 0
		var plus, minus byte
		signs := 0
		for len(tail) > 0 && int(binary.LittleEndian.Uint16(tail)) == r {
			id := tail[2]
			n := 1
			if len(tail) >= 6 && bytes.Equal(tail[:3], tail[3:6]) {
				n = 2
				count["double"]++
			}
			if id < 128 {
				count["patch_positive"] += n
				plus, signs = id, signs|1
			} else {
				count["patch_negative"] += n
				minus, signs = id, signs|2
			}
			units += n
			cells++
			tail = tail[3*n:]
		}
		count["units"] += units
		count["cells"] += cells
		count["max_units"] = max(count["max_units"], units)
		count["max_cells"] = max(count["max_cells"], cells)
		switch {
		case units == 1:
			count["single"]++
		case units == 2 && cells == 2 && signs == 3:
			count["opposite"]++
			pairs[[2]byte{plus, minus}] = true
		case units == 2 && cells == 2:
			count["same"]++
		default:
			count["large"]++
			if cells == 1 {
				count["solo_double"]++
			}
		}
	}
	count["paired_types"] = len(pairs)
	if count["units"] != at/3 || count["cells"]+count["double"] != count["units"] ||
		count["patch_positive"]+count["patch_negative"] != count["units"] ||
		count["single"]+count["same"]+count["opposite"]+count["large"] != count["rows"] {
		t.Fatalf("%s: inconsistent counts %v", label, count)
	}
	return count
}

// TestStreamPatchProfile writes a CSV only on explicit request. Relative
// output paths are anchored at the repository root. A fallback has no
// predictor or patch stream, so its distribution fields are all zero.
func TestStreamPatchProfile(t *testing.T) {
	out := os.Getenv("FMATRIX_PATCH_PROFILE")
	if out == "" {
		t.Skip("optional patch stream profile")
	}
	root := filepath.Join("..", "..")
	if !filepath.IsAbs(out) {
		out = filepath.Join(root, out)
	}
	src, err := os.ReadFile(filepath.Join(root, "results/row-order/categorical/cartesian/dual/profiles.csv"))
	if err != nil {
		t.Fatal(err)
	}
	archive, err := csv.NewReader(bytes.NewReader(src)).ReadAll()
	if err != nil || len(archive) != 61 {
		t.Fatal("dual corpus", err, len(archive))
	}
	index := make(map[string]int)
	for i, name := range archive[0] {
		index[name] = i
	}
	fields := []string{
		"case", "method", "m", "k", "encoded", "span", "left", "refs", "positive", "negative",
		"units", "cells", "rows", "single", "opposite", "same", "large", "double", "paired_types",
		"gaps127", "gaps4095", "patch_positive", "patch_negative", "solo_double", "max_cells", "max_units",
	}
	output := [][]string{fields}
	seen := make(map[string]bool)
	for _, record := range archive[1:] {
		field := func(key string) string {
			i, ok := index[key]
			if !ok {
				t.Fatalf("missing column %s", key)
			}
			return record[i]
		}
		number := func(key string) int {
			n, err := strconv.Atoi(field(key))
			if err != nil {
				t.Fatal(key, err)
			}
			return n
		}
		name := field("case")
		m, k := number("m"), number("k")
		if name == "" || seen[name] || m < 1 || m > 65535 || k < 1 || k > 128 || number("n") != 4 {
			t.Fatalf("invalid case %q, m=%d k=%d", name, m, k)
		}
		seen[name] = true
		data, err := os.ReadFile(filepath.Join(root, "build/row-groups-inputs", name+".pmm1"))
		if err != nil {
			t.Fatal(err)
		}
		// As in tools/factor_inputs.py, hash only unpadded input bytes.
		right := 64 + (m*k+31)&^31
		word := func(i int) int { return int(binary.LittleEndian.Uint32(data[i:])) }
		if len(data) < right+4*k || string(data[:4]) != "PMM1" || word(4) != len(data) || word(8) != 1 ||
			word(32) != len(data)-32 || word(36) != m || word(40) != k || word(44) != 4 {
			t.Fatal(name, "invalid PMM1")
		}
		hash := sha256.New()
		hash.Write(data[64 : 64+m*k])
		hash.Write(data[right : right+4*k])
		if hex.EncodeToString(hash.Sum(nil)) != field("inputs") {
			t.Fatal(name, "input digest mismatch")
		}
		x := make([]int8, m*k)
		for i := range x {
			if data[64+i] > 1 {
				t.Fatal(name, "nonbinary cell", i)
			}
			x[i] = int8(data[64+i])
		}
		for _, method := range []struct {
			key  string
			mode AxisMode
			dual bool
		}{
			{"left-r", AxisMin, false}, {"left-work", AxisWork, false},
			{"dual-i", AxisMin, true}, {"dual-i-work", AxisWork, true},
		} {
			pack := PackLeftGuarded
			if method.dual {
				pack = PackDualInside
			}
			label := name + "/" + method.key
			p, err := pack(x, m, k, method.mode)
			if err != nil {
				t.Fatal(label, err)
			}
			count := profilePatchTail(t, label, x, m, k, p, method.mode, method.dual)
			count["m"], count["k"] = m, k
			count["span"], count["left"] = p.Span(), p.Bytes()
			if p.Encoded() {
				count["encoded"] = 1
			}
			for key, value := range map[string]int{
				"encoded": count["encoded"], "span": p.Span(), "left": p.Bytes(),
				"work": 4 * p.WorkLen4(), "corrected": count["units"],
			} {
				if want := number(method.key + "_" + key); want != value {
					t.Fatalf("%s: %s=%d, archive has %d", label, key, value, want)
				}
			}
			row := []string{name, method.key}
			for _, key := range fields[2:] {
				row = append(row, strconv.Itoa(count[key]))
			}
			output = append(output, row)
		}
	}
	var buf bytes.Buffer
	if err := csv.NewWriter(&buf).WriteAll(output); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %d verified patch profiles to %s", len(output)-1, out)
}
