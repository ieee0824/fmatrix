//go:build !armprobe || (escapeprobe && tritprobe && code16probe && statesprobe)

package tritparent_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"fmatrix/internal/indexpanel"
	"fmatrix/internal/tritparent"
)

type reader interface {
	Bytes() int
	BackingBytes() int
	WorkLen4() int
	Mul4([]int32, []int8, []uint32) error
}

func verifyProduct(t *testing.T, a, b []int8, m int, answers []byte, p tritparent.Plan, kind string) {
	t.Helper()
	var q reader
	var e error
	if kind == "ref2" || kind == "ref4" {
		mode := indexpanel.TritRef2
		if kind == "ref4" {
			mode = indexpanel.TritRef4
		}
		q, e = indexpanel.PackTrit(a, m, 128, mode, p.Left, p.Hints)
	} else {
		q, e = indexpanel.PackTritEscape(a, m, 128, p.Hints)
	}
	if e != nil || p.Left != q.Bytes() || p.Left != q.BackingBytes() || 4*q.WorkLen4() != p.Table ||
		p.Total != p.Right+p.Scan {
		t.Fatalf("%s materialization %v", kind, e)
	}
	dst := make([]int32, 4*m)
	if e := q.Mul4(dst, b, make([]uint32, q.WorkLen4())); e != nil {
		t.Fatal(e)
	}
	for j, x := range dst {
		if uint32(x) != binary.LittleEndian.Uint32(answers[4*j:]) {
			t.Fatalf("%s output lane %d", kind, j)
		}
	}
}

// TestParentDevelopment uses only the 26 stored R16 book frames. Compare
// exact hint bytes, prices, retained lengths and all five materializations.
func TestParentDevelopment(t *testing.T) {
	if os.Getenv("FMATRIX_PARENT_AUDIT") != "1" {
		t.Skip("local book development frames")
	}
	read := func(name string) [][]string {
		f, e := os.Open("../../results/row-order/book/" + name + ".csv")
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		r, e := csv.NewReader(f).ReadAll()
		if e != nil {
			t.Fatal(e)
		}
		return r[1:]
	}
	number := func(s string) int {
		v, e := strconv.Atoi(s)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	signed := func(a []byte) []int8 {
		x := make([]int8, len(a))
		for j, v := range a {
			x[j] = int8(v)
		}
		return x
	}
	plans := map[[2]string][]string{}
	for _, r := range read("plans") {
		if r[1] == "ref2" || r[1] == "ref4" {
			plans[[2]string{r[0], r[1]}] = r
		}
	}
	cases := read("cases")
	if len(cases) != 26 || len(plans) != 52 {
		t.Fatal("book development input count")
	}
	var fast, all, fold, short tritparent.Workspace
	var totals [5][5]int
	digest := sha256.New()
	for _, r := range cases {
		name, m := r[0], number(r[2])
		if !strings.HasPrefix(name, "book-") || filepath.Base(name) != name || m < 1 || m > 4096 {
			t.Fatal("bad case")
		}
		frame, e := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		if e != nil || fmt.Sprintf("%x", sha256.Sum256(frame)) != r[13] {
			t.Fatalf("%s frame %v", name, e)
		}
		end := 64 + 128*m
		a, b := signed(frame[64:end]), signed(frame[end:end+512])
		answers := frame[end+512 : end+512+16*m]
		hints := frame[end+512+((16*m+31)&^31):]
		p, e := fast.Search(a, m)
		v, e1 := all.SearchAll(a, m)
		u, e3 := fold.SearchFold(a, m)
		s, e2 := short.SearchEscape(a, m)
		if e != nil || e1 != nil || e2 != nil || e3 != nil || p.Nonzero != number(r[10]) || !reflect.DeepEqual(p, u) || !reflect.DeepEqual(p, v) {
			t.Fatalf("%s search mismatch: %v %v %v", name, e, e1, e2)
		}
		if p.EscapeRef.Left != s.Left || p.EscapeRef.Total < s.Total || p.EscapeRef.Refs > s.Refs {
			t.Fatalf("%s escape bounds", name)
		}
		digest.Write([]byte(name + "\x00"))
		for j, x := range []tritparent.Plan{p.Ref2, p.Ref4, p.Escape, p.EscapeRef, s} {
			kind := []string{"ref2", "ref4", "escape", "escaperef", "short"}[j]
			if j < 2 {
				item := plans[[2]string{name, kind}]
				at := number(item[12])
				if x.Left != number(item[7]) || x.Table != number(item[8]) ||
					x.Terms != number(item[3]) || x.Refs != number(item[4]) ||
					len(x.Hints) != number(item[13]) || !bytes.Equal(x.Hints, hints[at:at+2*m]) ||
					fmt.Sprintf("%x", sha256.Sum256(x.Hints)) != item[15] {
					t.Fatalf("%s %s stored plan", name, kind)
				}
			}
			verifyProduct(t, a, b, m, answers, x, kind)
			values := [8]int{x.Left, x.Table, x.Peak, x.Right, x.Scan, x.Total, x.Terms, x.Refs}
			for _, n := range values {
				digest.Write(binary.LittleEndian.AppendUint32(nil, uint32(n)))
			}
			digest.Write(x.Hints)
			for k, u := range []int{x.Total, x.Left, x.Terms, x.Refs, x.Scan} {
				totals[j][k] += u
			}
		}
	}
	if fmt.Sprintf("%x", digest.Sum(nil)) != "bf7a46eff1a7efea8807fc8bb408298fc4adf89a2009f7f37dfd7fb9b75085f2" {
		t.Fatalf("independent plans differ: %x", digest.Sum(nil))
	}
	t.Logf("total,left,terms,refs,scan=%v digest=%x", totals, digest.Sum(nil))
}
