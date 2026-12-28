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

// Test the stream itself independently of matrix conversion. Reuse one
// block, including its stale bytes beyond the end of each active row.
func threadSplit(t *testing.T, rows [][]byte) {
	t.Helper()
	var b sproutBlock
	var plain ribRows
	plain.at = []int{0}
	for _, v := range rows {
		plain.ids = append(plain.ids, v...)
		plain.at = append(plain.at, len(plain.ids))
	}
	steps := make([]ribStep, len(rows))
	plain.greedy(steps)
	want := plain.encode(&Quads{m: len(rows)}, steps, nil)
	for _, fast := range []bool{false, true} {
		for _, capacity := range []int{len(want) - 1, len(want), len(rows) + len(plain.ids)} {
			backing := make([]byte, capacity+2)
			backing[0], backing[capacity+1] = 71, 139
			p := threadWriter{buf: backing[1 : capacity+1 : capacity+1], hi: capacity}
			status := threadOK
			for a := 0; a < len(rows); a += 32 {
				n := min(32, len(rows)-a)
				for j, v := range rows[a : a+n] {
					b.cursor[j] = uint32(copy(b.row[j][:], v))
				}
				if fast {
					status = p.fastBlock(&b, n, a+n == len(rows))
				} else {
					status = p.put(&b, n)
				}
				if status != threadOK {
					break
				}
			}
			if !fast && status == threadOK && p.n != 0 && !p.finish() {
				status = threadShort
			}
			if backing[0] != 71 || backing[capacity+1] != 139 {
				t.Fatal("guard")
			}
			if capacity < len(want) {
				if status != threadShort {
					t.Fatal("short", capacity, status)
				}
				continue
			}
			used := p.lo + copy(p.buf[p.lo:], p.buf[p.hi:])
			if status != threadOK || p.terms != len(plain.ids) || !bytes.Equal(p.buf[:used], want) {
				t.Fatal("stream", fast, len(rows), capacity, status, p.terms, len(plain.ids), used, len(want))
			}
		}
	}
}

func TestThreadSplit(t *testing.T) {
	var ids [255]byte
	for j := range ids {
		ids[j] = byte(j)
	}
	for w := 0; w <= 8; w++ {
		for _, n := range []int{1, 2, 3, 4, 31, 32, 33, 254, 255, 256, 257, 509, 510, 511} {
			for left := 1; left <= 3; left++ {
				rows := make([][]byte, 32-left)
				for j := range rows {
					rows[j] = ids[:9]
				}
				rows = append(rows, ids[:w])
				for range n {
					rows = append(rows, ids[255-w:])
				}
				rows = append(rows, ids[:w], ids[1:1+w], ids[:10])
				threadSplit(t, rows)
			}
		}
	}
	for w := 1; w <= 8; w++ {
		for n := 1; n <= 4; n++ {
			for off := 29; off <= 32; off++ {
				rows := make([][]byte, off)
				for j := range rows {
					rows[j] = ids[:10]
				}
				for j := range n {
					rows = append(rows, ids[j:j+w])
				}
				threadSplit(t, rows)
			}
		}
	}
	rows := make([][]byte, 128)
	for j := range rows {
		rows[j] = ids[255-j:]
	}
	threadSplit(t, rows)
}

func threadCompare(t *testing.T, a []int8, r *arbor.Recipe) {
	t.Helper()
	m := len(a) / 128
	ref, e := PackRibbon(a, m, 128, RibbonGreedy, r, -1)
	if e != nil {
		t.Fatal(e)
	}
	plain, e := PackSprout(a, m, 128, SproutTwice, r, 0)
	if e != nil {
		t.Fatal(e)
	}
	terms := len(plain.data) - plain.start - m
	for _, hint := range []int{terms, 0, terms - 1, terms + 1, 128 * m, -1, int(^uint(0) >> 1)} {
		for _, fast := range []bool{false, true} {
			p, e := packThread(a, m, 128, r, hint, fast)
			if e != nil || p.m != ref.m || p.start != ref.start || p.mode != ref.mode || p.signed != ref.signed ||
				p.WorkLen4() != ref.WorkLen4() || !bytes.Equal(p.data, ref.data) || cap(p.data) > len(plain.data) {
				t.Fatal("m/hint", m, hint, fast, e)
			}
			if hint == terms && cap(p.data) != p.start+threadReserve(m, hint, 2*r.Count()) {
				t.Fatal("reservation", m, hint, fast)
			}
		}
	}
}

func TestThreadFullRun(t *testing.T) {
	var r arbor.Recipe
	for _, w := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8} {
		for _, off := range []int{0, 1, 2, 3} {
			a := make([]int8, off+128*543)[off:]
			for j := 0; j < 543; j++ {
				for k := range w {
					a[128*j+k] = 1
				}
			}
			// Force a singleton followed by identical blocks and several
			// 255-copy boundaries. Range comparisons must ignore no byte.
			a[126] = 1
			threadCompare(t, a, &r)
			a[128*63+127] = -1
			if p, e := PackThreadFast(a, 543, 128, &r, 543*w+1); p != nil || e != ErrShape {
				t.Fatal("invalid full block", w, off, e)
			}
		}
	}
}

func TestThread(t *testing.T) {
	if !threadCheckPlans() {
		t.Fatal("probe boundary cases")
	}
	var r arbor.Recipe
	raw := make([]int8, 128*131+1)
	a := raw[1:]
	for i := 0; i < 128; i++ {
		for j := 0; j < i; j++ {
			a[128*i+j] = 1
		}
	}
	threadCompare(t, a, &r)
	// Late signed-header collision, including a block after the 128-ID row.
	for j := range 128 {
		a[128*127+j] = 1
	}
	threadCompare(t, a, &r)
	// All 127 merges active, producing ID 254 in each all-one row.
	r[0] = 127
	r[arbor.Header+1] = 1
	for j := 1; j < 127; j++ {
		r[arbor.Header+2*j], r[arbor.Header+2*j+1] = byte(j+1), byte(127+j)
	}
	for i := range a {
		a[i] = 1
	}
	threadCompare(t, a, &r)
	p, e := PackThread(a, 131, 128, &r, 131)
	if e != nil || !p.signed || p.data[p.start] != 254 {
		t.Fatal("last ID", e)
	}
	r = arbor.Recipe{5, 0, 2: 31, 18: 0, 19: 1, 20: 2, 21: 3, 22: 128, 23: 129, 24: 4, 25: 130, 26: 5, 27: 131}
	rng := rand.New(rand.NewPCG(0x54687265, 0x6164))
	for trial := 0; trial < 40; trial++ {
		m := 1 + rng.IntN(131)
		clear(a)
		for i := 0; i < m; i++ {
			if i > 0 && rng.IntN(3) == 0 {
				copy(a[128*i:], a[128*(i-1):128*i])
				continue
			}
			for j := range rng.IntN(30) {
				a[128*i+j] = int8(rng.IntN(2))
			}
		}
		threadCompare(t, a[:128*m], &r)
	}
}

func TestThreadReject(t *testing.T) {
	a := make([]int8, 128*97)
	var r arbor.Recipe
	for _, c := range []struct {
		m, k int
		r    *arbor.Recipe
	}{
		{0, 128, &r}, {97, 127, &r}, {96, 128, &r}, {98, 128, &r}, {97, 128, nil},
		{97, 128, &arbor.Recipe{1}}, {97, 128, &arbor.Recipe{128}},
		{int(^uint(0) >> 1), 128, &r},
	} {
		for _, fast := range []bool{false, true} {
			if p, e := packThread(a, c.m, c.k, c.r, 0, fast); p != nil || e != ErrShape {
				t.Fatal(c, e)
			}
		}
	}
	for _, w := range []int{0, 7, 127, 128} {
		clear(a)
		for i := range 65 {
			for j := range w {
				a[128*i+(j+i)%128] = 1
			}
		}
		for _, x := range []int8{-1, 2, 127, -128} {
			a[len(a)-1] = x
			for _, hint := range []int{0, -1, 65 * w} {
				for _, fast := range []bool{false, true} {
					if p, e := packThread(a, 97, 128, &r, hint, fast); p != nil || e != ErrShape {
						t.Fatal(w, x, hint, e)
					}
				}
			}
		}
	}
}

func TestThreadAllocations(t *testing.T) {
	var r arbor.Recipe
	for _, m := range []int{33, 513} {
		a := make([]int8, 128*m)
		for j := range m {
			a[j*128+(j&7)] = 1
		}
		for _, name := range []string{"thread", "fast", "greedy"} {
			n := testing.AllocsPerRun(3, func() {
				var p *Ribbon
				var e error
				if name == "thread" {
					p, e = PackThread(a, m, 128, &r, m)
				} else if name == "fast" {
					p, e = PackThreadFast(a, m, 128, &r, m)
				} else {
					p, e = PackRibbon(a, m, 128, RibbonGreedy, &r, m)
				}
				if e != nil || p.Bytes() == 0 {
					t.Fatal(e)
				}
			})
			t.Logf("%s m=%d allocations %.0f", name, m, n)
		}
	}
}

type threadEdges struct {
	boundaries, possible, line, repeated, equality, skipped int
}

// Inspect the canonical reference only. A group spans a boundary iff
// greedy on the prefix needs to extend the last group. The 4 KiB shortcut
// can fire only in a repeated group with 32 more equal rows.
func (d *threadEdges) add(p *Ribbon) {
	d.boundaries += (p.m - 1) / 32
	for row, hi := 0, len(p.data); row < p.m; {
		hi--
		k, n, w := ribDecode(p.data[hi])
		if k == ribCopy {
			hi--
			n = int(p.data[hi])
			hi -= w & 3
		} else if k != ribAcross {
			hi -= n * (w & 3)
		}
		if w <= 8 {
			end := row + n
			for boundary := (row/32 + 1) * 32; boundary <= end && boundary < p.m; boundary += 32 {
				before := boundary - row
				if k != ribCopy && before == 4 || before == 255 {
					continue
				}
				d.possible++
				if k == ribCopy && before >= 16 && before <= 223 && boundary+32 <= p.m {
					d.equality++
					if end >= boundary+32 {
						d.skipped++
					}
				}
				if boundary < end {
					if k == ribCopy {
						d.repeated++
					} else {
						d.line++
					}
				}
			}
		}
		row += n
	}
}

func TestThreadAudit(t *testing.T) {
	if os.Getenv("FMATRIX_THREAD_AUDIT") != "1" {
		t.Skip("optional matrix fixtures")
	}
	table := func(name string) [][]string {
		file, e := os.Open("../../results/row-order/ribbon/" + name + ".csv")
		if e != nil {
			t.Fatal(e)
		}
		defer file.Close()
		rows, e := csv.NewReader(file).ReadAll()
		if e != nil {
			t.Fatal(e)
		}
		return rows[1:]
	}
	integer := func(s string) int {
		v, e := strconv.Atoi(s)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	digest := func(b []byte) string { x := sha256.Sum256(b); return hex.EncodeToString(x[:]) }
	cases, plans := table("cases"), table("plans")
	if len(cases) != 42 || len(plans) != 8*len(cases) {
		t.Fatal("fixtures")
	}
	rows, logical, backing, tail := 0, 0, 0, 0
	var edges threadEdges
	for i, c := range cases {
		m := integer(c[1])
		raw, e := os.ReadFile("../../build/row-groups-inputs/" + c[0] + ".pmm1")
		end := 64 + 128*m + 512
		at := end + (16*m+31)&^31
		if e != nil || len(raw) < at+arbor.Size*arbor.Choices || digest(raw[64:end]) != c[7] ||
			digest(raw[end:end+16*m]) != c[8] || digest(raw[at:at+arbor.Size*arbor.Choices]) != c[15] {
			t.Fatal("input", c[0], e)
		}
		a, b := make([]int8, 128*m), make([]int8, 512)
		for j := range a {
			a[j] = int8(raw[64+j])
		}
		for j := range b {
			b[j] = int8(raw[end-512+j])
		}
		r := (*arbor.Recipe)(raw[at+arbor.Center*arbor.Size:])
		hint := integer(c[17])
		p, e := PackThread(a, m, 128, r, hint)
		x := plans[8*i+int(RibbonGreedy)]
		if e != nil || x[0] != c[0] || x[1] != "greedy" || p.Bytes() != integer(x[2]) ||
			digest(p.data) != x[3] || cap(p.data) != p.start+threadReserve(m, hint, 2*r.Count()) {
			t.Fatal("plan", c[0], e)
		}
		ref, e := PackRibbon(a, m, 128, RibbonGreedy, r, hint)
		if e != nil || p.signed != ref.signed || !bytes.Equal(p.data, ref.data) {
			t.Fatal("reference", c[0], e)
		}
		edges.add(ref)
		fast, e := PackThreadFast(a, m, 128, r, hint)
		if e != nil || p.signed != fast.signed || cap(p.data) != cap(fast.data) || !bytes.Equal(p.data, fast.data) {
			t.Fatal("fast", c[0], e)
		}
		dst := make([]int32, 4*m+2)
		for _, plan := range []*Ribbon{p, fast} {
			clear(dst)
			dst[0], dst[len(dst)-1] = -3, 7
			var work [514]uint32
			work[0], work[513] = 9, 13
			if e = plan.Mul4(dst[1:len(dst)-1], b, work[1:513]); e != nil {
				t.Fatal(c[0], e)
			}
			if dst[0] != -3 || dst[len(dst)-1] != 7 || work[0] != 9 || work[513] != 13 {
				t.Fatal("guard", c[0])
			}
			for j, v := range dst[1 : len(dst)-1] {
				if v != int32(binary.LittleEndian.Uint32(raw[end+4*j:])) {
					t.Fatal("answer", c[0], j)
				}
			}
		}
		logical += len(p.data)
		backing += cap(p.data)
		if len(p.data) != cap(p.data) {
			tail += len(p.data) - p.start - 4*integer(x[12])
		}
		rows += m
		if i == 13 || i == 41 {
			t.Logf("%d cases, %d rows, %d outputs, %d logical B, %d backing B, %d moved tail B", i+1, rows, 4*rows, logical, backing, tail)
			t.Logf("%+v", edges)
		}
	}
}
