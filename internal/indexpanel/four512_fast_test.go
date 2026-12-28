//go:build !armprobe || (reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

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
	"unsafe"

	"fmatrix/internal/arbor"
)

// Apply each replacement to a single row, then use the original
// whole-matrix writer. Keep this independent of the bit masks.
func fourFast512Reference(t *testing.T, a []int8, m int, r *arbor.Recipe, program []byte) (pairsRows, []byte) {
	t.Helper()
	s := pairsRows{at: make([]int, m+1)}
	for i := range m {
		var live [256]bool
		for j, v := range a[128*i : 128*i+128] {
			live[j+1] = (v == 1) != r.Flipped(j)
		}
		for j := range r.Count() {
			x, y := r.Pair(j)
			if live[x+1] && live[y+1] {
				live[x+1], live[y+1], live[129+j] = false, false, true
			}
		}
		for j := 0; j < len(program); j += 3 {
			x, y, z := program[j], program[j+1], program[j+2]
			v := live[x] && live[y]
			if v {
				live[x], live[y] = false, false
			}
			if live[z] {
				t.Fatal("conflict in reference", i, j)
			}
			live[z] = v
		}
		for j, v := range live {
			if v {
				s.ids = append(s.ids, uint16(j))
			}
		}
		s.at[i+1] = len(s.ids)
	}
	start := (18 + 2*r.Count() + len(program) + 3) &^ 3
	return s, s.pack(start, PairsFour)
}

func TestFourFast512Packed(t *testing.T) {
	r, _ := batch512Recipe()
	rng := rand.New(rand.NewPCG(512, 0x464f5552))
	for _, n := range []int{1, 2, 3, 31, 32, 33, 63, 127, 129, 255, 256, 257, 509, 512, 513, 1027} {
		for trial := range 8 {
			off := (n + trial) & 3
			a := make([]int8, n*128+off)[off:]
			rec, program := &arbor.Recipe{}, []byte(nil)
			switch trial {
			case 0: // Zero terms, including the n-1=255 tag.
			case 1:
				for j := range a {
					a[j] = 1
				}
			case 2: // All 129 widths in a permuted order.
				for i := range n {
					for j := range (i*53 + 19) % 129 {
						a[128*i+j] = 1
					}
				}
			case 3:
				rec, program = &r, []byte{1, 2, 255, 3, 4, 254, 5, 6, 253}
				for j := range a {
					a[j] = int8(rng.Uint64() & 1)
				}
			case 4:
				rec, program = &r, []byte{1, 2, 1, 3, 4, 4}
				for i := range n {
					for j := range 2 * (i%63 + 1) {
						a[128*i+j] = 1
					}
				}
			case 5:
				rec[0], rec[18], rec[19] = 1, 0, 1
				rec[2], rec[17] = 0x81, 0x55
				for j := range a {
					a[j] = int8(rng.Uint64() >> 63)
				}
			case 6: // 772 bytes in the reverse stream of a full tile.
				for i := range n {
					a[128*i] = 1
					if i%256 != 255 {
						a[128*i+127] = 1
					}
				}
			case 7:
				rec, program = &r, []byte{2, 3, 255}
				for i := range n {
					a[128*i], a[128*i+1], a[128*i+2], a[128*i+125] = 1, 1, 1, 1
				}
			}
			rows, want := fourFast512Reference(t, a, n, rec, program)
			terms := len(rows.ids)
			start := (18 + 2*rec.Count() + len(program) + 3) &^ 3
			for _, hint := range []int{terms, 0, terms - 1, terms / 2, terms + 1, 128 * n, 128*n + 1, -1} {
				got, err := fourFast512(a, n, rec, program, hint)
				if err != nil || !bytes.Equal(got, want) || uintptr(unsafe.Pointer(&got[start]))&3 != 0 {
					t.Fatal("stream", n, trial, hint, err, len(got), len(want))
				}
				if hint == terms && cap(got) != start+fourFast512Reserve(n, terms) ||
					hint > terms && cap(got) != len(want) {
					t.Fatal("capacity", n, trial, hint, cap(got), len(want))
				}
			}
			if n == 513 && trial == 3 {
				var data []byte
				var err error
				allocations := testing.AllocsPerRun(4, func() { data, err = fourFast512(a, n, rec, program, terms) })
				if err != nil || allocations != 1 || !bytes.Equal(data, want) {
					t.Fatal("accurate hint", err, allocations)
				}
				t.Log("tile bytes", unsafe.Sizeof(fourFast512Tile{}), "allocations", allocations)
			}
			for _, bad := range []int8{-128, -1, 2, 127} {
				a[len(a)-1] = bad
				for _, hint := range []int{terms, 0, -1, 128 * n} {
					if got, err := fourFast512(a, n, rec, program, hint); err != ErrShape || got != nil {
						t.Fatal("binary validation", n, trial, bad, hint)
					}
				}
			}
		}
	}
}

func TestFourFast512Conflict(t *testing.T) {
	r, _ := batch512Recipe()
	const n = 513
	a := make([]int8, 128*n)
	for j := range 128 * (n - 1) {
		a[j] = 1
	}
	a[128*(n-1)] = 1
	// A hit allows z=x, but the final row keeps x on a miss.
	for _, hint := range []int{-1, 0, 1, 128 * n} {
		if got, err := fourFast512(a, n, &r, []byte{1, 2, 1}, hint); err != ErrShape || got != nil {
			t.Fatal("late conflict", hint)
		}
	}
}

func TestFourFast512Overlap(t *testing.T) {
	var s fourFast512Tile
	if unsafe.Sizeof(s) != 6792 || unsafe.Sizeof(fourFast512Map{}) > unsafe.Sizeof(s.b.row) ||
		unsafe.Sizeof(*s.tail()) > unsafe.Sizeof(s.b.mask) ||
		unsafe.Offsetof(s.b.row)%unsafe.Alignof(fourFast512Map{}) != 0 {
		t.Fatal("scratch layout")
	}
	var r arbor.Recipe
	for _, n := range []int{1, 31, 32, 33, 127, 129, 255, 256} {
		for trial := range 3 {
			a := make([]int8, 128*n)
			low := 0
			for i := range n {
				w := 128 - i%17
				switch trial {
				case 1:
					w = (i*13 + i/3) % 29
				case 2:
					w = (i*i + 17*i + 11) % 129
					if i%3 == 1 {
						w = i % 4
					}
				}
				if w >= 3 {
					low += (w + 3) &^ 3
				}
				for j := range w {
					a[128*i+j] = 1
				}
			}
			rows, want := fourFast512Reference(t, a, n, &r, nil)
			body := want[20:]
			for _, space := range []int{0, 1, low - 1, low, len(body) - 1, len(body), len(body) + 1, 2*low - 4097, 2*low - 4096, 2*low - 4095, 2*low - 1, 2 * low, 2*low + 1} {
				if space < 0 {
					continue
				}
				raw := bytes.Repeat([]byte{0xa7}, space+8)
				b := raw[4 : 4+space]
				l, h, u, ok := s.write(b, a, n, &r, nil)
				if !ok || l != low || l+h != len(body) || u != len(rows.ids) ||
					binary.LittleEndian.Uint32(raw) != 0xa7a7a7a7 || binary.LittleEndian.Uint32(raw[4+space:]) != 0xa7a7a7a7 {
					t.Fatal("guard", n, trial, space, l, h, u)
				}
				if space >= len(body) && (!bytes.Equal(b[:l], body[:l]) || !bytes.Equal(b[space-h:], body[l:])) {
					t.Fatal("overlap", n, trial, space, l, h)
				}
			}
		}
	}
}

// Exact largest row payload over all width vectors with a given sum.
// Excludes the per-tile and per-group headers.
func fourFast512RowMax(m, terms int) int {
	switch {
	case terms <= 5*m:
		return m + terms + 3*(terms/5)
	case terms <= 125*m:
		return 4*m + terms - (terms-5*m)%4
	}
	return 129 * m
}

func TestFourFast512RowMax(t *testing.T) {
	var row [129]int
	for w := range row {
		v := writer512{mode: PairsFour}
		v.normal(0, make([]uint16, w))
		row[w] = v.lo + v.hi
	}
	best := []int{0}
	for m := 1; m <= 12; m++ {
		next := make([]int, m*128+1)
		for j, old := range best {
			for w, cost := range row {
				next[j+w] = max(next[j+w], old+cost)
			}
		}
		for terms, exact := range next {
			if fourFast512RowMax(m, terms) != exact || fourFast512Reserve(m, terms) < exact+3 {
				t.Fatal("row maximum", m, terms, exact)
			}
		}
		best = next
	}
}

// For each supporting line, pay the part of a two-byte group header
// that the slack at its first row cannot cover. Check every width.
func TestFourFast512Reserve(t *testing.T) {
	for _, line := range [][4]int{{5, 8, 5, 34}, {4, 1, 1, 93}, {129, 0, 1, 8}, {11, 5, 4, 16}, {59, 17, 16, 180}, {123, 33, 32, 680}, {141, 3, 4, 20}} {
		a, b, d, bonus := line[0], line[1], line[2], line[3]
		total := 0
		for w := 0; w <= 128; w++ {
			cost := 1 + w
			if w >= 4 {
				cost = 1 + 4*((w+3)/4)
			}
			slack := a + b*w - d*cost
			if slack < 0 {
				t.Fatal("line", line, w)
			}
			total += max(0, 2*d-slack)
		}
		if total != bonus {
			t.Fatal("bonus", line, total)
		}
	}
	// Two rows, with either one or two headers. This also checks
	// the sign of the integer divisions near both corners.
	for i := 0; i <= 128; i++ {
		for j := 0; j <= 128; j++ {
			s := pairsRows{at: []int{0, i, i + j}, ids: make([]uint16, i+j)}
			need := len(s.pack(0, PairsFour))
			if fourFast512Reserve(2, i+j) < need {
				t.Fatal("pair", i, j, need)
			}
		}
	}
}

func TestFourFast512Audit(t *testing.T) {
	if os.Getenv("FMATRIX_FOUR512_AUDIT") != "1" {
		t.Skip("optional stored fixtures")
	}
	read := func(path string) [][]string {
		f, err := os.Open("../../results/row-order/" + path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		rows, err := csv.NewReader(f).ReadAll()
		if err != nil || len(rows) != 43 {
			t.Fatal(path, err, len(rows))
		}
		return rows[1:]
	}
	number := func(s string) int {
		n, err := strconv.Atoi(s)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	digest := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	type counts struct {
		rows, terms, used, held, round, tiles, overlap, bytes, rotations, rotated int
		prefix, lower, worst, distance                                            int
		scatter, stage, place                                                     int
	}
	var stats [2]counts
	cases, programs := read("pairs512/cases.csv"), read("reclaim/programs.csv")
	for ix, c := range cases {
		p := programs[ix]
		prog, err := hex.DecodeString(p[5])
		if err != nil || c[0] != p[1] || len(prog) != 3*number(p[4]) {
			t.Fatal(c[0], err)
		}
		m := number(c[1])
		frame, err := os.ReadFile("../../build/row-groups-inputs/" + c[0] + ".pmm1")
		end := 64 + 128*m + 512
		at := end + ((16*m + 31) &^ 31)
		if err != nil || len(frame) < at+arbor.Choices*arbor.Size || digest(frame[64:end]) != c[7] ||
			digest(frame[at:at+arbor.Choices*arbor.Size]) != c[15] {
			t.Fatal("fixture", c[0], err)
		}
		r := (*arbor.Recipe)(frame[at+arbor.Center*arbor.Size:])
		a := make([]int8, 128*m)
		for j := range a {
			a[j] = int8(frame[64+j])
		}
		for mode, program := range [][]byte{nil, prog} {
			n := number(p[2+mode])
			rows, want := fourFast512Reference(t, a, m, r, program)
			got, err := fourFast512(a, m, r, program, n)
			start := (18 + 2*r.Count() + len(program) + 3) &^ 3
			if err != nil || len(rows.ids) != n || !bytes.Equal(got, want) || cap(got) != start+fourFast512Reserve(m, n) {
				t.Fatal(c[0], mode, len(rows.ids), n, len(got), len(want), err)
			}
			s := &stats[mode]
			s.rows += m
			s.terms += n
			s.used += len(got)
			s.held += cap(got)
			s.round += (cap(got) + 7) &^ 7
			free := cap(got) - start
			lower := fourFast512RowMax(m, n) + 3*((m+255)/256)
			if free < lower {
				t.Fatal("below universal lower bound", c[0])
			}
			s.prefix += start
			s.lower += lower
			s.distance += free - lower
			s.worst = max(s.worst, int(int64(free-lower)*1_000_000/int64(lower)))
			// Dynamic instruction positions in just the three A32
			// helpers. Count a skipped conditional slot as one.
			blocks := (m + 31) / 32
			s.scatter += (136+14*((128+r.Count()+3)/4))*blocks + 6*n
			s.stage += 17 * blocks
			for base := 0; base < m; base += 256 {
				size := min(256, m-base)
				v := writer512{mode: PairsFour}
				v.tile(&rows, base, size)
				at := (free &^ 3) - v.lo
				calls := 1
				if at < v.lo {
					cut, split := at, base+size
					for cut < v.lo {
						split--
						if w := len(rows.row(split)); w >= 3 {
							cut += (w + 3) &^ 3
						}
					}
					if cut-at > 4096 {
						s.rotations++
						s.rotated += v.lo
						calls = 0
					} else {
						s.overlap++
						s.bytes += cut - at
						if split > base {
							calls++
						}
					}
				}
				s.place += 14 * calls
				for i := base; i < base+size; i++ {
					w := len(rows.row(i))
					q := (w + 3) / 4
					stage, place := 31+4*q, 21+4*q
					switch w {
					case 0:
						stage, place = 17, 19
					case 1, 2:
						stage, place = 20, 19
					case 3, 4:
						stage = 31
					}
					s.stage += stage
					if calls > 0 {
						s.place += place
					}
				}
				s.tiles++
				free -= v.lo + v.hi
			}
			if free != cap(got)-len(got) {
				t.Fatal("tail", c[0])
			}
		}
	}
	if stats[0].terms != 2315302 || stats[1].terms != 2193227 {
		t.Fatal("different fixtures", stats)
	}
	for i, s := range stats {
		t.Log([]string{"original", "reclaim"}[i], "rows", s.rows, "terms", s.terms, "used", s.used, "held", s.held, "round", s.round,
			"tiles", s.tiles, "scratch", s.overlap, s.bytes, "maps", s.rotations, s.rotated,
			"prefix", s.prefix, "lower body", s.lower, "delta", s.distance, "max ppm", s.worst,
			"scatter", s.scatter, "stage", s.stage, "place", s.place)
	}
}
