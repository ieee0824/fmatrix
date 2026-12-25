//go:build chainbench

package blockdot

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// A cheaper ablation: run exactly one greedy walk and do not change
// any of its ordinary groups when testing the long window.
func inlineGreedyExtra(x []uint32, reverse bool) int {
	var ring [8]uint32
	n := 0
	for len(x) > 0 {
		var p uint32
		if reverse {
			end := len(x)
			if end >= 8 && inlineFits(x[end-8:]) {
				x = x[:end-8]
				continue
			}
			p = 4095 - (x[end-1] >> 20)
			x = x[:end-1]
		} else {
			if len(x) >= 8 && inlineFits(x) {
				x = x[8:]
				continue
			}
			p = x[0] >> 20
			x = x[1:]
		}
		ring[n&7] = p
		n++
		if n >= 8 && p-ring[n&7] <= 1030 {
			return 1
		}
	}
	return 0
}

// Run with TestSpacingCorpus to check the original input and answer
// digests and the archived dictionary comparison in the same command.
func TestSpacingInlineCorpus(t *testing.T) {
	action := os.Getenv("FMATRIX_SPACING_INLINE")
	if action == "" {
		t.Skip("set FMATRIX_SPACING_INLINE=check after generating PMM1 fixtures")
	}
	if action != "check" && action != "write" {
		t.Fatal("expected check or write")
	}
	root := filepath.Join("..", "..")
	dir := filepath.Join(root, "results", "spacingcode")
	f, err := os.Open(filepath.Join(dir, "sizes.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) != 83 {
		t.Fatal("spacing report", err, len(rows))
	}
	fields := map[string]int{}
	for i, name := range rows[0] {
		fields[name] = i
	}
	var report bytes.Buffer
	writer := csv.NewWriter(&report)
	if err = writer.Write([]string{"suite", "case", "control_B", "control_groups", "regular", "forward_extra", "either_extra", "long", "regular_B", "inline_B", "saved_B", "dictionary_minus_inline_B"}); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows[1:] {
		at := func(k string) string { return row[fields[k]] }
		num := func(k string) int {
			v, e := strconv.Atoi(at(k))
			if e != nil {
				t.Fatal(e)
			}
			return v
		}
		name := at("case")
		if filepath.Base(name) != name {
			t.Fatal(name)
		}
		raw, err := os.ReadFile(filepath.Join(root, "build", "factor-inputs", name+".pmm1"))
		if err != nil {
			t.Fatal(err)
		}
		word := func(p int) int { return int(binary.LittleEndian.Uint32(raw[p:])) }
		m, k := num("m"), num("k")
		pad := func(n int) int { return (n + 31) &^ 31 }
		b0 := 64 + pad(m*k)
		c0 := b0 + pad(k*4)
		if len(raw) != c0+pad(m*16) || word(0) != 0x314d4d50 || word(4) != len(raw) || word(8) != 1 ||
			word(12) != 0 || word(32) != len(raw)-32 || word(36) != m || word(40) != k || word(44) != 4 || word(48) != 0 {
			t.Fatal(name, "fixture")
		}
		a, b, want := make([]int8, m*k), make([]int8, k*4), make([]int32, m*4)
		for i := range a {
			a[i] = int8(raw[64+i])
		}
		for i := range b {
			b[i] = int8(raw[b0+i])
		}
		for i := range want {
			want[i] = int32(word(c0 + 4*i))
		}
		q := checkInlineProducts(t, a, b, m, k, want)
		p, err := PackChain4(a, m, k, false, false)
		if err != nil {
			t.Fatal(name, err)
		}
		x, extra := p.sparse, p.outside
		forward, either, added := 0, 0, 0
		for _, d := range p.desc {
			n, rest := nextCount(d, extra)
			l, r := inlineGreedyExtra(x[:n], false), inlineGreedyExtra(x[:n], true)
			_, start := chooseInlineSpacing(x[:n], true)
			if start < 0 && l+r > 0 {
				t.Fatal(name, "walk exceeds optimum")
			}
			forward += l
			either += max(l, r)
			added += boolSpacing(start >= 0)
			x, extra = x[n:], rest
		}
		s := q[1].Stats()
		base, groups := num("control_B"), num("control_groups")
		if added != s.Long || len(x)+len(extra) != 0 || s.Records != num("records") || s.Octets != num("octets") ||
			q[1].Bytes() != base-4*(s.Groups-groups) {
			t.Fatal(name, "bytes", s)
		}
		result := []string{at("suite"), name}
		for _, v := range []int{base, groups, s.Groups - s.Long, forward, either, s.Long, q[0].Bytes(), q[1].Bytes(), base - q[1].Bytes(), num("retained_B") - q[1].Bytes()} {
			result = append(result, strconv.Itoa(v))
		}
		if err = writer.Write(result); err != nil {
			t.Fatal(err)
		}
	}
	writer.Flush()
	if writer.Error() != nil {
		t.Fatal(writer.Error())
	}
	path := filepath.Join(dir, "inline.csv")
	if action == "write" {
		if err = os.WriteFile(path, report.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
		return
	}
	old, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(report.Bytes(), old) {
		t.Fatal("stale inline report", err)
	}
}
