//go:build !armprobe || (claspprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"math/rand/v2"
	"os"
	"strconv"
	"testing"

	"fmatrix/internal/arbor"
)

// Test the conversion independently of transposition and pair generation.
// A marker a>0 selects sorted IDs a..a+w-1, and the length controls width.
type claspRow struct{ w, a int }

func checkClaspRows(t *testing.T, rows []claspRow) {
	t.Helper()
	raw := make([]byte, 17)
	for _, row := range rows {
		raw = append(raw, byte(row.w))
		for j := range row.w {
			raw = append(raw, byte(j+row.a))
		}
	}
	p := quadStream(raw, 17, len(rows), QuadsJump)
	old := bytes.Clone(p.data)
	ref, signed := ribRead(p, false)
	want := old
	if signed {
		plan := make([]ribStep, len(rows)+1)
		r := &arbor.Recipe{}
		ref.dp(plan, RibbonCross, r)
		want = ref.encode(p, plan, r)
	}
	saved, ok := claspMark(p)
	if ok != signed || saved != len(old)-len(want) {
		t.Fatalf("eligibility or saving: signed=%v saved=%d want=%v,%d rows=%v", ok, saved, signed, len(old)-len(want), rows)
	}
	got := p.data
	if saved > 0 {
		got = claspWrite(p, saved)
	}
	if !bytes.Equal(got, want) || len(got) != cap(got) {
		t.Fatalf("stream mismatch for %d rows, got %x want %x", len(rows), got, want)
	}
}

func TestClaspPartitions(t *testing.T) {
	alphabet := [...]claspRow{{0, 0}, {1, 0}, {1, 1}, {2, 2}, {4, 4}}
	var visit func([]claspRow)
	visit = func(rows []claspRow) {
		if len(rows) > 0 {
			checkClaspRows(t, rows)
		}
		if len(rows) < 5 {
			for _, v := range alphabet {
				visit(append(rows, v))
			}
		}
	}
	visit(nil)
	// First group inserts a word before unread low IDs. Last width 128
	// also exercises rollback after multiple kinds of overwritten headers.
	for _, rows := range [][]claspRow{
		{{1, 0}, {1, 1}, {1, 2}, {1, 3}, {4, 0}},
		{{2, 0}, {2, 1}, {4, 2}},
		{{6, 0}, {6, 1}, {4, 3}, {4, 3}, {4, 3}, {4, 3}, {127, 0}},
		{{1, 1}, {1, 2}, {1, 2}, {1, 3}, {4, 0}, {4, 0}, {0, 0}, {0, 0}, {128, 0}},
	} {
		checkClaspRows(t, rows)
	}
	for w := 0; w <= 9; w++ {
		for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 8, 31, 32, 33, 254, 255, 256, 257, 258, 259, 509, 510, 511, 512, 513, 765, 1025} {
			rows := make([]claspRow, n)
			for i := range rows {
				rows[i] = claspRow{w, 0}
			}
			checkClaspRows(t, rows)
			mixed := append([]claspRow{{w, 1}, {w, 2}, {w, 3}}, rows...)
			mixed = append(mixed, claspRow{w, 4}, claspRow{w, 5})
			checkClaspRows(t, mixed)
			checkClaspRows(t, append(mixed, claspRow{128, 0}))
			for i := range rows {
				rows[i].a = i % 7
			}
			checkClaspRows(t, rows)
		}
	}
}

func TestClaspFrontEnd(t *testing.T) {
	rng := rand.New(rand.NewPCG(71, 127))
	r := arbor.Recipe{5, 0, 2: 31, 18: 0, 19: 1, 20: 2, 21: 3, 22: 128, 23: 129, 24: 4, 25: 130, 26: 5, 27: 131}
	for j := range 60 {
		m := 1 + rng.IntN(100)
		if j < 4 {
			m = []int{1, 31, 32, 33}[j]
		}
		offset := j & 3
		input := make([]int8, 128*m+offset)
		a := input[offset:]
		for i := range m {
			if i > 0 && rng.IntN(3) == 0 {
				copy(a[i*128:], a[i*128-128:i*128])
				continue
			}
			for k := range 16 {
				a[i*128+k] = int8(rng.Uint64() & 1)
			}
		}
		save := r
		ref, err := PackRibbon(a, m, 128, RibbonCross, &r, -1)
		if err != nil {
			t.Fatal(err)
		}
		for _, hint := range []int{-1, 0, 128 * m, 128*m + 1} {
			p, e := PackClasp(a, m, 128, &r, hint)
			if e != nil || p.signed != ref.signed || !bytes.Equal(p.data, ref.data) || save != r {
				t.Fatal("plan", j, hint, e)
			}
		}
	}
	a := make([]int8, 128)
	if _, e := PackClasp(a, 1, 128, nil, 0); e != ErrShape {
		t.Fatal("nil recipe")
	}
	if _, e := PackClasp(a, 1, 127, &r, 0); e != ErrShape {
		t.Fatal("width")
	}
	if _, e := PackClasp(a, 0, 128, &r, 0); e != ErrShape {
		t.Fatal("row count")
	}
	if _, e := PackClasp(a, 2, 128, &r, 0); e != ErrShape {
		t.Fatal("short input")
	}
	if _, e := PackClasp(a, int(^uint(0)>>1), 128, &r, 0); e != ErrShape {
		t.Fatal("overflow")
	}
	a[127] = -1
	if _, e := PackClasp(a, 1, 128, &r, 0); e != ErrShape {
		t.Fatal("nonbinary")
	}
}

func TestClaspAllocations(t *testing.T) {
	// The caller keeps both results alive. A correct hint gives the same
	// Sprout buffers plus one result object and at most one resized stream.
	for _, pattern := range []string{"mixed", "copies", "normal", "rollback"} {
		const m = 513
		var r arbor.Recipe
		a := make([]int8, 128*m)
		hint := 0
		for i := range m {
			w := 1
			switch pattern {
			case "normal":
				w = 12
			case "copies":
				w = 0
			case "rollback":
				if i == m-1 {
					w = 128
				}
			}
			for j := range w {
				a[128*i+(j+i/2)%128] = 1
			}
			hint += w
		}
		var q *Quads
		var p *Ribbon
		var e error
		base := testing.AllocsPerRun(5, func() { q, e = PackSprout(a, m, 128, SproutSized, &r, hint) })
		if e != nil {
			t.Fatal(e)
		}
		got := testing.AllocsPerRun(5, func() { p, e = PackClasp(a, m, 128, &r, hint) })
		if e != nil {
			t.Fatal(e)
		}
		limit := base + 1
		if len(p.data) < len(q.data) {
			limit++
		}
		if got > limit || len(p.data) != cap(p.data) {
			t.Fatal(pattern, base, got, limit)
		}
		t.Logf("%s SproutSized=%.0f Clasp=%.0f retained=%d original=%d", pattern, base, got, len(p.data), len(q.data))
	}
}

// Optional audit against all stored Python hashes and independent PMM1
// output lanes, including the exact reservation hint for every input.
func TestClaspAudit(t *testing.T) {
	if os.Getenv("FMATRIX_CLASP_AUDIT") != "1" {
		t.Skip("optional matrix fixtures")
	}
	read := func(name string) [][]string {
		f, e := os.Open("../../results/row-order/ribbon/" + name + ".csv")
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		rows, e := csv.NewReader(f).ReadAll()
		if e != nil {
			t.Fatal(e)
		}
		return rows[1:]
	}
	digest := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	hashes := map[string][]string{}
	for _, r := range read("plans") {
		if r[1] == "cross" {
			hashes[r[0]] = r
		}
	}
	measured := map[string]int{}
	for _, r := range read("arm/counts") {
		if r[3] == "setup" && r[4] == "cross" {
			n, err := strconv.Atoi(r[7])
			if err != nil {
				t.Fatal(err)
			}
			measured[r[0]] = n
		}
	}
	// The ARM probe allocator rounds every object to eight bytes. The
	// hardware-independent audit cross-checks the original expression
	// against the published counts before applying the same model here.
	round := func(n int) int { return (n + 7) &^ 7 }
	originalArena, claspArena := 0, 0
	count, rows, source, retained, resized := 0, 0, 0, 0, 0
	for _, r := range read("cases") {
		name := r[0]
		plan := hashes[name]
		m, e := strconv.Atoi(r[1])
		if e != nil || plan == nil {
			t.Fatal(name, e)
		}
		buf, e := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		end := 64 + 128*m + 512
		at := end + ((16*m + 31) &^ 31)
		if e != nil || len(buf) < at+arbor.Size*arbor.Choices || digest(buf[64:end]) != r[7] ||
			digest(buf[end:end+16*m]) != r[8] || digest(buf[at:at+arbor.Size*arbor.Choices]) != r[15] {
			t.Fatal(name, "fixture")
		}
		rec := (*arbor.Recipe)(buf[at+arbor.Center*arbor.Size:])
		hint := int(binary.LittleEndian.Uint32(buf[at:]))
		a, b := make([]int8, 128*m), make([]int8, 512)
		for i := range a {
			a[i] = int8(buf[64+i])
		}
		for i := range b {
			b[i] = int8(buf[end-512+i])
		}
		p, e := PackClasp(a, m, 128, rec, hint)
		if e != nil || p.Bytes() != cap(p.data) || strconv.Itoa(p.Bytes()) != plan[2] || digest(p.data) != plan[3] {
			t.Fatal(name, "oracle", e)
		}
		base, e := PackRibbon(a, m, 128, RibbonCross, rec, hint)
		if e != nil || p.signed != base.signed || !bytes.Equal(p.data, base.data) {
			t.Fatal(name, "cross", e)
		}
		x := make([]int32, 4*m+2)
		work := make([]uint32, p.WorkLen4()+2)
		x[0], x[len(x)-1], work[0], work[len(work)-1] = 111, 222, 333, 444
		if e = p.Mul4(x[1:len(x)-1], b, work[1:len(work)-1]); e != nil {
			t.Fatal(name, e)
		}
		if x[0] != 111 || x[len(x)-1] != 222 || work[0] != 333 || work[len(work)-1] != 444 {
			t.Fatal(name, "guard")
		}
		for i, v := range x[1 : len(x)-1] {
			if v != int32(binary.LittleEndian.Uint32(buf[end+4*i:])) {
				t.Fatal(name, "output", i)
			}
		}
		initial := p.start + m + hint
		main := round(initial) + 24 + 32
		old := main + round(4*(m+1)) + round(hint) + round(8*(m+1)) + round(p.Bytes())
		if measured[name] != old {
			t.Fatal(name, "baseline allocation", measured[name], old)
		}
		originalArena += old
		claspArena += main
		source += initial
		retained += p.Bytes()
		if p.Bytes() != initial {
			resized += p.Bytes()
			claspArena += round(p.Bytes())
		}
		count++
		rows += m
	}
	if count != 42 || rows != 289924 || len(hashes) != count {
		t.Fatal(count, rows)
	}
	t.Log("cases", count, "output lanes", 4*rows, "source bytes", source, "retained", retained, "extra stream bytes", resized)
	t.Log("ARM setup arena bytes, cross measured", originalArena, "clasp model", claspArena)
}
