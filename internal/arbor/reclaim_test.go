//go:build !armprobe

package arbor

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

func reclaimRows(cols ...[]int) []int8 {
	a := make([]int8, len(cols)*MaxK)
	for i, row := range cols {
		for _, x := range row {
			a[i*MaxK+x] = 1
		}
	}
	return a
}

func checkReclaim(t *testing.T, a []int8, r *Recipe, extra, want []byte, before, after int) {
	t.Helper()
	old, src := *r, bytes.Clone(extra)
	got, b, n, ok := ReclaimPrefix(a, len(a)/MaxK, r, extra)
	if !ok || !bytes.Equal(got, want) || b != before || n != after || cap(got) != len(got) {
		t.Fatalf("got %v %d -> %d ok=%v, want %v %d -> %d", got, b, n, ok, want, before, after)
	}
	if *r != old || !bytes.Equal(src, extra) {
		t.Fatal("input plan changed")
	}
}

func TestReclaimSlots(t *testing.T) {
	r := new(Recipe)
	pair := []byte{0, 1}
	a := reclaimRows([]int{0, 1})
	// On this operand either child retires. Reusing slot 1 on the
	// second operand would discard its singleton in the added row.
	checkReclaim(t, a, r, pair, []byte{1, 2, 1}, 2, 1)
	a = append(a, reclaimRows([]int{0})...)
	checkReclaim(t, a, r, pair, []byte{1, 2, 2}, 3, 2)
	a = append(a, reclaimRows([]int{1})...)
	checkReclaim(t, a, r, pair, []byte{1, 2, 3}, 4, 3)
	// An initially empty lower slot wins even if both inputs retire.
	checkReclaim(t, reclaimRows([]int{4, 9}), r, []byte{4, 9}, []byte{5, 10, 1}, 2, 1)
	// With shared inputs, compute the second gain after consuming the first.
	checkReclaim(t, reclaimRows([]int{0, 1, 2}, []int{0, 2}), r,
		[]byte{0, 1, 0, 2}, []byte{1, 2, 2, 1, 3, 1}, 5, 3)
	checkReclaim(t, reclaimRows(nil), r, nil, nil, 0, 0)
}

func TestReclaimPeak(t *testing.T) {
	// The root of each prefix 0..i and each singleton can be activated
	// in isolation. All 255 slots start live, including low-use terms.
	var r Recipe
	r.add(0, 1)
	for j := 2; j < MaxK; j++ {
		r.add(j, MaxK+j-2)
	}
	var rows [][]int
	for j := range MaxK {
		rows = append(rows, []int{j})
	}
	for j := 2; j <= MaxK; j++ {
		row := make([]int, j)
		for k := range row {
			row[k] = k
		}
		rows = append(rows, row)
	}
	// One existing hole, across each bitmap boundary and at its end.
	for _, hole := range []byte{1, 64, 65, 128, 129, 192, 193, 255} {
		saved := rows[hole-1]
		rows[hole-1] = []int{2, 3}
		checkReclaim(t, reclaimRows(rows...), &r, []byte{2, 3}, []byte{3, 4, hole}, 256, 255)
		rows[hole-1] = saved
	}
	rows[4], rows[5] = []int{2, 3}, []int{4, 5}
	a := reclaimRows(rows...)
	// Both orders finish with 255 live results. The first would
	// temporarily need slot 256. The second recycles slots 5 and 6.
	checkReclaim(t, a, &r, []byte{2, 3, 4, 5}, nil, 257, 257)
	checkReclaim(t, a, &r, []byte{4, 5, 2, 3}, []byte{5, 6, 5, 3, 4, 6}, 257, 255)
	// A zero-use edge in an unreachable suffix is still malformed.
	if _, _, _, ok := ReclaimPrefix(a, len(a)/MaxK, &r, []byte{2, 3, 4, 5, 4, 5}); ok {
		t.Fatal("ignored empty pair beyond cutoff")
	}
	// Slot 255 is a valid input. Replace the last prefix with 126+127.
	r[0]--
	r.add(126, 127)
	checkReclaim(t, reclaimRows([]int{2, 126, 127}), &r, []byte{2, 254}, []byte{3, 255, 1}, 2, 1)
}

func TestReclaimMaximum(t *testing.T) {
	// Before the last pair, k-1 finished results and two different
	// operands must coexist. This realizes k = 255-1 with all IDs live
	// at the start. Each leaf retires as soon as its edge is processed.
	var r Recipe
	for i := 0; i+1 < MaxK; i++ {
		r.add(i, i+1)
	}
	var rows [][]int
	var extra, want []byte
	for v := 1; v < extendIDs; v++ {
		if v == MaxK-1 {
			continue // the two centers are 0 and 127
		}
		hub := 0
		if v == 1 || v == MaxK || v == MaxK+1 {
			hub = MaxK - 1 // avoid triggering the old pair (0,1)
		}
		if v < MaxK {
			rows = append(rows, []int{hub, v})
		} else {
			rows = append(rows, []int{hub, v - MaxK, v - MaxK + 1})
		}
		x, y := byte(min(hub, v)), byte(max(hub, v))
		extra = append(extra, x, y)
		want = append(want, x+1, y+1, byte(v+1))
	}
	rows = append(rows, []int{0, MaxK - 1})
	extra = append(extra, 0, MaxK-1)
	want = append(want, 1, MaxK, 1)
	// Empty rows keep every column's strict majority at zero.
	rows = append(rows, make([][]int, len(rows))...)
	checkReclaim(t, reclaimRows(rows...), &r, extra, want, 508, 254)
}

func TestReclaimBoundary(t *testing.T) {
	var r Recipe
	r[2], r[17] = 1, 128
	r.add(0, 127)
	for _, m := range []int{1, 63, 64, 65, 129, 65537} {
		a := make([]int8, m*MaxK+1)[1:]
		for i := range m {
			a[i*MaxK+1] = 1
		}
		checkReclaim(t, a, &r, nil, nil, 2*m, 2*m)
		checkReclaim(t, a, &r, []byte{1, 128}, []byte{2, 129, 1}, 2*m, m)
		a[len(a)-1] = -128
		if _, _, _, ok := ReclaimPrefix(a, m, &r, nil); ok {
			t.Fatal("non-binary byte", m)
		}
	}

	// Exactly 256 live edges in total, each occurring once. After the
	// first 237, another edge would exceed 255 live table slots.
	var rows [][]int
	var extra []byte
	for x := range 16 {
		for y := 16; y < 32; y++ {
			rows = append(rows, []int{x, y})
			extra = append(extra, byte(x), byte(y))
		}
	}
	a := reclaimRows(rows...)
	p, b, n, ok := ReclaimPrefix(a, len(rows), &Recipe{}, extra)
	if !ok || len(p) != 237*3 || b != 512 || n != 275 {
		t.Fatal("full extra stream", ok, len(p)/3, b, n)
	}
	right := make([]byte, 4*MaxK)
	for i := range right {
		right[i] = byte(i*71 + 128)
	}
	answer := make([]byte, 16*len(rows))
	for i, row := range rows {
		for lane := range 4 {
			v := int32(int8(right[4*row[0]+lane])) + int32(int8(right[4*row[1]+lane]))
			binary.LittleEndian.PutUint32(answer[16*i+4*lane:], uint32(v))
		}
	}
	reclaimReplay(t, a, &Recipe{}, extra, p, right, answer, b, n, 256)
}

func TestReclaimInvalid(t *testing.T) {
	a := reclaimRows([]int{0, 1, 2})
	bad := func(a []int8, m int, r *Recipe, extra []byte) {
		t.Helper()
		p, b, n, ok := ReclaimPrefix(a, m, r, extra)
		if ok || p != nil || b != 0 || n != 0 {
			t.Fatal("accepted invalid input", m, extra)
		}
	}
	for _, m := range []int{-1, 0, 2, 1 << 30} {
		bad(a, m, &Recipe{}, nil)
	}
	bad(a[1:], 1, &Recipe{}, nil)
	for _, r := range []*Recipe{nil, {1}, {255}, {1, 1}} {
		bad(a, 1, r, nil)
	}
	for _, e := range [][]byte{{1}, {1, 0}, {1, 1}, {1, 128}, {0, 255}, {1, 3},
		{0, 1, 0, 1}, {0, 1, 0, 2}, make([]byte, 514)} {
		bad(a, 1, &Recipe{}, e)
	}
}

// Replay a row at a time. Track which children ever survive rather than
// subtracting frequencies. Also apply the program physically on both
// sides and compare all four output lanes to the saved dense product.
func reclaimReplay(t *testing.T, a []int8, r *Recipe, extra, p, right, answer []byte, before, after, full int) {
	t.Helper()
	var table [256][4]int32
	for j := range MaxK {
		for lane := range 4 {
			v := int32(int8(right[4*j+lane]))
			if r.Flipped(j) {
				table[0][lane] += v
				v = -v
			}
			table[j+1][lane] = v
		}
	}
	for j := range r.Count() {
		x, y := r.Pair(j)
		for lane := range 4 {
			table[MaxK+j+1][lane] = table[x+1][lane] + table[y+1][lane]
		}
	}
	var sealed [256]bool
	for j := 0; j < len(p); j += 3 {
		x, y, z := p[j], p[j+1], p[j+2]
		if z == 0 || sealed[x] || sealed[y] || sealed[z] || x != extra[2*(j/3)]+1 || y != extra[2*(j/3)+1]+1 {
			t.Fatal("wrong source or previously used destination", j/3)
		}
		sealed[z] = true
		for lane := range 4 {
			table[z][lane] = table[x][lane] + table[y][lane]
		}
	}
	var live [256]bool
	var remains [extendLimit][2]bool
	for row := range len(a) / MaxK {
		var on [256]bool
		for j, v := range a[row*MaxK : (row+1)*MaxK] {
			on[j+1] = (v != 0) != r.Flipped(j)
		}
		for j := range r.Count() {
			x, y := r.Pair(j)
			if on[x+1] && on[y+1] {
				on[x+1], on[y+1], on[MaxK+j+1] = false, false, true
			}
		}
		n := 0
		for j, v := range on {
			if v {
				live[j] = true
				n++
			}
		}
		before -= n
		old := on
		for j := range len(extra) / 2 {
			x, y := extra[2*j]+1, extra[2*j+1]+1
			if old[x] && old[y] {
				old[x], old[y] = false, false
				n--
			}
			remains[j][0] = remains[j][0] || old[x]
			remains[j][1] = remains[j][1] || old[y]
		}
		full -= n
		for j := 0; j < len(p); j += 3 {
			x, y, z := p[j], p[j+1], p[j+2]
			hit := on[x] && on[y]
			if hit {
				on[x], on[y] = false, false
			}
			if on[z] {
				t.Fatal("clobbered term", row, j/3, z)
			}
			on[z] = hit
		}
		value := table[0]
		for j, v := range on {
			if v {
				after--
				for lane := range 4 {
					value[lane] += table[j][lane]
				}
			}
		}
		for lane, v := range value {
			if v != int32(binary.LittleEndian.Uint32(answer[16*row+4*lane:])) {
				t.Fatal("product", row, lane, v)
			}
		}
	}
	if before != 0 || after != 0 || full != 0 {
		t.Fatal("count differences", before, after, full)
	}
	for j := range len(extra) / 2 {
		x, y := extra[2*j]+1, extra[2*j+1]+1
		live[x], live[y] = remains[j][0], remains[j][1]
		z := 1
		for z < 256 && live[z] {
			z++
		}
		if z == 256 {
			if 3*j != len(p) {
				t.Fatal("incorrect maximum prefix", j, len(p)/3)
			}
			return
		}
		if 3*j >= len(p) || int(p[3*j+2]) != z {
			t.Fatal("not the first available slot", j, z)
		}
		live[z] = true
	}
}

func TestReclaimAudit(t *testing.T) {
	if os.Getenv("FMATRIX_RECLAIM_AUDIT") != "1" {
		t.Skip("optional local pairs512 fixtures")
	}
	read := func(name string) [][]string {
		f, err := os.Open("../../results/row-order/pairs512/" + name + ".csv")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		rows, err := csv.NewReader(f).ReadAll()
		if err != nil || len(rows) != 43 {
			t.Fatal("fixture roster", name, err)
		}
		return rows[1:]
	}
	digest := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	cases, extras := read("cases"), read("extra")
	type total struct{ cases, rows, candidates, kept, before, after, full int }
	groups := make(map[string]total)
	hash := sha256.New()
	for i, c := range cases {
		m, err := strconv.Atoi(c[1])
		if err != nil || m < 1 || m > 65536 || c[2] != "128" {
			t.Fatal("shape", c[0])
		}
		raw, err := os.ReadFile("../../build/row-groups-inputs/" + c[0] + ".pmm1")
		end := 64 + m*MaxK + 512
		at := end + ((16*m + 31) &^ 31)
		if err != nil || len(raw) < at+Choices*Size || digest(raw[64:end]) != c[7] ||
			digest(raw[end:end+16*m]) != c[8] || digest(raw[at:at+Choices*Size]) != c[15] {
			t.Fatal("fixture digest", c[0], err)
		}
		book := raw[at : at+Choices*Size]
		base := Recipe(book[Center*Size : (Center+1)*Size])
		before := int(binary.LittleEndian.Uint32(book))
		full := int(binary.LittleEndian.Uint32(book[4:]))
		n := int(binary.LittleEndian.Uint16(book[8:]))
		e := extras[i]
		if n > extendLimit || strconv.Itoa(before) != c[17] || strconv.Itoa(n) != c[19] ||
			strconv.Itoa(full) != c[20] || e[0] != c[0] || e[1] != strconv.Itoa(base.Count()) ||
			e[2] != c[19] || e[3] != c[20] || e[4] != hex.EncodeToString(book[10:10+2*n]) {
			t.Fatal("saved plan", c[0])
		}
		a := make([]int8, m*MaxK)
		for j := range a {
			a[j] = int8(raw[64+j])
		}
		extra := book[10 : 10+2*n]
		p, b, after, ok := ReclaimPrefix(a, m, &base, extra)
		if !ok || b != before || after > before || after < full || len(p)%3 != 0 || len(p)/3 > n {
			t.Fatal("prefix", c[0], b, after, len(p), ok)
		}
		reclaimReplay(t, a, &base, extra, p, raw[end-512:end], raw[end:end+16*m], before, after, full)
		hash.Write(p)
		band := c[9]
		if strings.HasPrefix(band, "piece") {
			band = "pieces"
		} else if band != "public" && band != "columns" {
			band = "other"
		}
		for _, label := range []string{band, "all"} {
			v := groups[label]
			v.cases++
			v.rows += m
			v.candidates += n
			v.kept += len(p) / 3
			v.before += before
			v.after += after
			v.full += full
			groups[label] = v
		}
	}
	want := map[string]total{
		"public":  {14, 101687, 2025, 551, 485472, 452265, 345403},
		"columns": {7, 70000, 1026, 28, 398382, 392846, 283281},
		"pieces":  {12, 67564, 632, 632, 204836, 121504, 121504},
		"other":   {9, 50673, 1924, 0, 1226612, 1226612, 871624},
		"all":     {42, 289924, 5607, 1211, 2315302, 2193227, 1621812},
	}
	for _, label := range []string{"public", "columns", "pieces", "other", "all"} {
		t.Logf("%s %+v", label, groups[label])
		if groups[label] != want[label] {
			t.Errorf("%s want %+v", label, want[label])
		}
	}
	// Concatenated one-based triples in cases.csv order, independently
	// produced by tools/pairs512_review.py prefix_program.
	const expected = "48a438a13582ee2b4e921214d84c09b38d61cdde7042673cef87175fe25b4861"
	if h := hex.EncodeToString(hash.Sum(nil)); h != expected {
		t.Fatalf("ordered programs %s, want %s", h, expected)
	}
}
