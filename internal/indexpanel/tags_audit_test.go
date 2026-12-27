//go:build !armprobe

package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

func tagShape(p *BitCutPlan) ([]string, []string) {
	n := p.Groups()
	widths, sizes := make([]string, n), make([]string, n)
	for j := range n {
		pos := stripHeader + 4*j
		g := p.data[pos+1]
		widths[g] = strconv.Itoa(int(p.data[pos]))
		sizes[g] = strconv.Itoa(1 + int(p.data[pos+3]))
	}
	return widths, sizes
}

// Compare every prefix class and every signed result with the independent
// projection analysis. This includes large cases omitted from board timing.
func TestTagAudit(t *testing.T) {
	if os.Getenv("FMATRIX_TAG_AUDIT") != "1" {
		t.Skip("requires the 51 local fixtures")
	}
	items := map[string]map[string]string{}
	for _, v := range anchorRecords(t, "projection") {
		items[v["case"]] = v
	}
	states := map[TagOutcome]int{}
	answers, prototypes := 0, 0
	for _, r := range anchorRecords(t, "cases") {
		name := r["case"]
		cert := items[name]
		m, err := strconv.Atoi(r["m"])
		if err != nil || m < 1 || m > 65536 {
			t.Fatal("shape", name)
		}
		body, err := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		end := 576 + m*128
		if err != nil || len(body) < end+16*m || fmt.Sprintf("%x", sha256.Sum256(body[64:end])) != r["inputs"] ||
			fmt.Sprintf("%x", sha256.Sum256(body[end:end+16*m])) != r["answer"] {
			t.Fatal("fixture", name, err)
		}
		a, b := make([]int8, m*128), make([]int8, 512)
		for i := range a {
			a[i] = int8(body[64+i])
		}
		for j := range b {
			b[j] = int8(body[end-512+j])
		}
		p, state, err := PackTags(a, m, 128, false)
		if err != nil || state == TagUnknown || (state == TagSolved) != (cert["decision"] == "fits") {
			t.Fatal("decision", name, err, state, cert)
		}
		states[state]++
		if state == TagSolved {
			widths, sizes := tagShape(p)
			if len(sizes) != 2 || sizes[1] != cert["upper"] || sizes[1] != cert["lower"] {
				t.Fatal("minimum", name, sizes, cert)
			}
			meta := map[string]string{"widths": strings.Join(widths, " "), "sizes": strings.Join(sizes, " ")}
			if anchorDigest(t, p, meta) != cert["first"] {
				t.Fatal("prototype", name)
			}
			q, _ := strconv.Atoi(sizes[0])
			prototypes += q
		}
		dst := make([]int32, 4*m)
		if err := p.Mul4(dst, b, make([]uint32, p.WorkLen4())); err != nil {
			t.Fatal(err)
		}
		for j, x := range dst {
			if x != int32(binary.LittleEndian.Uint32(body[end+4*j:])) {
				t.Fatal("answer", name, j)
			}
		}
		answers += len(dst)
	}
	if len(items) != 51 || states[TagSolved] != 26 || answers != 3153600 {
		t.Fatal("coverage", states, answers)
	}
	t.Log(states, prototypes, "matched first masks", answers, "exact outputs")
}

func TestTagBoardInputs(t *testing.T) {
	if os.Getenv("FMATRIX_TAG_AUDIT") != "1" {
		t.Skip("requires local fixtures for tags")
	}
	plans := map[string]map[string]string{}
	for _, r := range panelRecords(t, "tags", "plans") {
		plans[r["case"]] = r
	}
	cases := panelRecords(t, "tags", "cases")
	if len(cases) != 37 || len(plans) != len(cases) {
		t.Fatal("coverage")
	}
	total, bits, flips := 0, 0, 0
	var partner []byte
	for _, r := range cases {
		c := r["case"]
		m, err := strconv.Atoi(r["m"])
		if err != nil || m < 1 || m > 65536 {
			t.Fatal("shape", c)
		}
		body, err := os.ReadFile("../../build/row-groups-inputs/" + c + ".pmm1")
		end := 576 + 128*m
		if err != nil || len(body) < end+16*m || fmt.Sprintf("%x", sha256.Sum256(body[64:end])) != r["inputs"] ||
			fmt.Sprintf("%x", sha256.Sum256(body[end:end+16*m])) != r["answer"] {
			t.Fatal("fixture", c, err)
		}
		a, b := make([]int8, 128*m), make([]int8, 512)
		for i := range a {
			a[i] = int8(body[64+i])
		}
		for i := range b {
			b[i] = int8(body[end-512+i])
		}
		p, state, err := PackTags(a, m, 128, false)
		rec := plans[c]
		if err != nil || state == TagUnknown || (state == TagSolved) != (rec["hit"] == "1") ||
			anchorDigest(t, p, rec) != rec["first"] {
			t.Fatal("plan", c, state, err)
		}
		classes, err := strconv.Atoi(rec["classes"])
		if err != nil || classes < 1 {
			t.Fatal("classes", c)
		}
		bits += 128 * classes
		if r["band"] == "boundary" {
			if state != TagSolved || p.Groups() != 2 {
				t.Fatal(c, state)
			}
			partner = body[64:end]
		} else if r["band"] == "flip" {
			if state != TagConflict || p.Groups() != 3 || len(partner) != end-64 {
				t.Fatal("pair", c, state)
			}
			delta := 0
			for i, x := range partner {
				if body[64+i] != x {
					if i >= 128*m || x != 0 || body[64+i] != 1 {
						t.Fatal("perturbation", c, i)
					}
					delta++
				}
			}
			if delta != 1 {
				t.Fatal("distance", c, delta)
			}
			flips++
			partner = nil
		}
		q, status, err := PackTags(a, m, 128, true)
		if err != nil || state != status {
			t.Fatal("fallback", c, status, err)
		}
		ref := p
		if state != TagSolved {
			ref, err = PackSuffixes(a, m, 128, SuffixLive)
		}
		if err != nil || !bytes.Equal(q.data, ref.data) {
			t.Fatal("selection", c)
		}
		for _, plan := range []*BitCutPlan{p, q} {
			dst := make([]int32, 4*m)
			if err := plan.Mul4(dst, b, make([]uint32, plan.WorkLen4())); err != nil {
				t.Fatal(c, err)
			}
			for j, x := range dst {
				if x != int32(binary.LittleEndian.Uint32(body[end+4*j:])) {
					t.Fatal("output", c, j)
				}
			}
			total += len(dst)
		}
	}
	if flips != 6 || partner != nil {
		t.Fatal("missing flip")
	}
	t.Log(flips, "single-bit pairs;", bits, "prototype bits;", total, "exact outputs")
}
