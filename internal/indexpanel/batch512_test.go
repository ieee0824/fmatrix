//go:build !armprobe || (armprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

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

// The reference intentionally has no bit planes, reused rows, in-buffer
// temporary storage, reservation hint or shared selector packing code.
func batch512ReferenceRow(dst []byte, row []uint16, pos int) []byte {
	switch len(row) {
	case 0:
		return dst
	case 1:
		return binary.LittleEndian.AppendUint32(dst, uint32(pos)<<24|uint32(row[0])<<9)
	case 2:
		return binary.LittleEndian.AppendUint32(dst, uint32(pos)<<24|uint32(row[0])|uint32(row[1])<<9)
	}
	var word uint32
	slot := (3 - len(row)%3) % 3
	for _, id := range row {
		word |= uint32(id) << (9 * slot)
		slot++
		if slot == 3 {
			dst = binary.LittleEndian.AppendUint32(dst, word)
			slot, word = 0, 0
		}
	}
	return dst
}

type batch512TestTile struct {
	width           [256]byte
	rows, low, high int
}

func batch512Reference(a []int8, m int, r *arbor.Recipe, extra []byte) ([]byte, int, []batch512TestTile) {
	nPairs := r.Count() + len(extra)/2
	buf := make([]byte, (18+2*nPairs+3)&^3)
	var tags []byte
	var tiles []batch512TestTile
	terms := 0
	for off := 0; off < m; off += 256 {
		n := min(256, m-off)
		var by [129][]int
		var rows [256][]uint16
		tile := batch512TestTile{rows: n}
		for i := range n {
			var live [511]bool
			for j, x := range a[(off+i)*128 : (off+i+1)*128] {
				live[j] = (x != 0) != r.Flipped(j)
			}
			for j := range nPairs {
				var x, y int
				if j < r.Count() {
					x, y = r.Pair(j)
				} else {
					k := 2 * (j - r.Count())
					x, y = int(extra[k]), int(extra[k+1])
				}
				if live[x] && live[y] {
					live[x], live[y], live[128+j] = false, false, true
				}
			}
			for j, bit := range live {
				if bit {
					rows[i] = append(rows[i], uint16(j+1))
				}
			}
			w := len(rows[i])
			terms += w
			by[w] = append(by[w], i)
			tile.width[i] = byte(w)
		}
		data0, h0 := len(buf), len(tags)
		tags = append(tags, 0)
		for w, list := range by {
			if len(list) == 0 {
				continue
			}
			tags[h0]++
			tag := 171
			if w != 0 {
				tag = 4*(127/3-(w-1)/3) + 2 - (w-1)%3
			}
			tags = append(tags, byte(tag), byte(len(list)-1))
			for _, i := range list {
				if w == 0 || w >= 3 {
					tags = append(tags, byte(i))
				}
				buf = batch512ReferenceRow(buf, rows[i], i)
			}
		}
		tile.low, tile.high = len(buf)-data0, len(tags)-h0
		tiles = append(tiles, tile)
	}
	for i := len(tags) - 1; i >= 0; i-- {
		buf = append(buf, tags[i])
	}
	return buf, terms, tiles
}

func TestBatch512Triples(t *testing.T) {
	var raw [128]byte
	var ids [128]uint16
	for n := 1; n <= 128; n++ {
		for old := 0; old <= n; old++ {
			for j := range n {
				if j < old {
					raw[j] = byte(255 - old + j)
					ids[j] = uint16(raw[j]) + 1
				} else {
					raw[j] = byte(256 - n + j)
					ids[j] = uint16(raw[j]) + 256
				}
			}
			for _, pos := range []int{0, 255} {
				expected := batch512ReferenceRow(nil, ids[:n], pos)
				dst := bytes.Repeat([]byte{0x5a}, len(expected)+8)
				batch512Put(dst[4:len(dst)-4], raw[:n], old, pos)
				if !bytes.Equal(dst[4:len(dst)-4], expected) ||
					binary.LittleEndian.Uint32(dst) != 0x5a5a5a5a || binary.LittleEndian.Uint32(dst[len(dst)-4:]) != 0x5a5a5a5a {
					t.Fatal("triples", n, old, pos)
				}
			}
		}
	}
}

func TestBatch512Reserve(t *testing.T) {
	for _, bound := range [][3]int{{3, 9, 12}, {7, 5, 19}, {11, 4, 339}, {519, 0, 12}} {
		bonus := 0
		for w := 0; w <= 128; w++ {
			f := 4 * ((w + 2) / 3)
			if w == 0 || w >= 3 {
				f++
			}
			slack := bound[0] + bound[1]*w - 3*f
			if slack < 0 {
				t.Fatal("negative slack", bound, w)
			}
			bonus += max(0, 6-slack)
		}
		if bonus != bound[2] {
			t.Fatal("header allowance", bound, bonus)
		}
	}
	for _, m := range []int{1, 2, 31, 32, 129, 255, 256, 257, 511, 512, 513, 1025, (1<<31 - 1025) / 1024} {
		tiles := (m + 255) / 256
		for w := 0; w <= 128; w++ {
			f := 4 * ((w + 2) / 3)
			if w == 0 || w >= 3 {
				f++
			}
			got := batch512Reserve(m, w*m)
			if got < f*m+3*tiles || got > 174*m+4*tiles {
				t.Fatal("bound", m, w, got)
			}
		}
		for _, terms := range []int{0, m - 1, m, 3*m - 1, 3 * m, 4 * m, 126 * m, 128 * m} {
			g := batch512GroupBound(m, terms)
			if g < tiles || g > min(m, 129*tiles) {
				t.Fatal("groups", m, terms, g)
			}
		}
	}
}

// Reserve two dummy original labels to make all 256 extra pairs legal.
// Extra indices 0..62 are real and index 255 may be the only match.
func batch512Recipe() (arbor.Recipe, []byte) {
	var r arbor.Recipe
	r[0] = 127
	for j := range 127 {
		r[18+2*j], r[19+2*j] = 126, 127
	}
	var x [512]byte
	for j := range 256 {
		x[2*j], x[2*j+1] = 253, 254
	}
	for j := range 62 {
		x[2*j], x[2*j+1] = byte(2*j+2), byte(2*j+3)
	}
	x[510], x[511] = 0, 1
	return r, x[:]
}

func TestBatch512Planes(t *testing.T) {
	r, x := batch512Recipe()
	if !r.Valid(128, arbor.Center) {
		t.Fatal("recipe")
	}
	rng := rand.New(rand.NewPCG(256, 511))
	for _, m := range []int{1, 2, 3, 31, 32, 33, 63, 64, 65, 95, 127, 128, 129, 255, 256, 257, 509, 511, 512, 513, 1027} {
		for mode := 0; mode < 5; mode++ {
			offset := (mode + m) % 4
			a := make([]int8, 128*m+offset)[offset:]
			rec := &arbor.Recipe{}
			var extra []byte
			switch mode {
			case 0:
				// All rows empty, including a full n-1=255 tag.
			case 1:
				for i := range a {
					a[i] = 1
				}
			case 2:
				for i := range m {
					for j := range i % 129 {
						a[i*128+j] = 1
					}
				}
			case 3:
				rec, extra = &r, x
				for i := range a {
					a[i] = int8(rng.Uint64() & 1)
				}
				for j := range m {
					if j%32 == 31 || j == m-1 {
						clear(a[j*128 : (j+1)*128])
						a[j*128] = 1
						a[j*128+1] = 1
					}
				}
			case 4:
				rec, extra = &r, x
				for i := range a {
					a[i] = 1
				}
			}
			expected, terms, _ := batch512Reference(a, m, rec, extra)
			for _, hint := range []int{terms, 0, terms / 2, 128 * m, 128*m + 1, -1} {
				data, e := batch512(a, m, rec, extra, hint)
				if e != nil || !bytes.Equal(data, expected) || uintptr(unsafe.Pointer(&data[0]))&3 != 0 {
					t.Fatal("layout", m, mode, hint, terms, len(data), len(expected), e)
				}
				start := (18 + 2*rec.Count() + len(extra) + 3) &^ 3
				if cap(data) > start+batch512Reserve(m, terms) || hint == terms && cap(data) != start+batch512Reserve(m, terms) {
					t.Fatal("reservation", m, mode, terms, hint, cap(data))
				}
			}
		}
	}
	// An invalid byte after a tile that exhausted an underestimated
	// reservation must still be found by the retry.
	a := make([]int8, 513*128)
	for i := range a {
		a[i] = 1
	}
	for _, v := range []int8{-128, -1, 2, 127} {
		a[len(a)-1] = v
		for _, hint := range []int{-1, 0, 513 * 128} {
			if data, e := batch512(a, 513, &r, x, hint); e != ErrShape || data != nil {
				t.Fatal("unvalidated byte", v, hint)
			}
		}
	}
}

func TestBatch512Storage(t *testing.T) {
	if unsafe.Sizeof(batch512Tile{}) > 8192 {
		t.Fatal("tile scratch", unsafe.Sizeof(batch512Tile{}))
	}
	r, extra := batch512Recipe()
	const m = 513
	a := make([]int8, m*128)
	for i := range a {
		a[i] = 1
	}
	_, terms, _ := batch512Reference(a, m, &r, extra)
	var buf []byte
	var e error
	allocs := testing.AllocsPerRun(4, func() { buf, e = batch512(a, m, &r, extra, terms) })
	if e != nil || allocs != 1 {
		t.Fatal(e, allocs)
	}
	t.Log("tile scratch", unsafe.Sizeof(batch512Tile{}), "heap allocations", allocs, "len/cap", len(buf), cap(buf))
}

func TestBatch512Audit(t *testing.T) {
	if os.Getenv("FMATRIX_BATCH512_AUDIT") != "1" {
		t.Skip("optional stored fixtures")
	}
	f, e := os.Open("../../results/row-order/pairs512/cases.csv")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	cases, e := csv.NewReader(f).ReadAll()
	if e != nil {
		t.Fatal(e)
	}
	digest := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	total, terms, used, held, rounded, replay, tiles, rows := 0, 0, 0, 0, 0, 0, 0, 0
	for _, c := range cases[1:] {
		m, e := strconv.Atoi(c[1])
		if e != nil {
			t.Fatal(e)
		}
		frame, e := os.ReadFile("../../build/row-groups-inputs/" + c[0] + ".pmm1")
		end := 64 + 128*m + 512
		at := end + ((16*m + 31) &^ 31)
		if e != nil || len(frame) < at+arbor.Choices*arbor.Size || digest(frame[64:end]) != c[7] ||
			digest(frame[end:end+16*m]) != c[8] || digest(frame[at:at+arbor.Choices*arbor.Size]) != c[15] {
			t.Fatal("fixture", c[0], e)
		}
		r := (*arbor.Recipe)(frame[at+arbor.Center*arbor.Size:])
		nx := int(binary.LittleEndian.Uint16(frame[at+8:]))
		extra := frame[at+10 : at+10+2*nx]
		hint := int(binary.LittleEndian.Uint32(frame[at+4:]))
		a := make([]int8, m*128)
		for j := range a {
			a[j] = int8(frame[64+j])
		}
		want, count, layout := batch512Reference(a, m, r, extra)
		got, e := batch512(a, m, r, extra, hint)
		start := (18 + 2*r.Count() + len(extra) + 3) &^ 3
		if e != nil || !bytes.Equal(got, want) || hint != count || cap(got) != start+batch512Reserve(m, hint) {
			t.Fatal(c[0], "raw references", count, hint, len(want), len(got), e)
		}
		free := cap(got) - start
		for _, tile := range layout {
			last := (tile.rows - 1) &^ 31
			tmp := free
			for i, w := range tile.width[:last] {
				tmp -= int(w)
				if tmp < tile.low {
					replay += (last - (i &^ 31)) / 32
					break
				}
			}
			tiles++
			free -= tile.low + tile.high
		}
		rows += m
		terms += count
		used += len(got)
		held += cap(got)
		rounded += (cap(got) + 7) &^ 7
		total++
	}
	if total != 42 || rows != 289924 || terms != 1621812 || used != 2728781 {
		t.Fatal(total, rows, terms, used)
	}
	t.Log("cases", total, "rows", rows, "terms", terms, "bytes", used, "reserved", held, "rounded", rounded,
		"tiles", tiles, "replayed 32-row blocks", replay)
}
