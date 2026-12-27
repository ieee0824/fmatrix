//go:build !armprobe

package indexpanel

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

func anchorRecords(t *testing.T, file string) []map[string]string {
	t.Helper()
	return panelRecords(t, "anchor", file)
}

func panelRecords(t *testing.T, family, file string) []map[string]string {
	t.Helper()
	f, err := os.Open("../../results/row-order/" + family + "/" + file + ".csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) < 2 {
		t.Fatal("csv", file, err)
	}
	out := make([]map[string]string, len(rows)-1)
	for i, r := range rows[1:] {
		fields := map[string]string{}
		for j, v := range r {
			fields[rows[0][j]] = v
		}
		out[i] = fields
	}
	return out
}

func anchorDigest(t *testing.T, p *BitCutPlan, rec map[string]string) string {
	t.Helper()
	widths, sizes := strings.Fields(rec["widths"]), strings.Fields(rec["sizes"])
	if len(widths) != p.Groups() || len(sizes) != p.Groups() {
		t.Fatal("table count", rec)
	}
	at := stripHeader + 4*p.Groups()
	seen := map[int]bool{}
	var first []byte
	for j := range p.Groups() {
		pos := stripHeader + 4*j
		w, g, q := int(p.data[pos]), int(p.data[pos+1]), int(p.data[pos+3])+1
		if seen[g] || strconv.Itoa(w) != widths[g] || strconv.Itoa(q) != sizes[g] {
			t.Fatal("support", rec)
		}
		seen[g] = true
		size := (w + 7) / 8
		ids := p.data[at : at+w]
		at += size * 8
		if g == 0 {
			first = make([]byte, 16*q)
			for v := range q {
				for h, c := range ids {
					bit := (p.data[at+size*v+h/8] >> (h & 7)) & 1
					first[16*v+int(c/8)] |= bit << (c & 7)
				}
			}
		}
		at += size * q
	}
	return fmt.Sprintf("%x", sha256.Sum256(first))
}

// With local input fixtures, check both the chosen shift (all 128
// bits for every first-table key) and the products, including fallbacks.
func TestAnchorAudit(t *testing.T) {
	if os.Getenv("FMATRIX_ANCHOR_AUDIT") != "1" {
		t.Skip("requires local grid and public fixtures")
	}
	items := map[[2]string]map[string]string{}
	for _, rec := range anchorRecords(t, "plans") {
		items[[2]string{rec["case"], rec["method"]}] = rec
	}
	status := [...]string{"skipped", "single", "impossible", "unknown", "saturated", "majority"}
	n, words, total := 0, 0, 0
	for _, r := range anchorRecords(t, "cases") {
		key := r["case"]
		m, err := strconv.Atoi(r["m"])
		if err != nil || m < 1 || m > 65536 {
			t.Fatal(key, err)
		}
		data, err := os.ReadFile("../../build/row-groups-inputs/" + key + ".pmm1")
		if err != nil || len(data) < 576+144*m {
			t.Fatal(key, err)
		}
		end := 576 + 128*m
		if fmt.Sprintf("%x", sha256.Sum256(data[64:end])) != r["inputs"] ||
			fmt.Sprintf("%x", sha256.Sum256(data[end:end+16*m])) != r["answer"] {
			t.Fatal("changed", key)
		}
		a, b := make([]int8, m*128), make([]int8, 512)
		for i := range a {
			a[i] = int8(data[64+i])
		}
		for i := range b {
			b[i] = int8(data[64+m*128+i])
		}
		dst := make([]int32, 4*m)
		for mode, label := range []string{"fixed8", "full", "dense"} {
			rec := items[[2]string{key, label}]
			p, state, err := PackAnchor(a, m, 128, AnchorMode(mode))
			if err != nil || status[state] != rec["status"] {
				t.Fatal("decision", key, label, err, status[state], rec["status"])
			}
			if anchorDigest(t, p, rec) != rec["first"] {
				t.Fatal("prototype", key, label)
			}
			count, _ := strconv.Atoi(rec["classes"])
			words += count
			for j := range dst {
				dst[j] = 0x6bcaf9ea
			}
			if err := p.Mul4(dst, b, make([]uint32, p.WorkLen4())); err != nil {
				t.Fatal(err)
			}
			for j, v := range dst {
				if int32(binary.LittleEndian.Uint32(data[end+4*j:])) != v {
					t.Fatal("output", key, label, j)
				}
			}
			n++
			total += len(dst)
		}
	}
	if n != 153 || len(items) != n {
		t.Fatal("coverage", n, len(items))
	}
	t.Log(n, "plans", words, "first-table masks", total, "outputs")
}
