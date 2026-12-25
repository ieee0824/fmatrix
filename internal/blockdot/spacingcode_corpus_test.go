//go:build chainbench

package blockdot

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Opt-in fixture audit. Inputs and expected answers must match the
// archived QEMU controls. The small report contains no matrix values.
func TestSpacingCorpus(t *testing.T) {
	action := os.Getenv("FMATRIX_SPACING")
	if action == "" {
		t.Skip("set FMATRIX_SPACING=check after generating PMM1 fixtures")
	}
	if action != "check" && action != "write" {
		t.Fatal("expected check or write")
	}
	root := filepath.Join("..", "..")
	open, err := os.Open(filepath.Join(root, "results", "chain-factors", "summary.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer open.Close()
	rows, err := csv.NewReader(open).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	col := map[string]int{}
	for i, v := range rows[0] {
		col[v] = i
	}
	var output bytes.Buffer
	out := csv.NewWriter(&output)
	header := []string{"suite", "case", "m", "k", "records", "octets", "control_groups", "control_B"}
	for _, name := range []string{"span390", "span1030"} {
		for _, value := range []string{"groups", "wide", "patterns", "retained_B"} {
			header = append(header, name+"_"+value)
		}
	}
	header = append(header, "overflow", "choice", "retained_B", "saved_B", "lookup_B", "extra_read_B")
	if err = out.Write(header); err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	for _, r := range rows[1:] {
		at := func(k string) string { return r[col[k]] }
		num := func(k string) int {
			v, err := strconv.Atoi(at(k))
			if err != nil {
				t.Fatal(k, err)
			}
			return v
		}
		if at("method") != "right-paired-8" {
			continue
		}
		name := at("case")
		if seen[name] || filepath.Base(name) != name {
			t.Fatal("case", name)
		}
		seen[name] = true
		raw, err := os.ReadFile(filepath.Join(root, "build", "factor-inputs", name+".pmm1"))
		if err != nil {
			t.Fatal(err)
		}
		word := func(i int) int { return int(binary.LittleEndian.Uint32(raw[4*i:])) }
		m, k := num("m"), num("k")
		if len(raw) < 64 || word(0) != 0x314d4d50 || word(1) != len(raw) || word(2) != 1 || word(3) != 0 ||
			word(8) != len(raw)-32 || word(9) != m || word(10) != k || word(11) != 4 || word(12) != 0 {
			t.Fatal(name, "header")
		}
		b0 := 64 + (m*k+31)&^31
		end := b0 + (k*4+31)&^31
		if end+((m*16+31)&^31) != len(raw) {
			t.Fatal(name, "size")
		}
		a, b, want := make([]int8, m*k), make([]int8, 4*k), make([]int32, m*4)
		ha := sha256.New()
		ha.Write(raw[64 : 64+len(a)])
		ha.Write(raw[b0 : b0+len(b)])
		if fmt.Sprintf("%x", ha.Sum(nil)) != at("inputs") || fmt.Sprintf("%x", sha256.Sum256(raw[end:end+m*16])) != at("answer") {
			t.Fatal(name, "fixture digest")
		}
		for i := range a {
			a[i] = int8(raw[64+i])
		}
		for i := range b {
			b[i] = int8(raw[b0+i])
		}
		for i := range want {
			want[i] = int32(word(end/4 + i))
		}
		q := spacingPlans(t, a, b, m, k, want)
		c := q[0].Stats()
		if c.Records != num("records") || c.Octets != num("octets") || c.Groups != num("groups") || q[0].Bytes() != num("retained_B") {
			t.Fatal(name, "changed control", c, q[0].Bytes())
		}
		result := []string{at("suite"), name, at("m"), at("k"), at("records"), at("octets"), at("groups"), at("retained_B")}
		for _, mode := range []int{Spacing390, Spacing1030} {
			x := q[mode].Stats()
			result = append(result, strconv.Itoa(x.Groups), strconv.Itoa(x.Wide), strconv.Itoa(x.Patterns), strconv.Itoa(q[mode].Bytes()))
		}
		chosen := q[3].Stats()
		extra := 4 * (chosen.Wide - chosen.Groups + c.Groups)
		if extra < 0 {
			t.Fatal(name, "negative read bound")
		}
		result = append(result, strconv.FormatBool(q[2].Stats().Overflow), []string{"control", "390", "1030"}[chosen.Mode],
			strconv.Itoa(q[3].Bytes()), strconv.Itoa(q[0].Bytes()-q[3].Bytes()), strconv.Itoa(4*chosen.Wide), strconv.Itoa(extra))
		if err = out.Write(result); err != nil {
			t.Fatal(err)
		}
	}
	out.Flush()
	if out.Error() != nil || len(seen) != 82 {
		t.Fatal(out.Error(), len(seen))
	}
	path := filepath.Join(root, "results", "spacingcode", "sizes.csv")
	if action == "write" {
		if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, output.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
		return
	}
	prev, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(prev, output.Bytes()) {
		t.Fatal(err, "stale report")
	}
}
