//go:build !armprobe

package indexpanel

import (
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
