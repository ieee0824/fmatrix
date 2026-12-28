//go:build !armprobe || (armprobe && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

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

// The bank switch can lie in any of the three 9-bit fields. Cover
// every physically possible old/extra count, including both extrema
// of each bank and a histogram count that needs its ninth bit.
func TestBatchFast512Banks(t *testing.T) {
	var s batch512Tile
	var ids [128]uint16
	trials := 0
	for w := 0; w <= 128; w++ {
		if ((w+2)*171)>>9 != (w+2)/3 {
			t.Fatal("word count", w)
		}
		for h := 0; h <= min(w, 128-w); h++ {
			l := w - h
			trials++
			for _, pos := range []int{0, 255} {
				s.b.cursor[0], s.b.high[0] = uint32(l), byte(h)
				for j := range l {
					v := j
					if pos == 255 {
						v += 255 - l
					}
					s.b.row[0][j] = byte(v)
					ids[j] = uint16(v + 1)
				}
				for j := range h {
					v := j
					if pos == 255 {
						v += 256 - h
					}
					s.b.row[0][127-j] = byte(v)
					ids[l+j] = uint16(v + 256)
				}
				expected := batch512ReferenceRow(nil, ids[:w], pos)
				s.bin[w].n = 255
				size, terms := s.fastMeasure(pos, 1)
				if size != len(expected) || terms != w || s.bin[w].n != 256 ||
					int(s.width[pos]) != w || int(s.old[pos]) != size {
					t.Fatal("measure", l, h, pos)
				}
				raw := bytes.Repeat([]byte{0x53}, size+8)
				if size > 0 {
					s.fastWords(raw[4:4+size], pos, 1)
				}
				if !bytes.Equal(raw[4:4+size], expected) ||
					binary.LittleEndian.Uint32(raw) != 0x53535353 || binary.LittleEndian.Uint32(raw[4+size:]) != 0x53535353 {
					t.Fatal("packed banks", l, h, pos)
				}
			}
		}
	}
	if trials != 4225 {
		t.Fatal("bank coverage", trials)
	}
}

func TestBatchFast512Rotate(t *testing.T) {
	if unsafe.Sizeof(batch512FastMap{}) > unsafe.Sizeof(batch512Block{}) ||
		unsafe.Alignof(batch512FastMap{}) > unsafe.Alignof(batch512Block{}) {
		t.Fatal("scratch layout")
	}
	var s batch512Tile
	rng := rand.New(rand.NewPCG(43, 89))
	for trial := 0; trial < 80; trial++ {
		n := 256
		if trial > 4 {
			n = 1 + rng.IntN(n)
		}
		clear(s.bin[:])
		for i := range n {
			w := rng.IntN(129)
			switch trial {
			case 0:
				w = 128
			case 1:
				w = 1
			case 2:
				w = 0
				if i%85 == 0 {
					w = 1
				}
			case 3:
				w = i % 129
			case 4:
				w = 3
				if i%2 == 0 {
					w = 0
				}
			}
			s.width[i] = byte(w)
			s.old[i] = byte(4 * ((w + 2) / 3))
			s.bin[w].n++
		}
		low, size := s.layout(n, false)
		saved := s.tail
		count := low / 4
		if count == 0 {
			continue
		}
		expected := make([]uint32, count)
		src := make([]uint32, count)
		at := count
		for i := range n {
			num := int(s.old[i]) / 4
			at -= num
			for j := range num {
				val := uint32(at + j + 1)
				src[at+j], expected[int(s.place[i])/4+j] = val, val
			}
		}
		for _, gap := range []int{0, 1, count / 3, count / 2, count - 1, count} {
			raw := make([]uint32, 2+gap+count)
			raw[0], raw[len(raw)-1] = 0xdeadface, 0xfeedbeca
			copy(raw[1+gap:], src)
			clear(s.tail[:])
			s.fastRotate(unsafe.Slice((*byte)(unsafe.Pointer(&raw[1])), 4*(gap+count)), n, gap, count)
			if raw[0] != 0xdeadface || raw[len(raw)-1] != 0xfeedbeca {
				t.Fatal("word guard", trial, n, gap)
			}
			for i, x := range expected {
				if raw[i+1] != x {
					t.Fatal("rotate", trial, n, gap, i, x, raw[i+1])
				}
			}
			if !bytes.Equal(saved[len(saved)-size:], s.tail[len(saved)-size:]) {
				t.Fatal("headers", trial, gap)
			}
		}
	}
}

// Supply precisely controlled free intervals. At a tile boundary
// the unused suffix may have any residue modulo four.
func TestBatchFast512Split(t *testing.T) {
	var s batch512Tile
	r, extra := batch512Recipe()
	plain := &arbor.Recipe{}
	for _, n := range []int{1, 31, 32, 33, 63, 65, 129, 255, 256} {
		for mode := 0; mode < 6; mode++ {
			rec, more := plain, []byte(nil)
			if mode == 5 {
				rec, more = &r, extra
			}
			a := make([]int8, n*128)
			for i := range n {
				w := [...]int{0, (i%5 + 3) / 4, 128, (i*11 + 17) % 129, i % 5, (i*23 + 2) % 129}[mode]
				for j := range w {
					a[i*128+j] = 1
				}
			}
			expect, terms, layout := batch512Reference(a, n, rec, more)
			body := expect[(18+2*rec.Count()+len(more)+3)&^3:]
			lo, hi := layout[0].low, layout[0].high
			for _, free := range []int{0, len(body) - 1, len(body), len(body) + 1, len(body) + 2, len(body) + 3,
				2*lo - batch512FastScratch - 4, 2*lo - batch512FastScratch, 2*lo - batch512FastScratch + 4,
				2*lo - 4, 2*lo - 1, 2 * lo, 2*lo + hi, 2*lo + hi + 3} {
				if free < 0 {
					continue
				}
				raw := bytes.Repeat([]byte{0x89}, free+8)
				b := raw[4 : free+4]
				l, h, count, ok := s.fastTile(b, a, n, rec, more)
				if !ok || (l < 0) != (free < len(body)) ||
					binary.LittleEndian.Uint32(raw) != 0x89898989 || binary.LittleEndian.Uint32(raw[4+free:]) != 0x89898989 {
					t.Fatal("bounds", n, mode, free, l, h, len(body), ok)
				}
				if l >= 0 && (l != lo || h != hi || count != terms ||
					!bytes.Equal(b[:l], body[:l]) || !bytes.Equal(b[free-h:], body[l:])) {
					t.Fatal("content", n, mode, free, l, h, count, lo, hi, terms)
				}
			}
		}
	}
}

func TestBatchFast512Packed(t *testing.T) {
	r, extra := batch512Recipe()
	rng := rand.New(rand.NewPCG(5280, 171))
	for j := 2; j < 18; j++ {
		r[j] = byte(rng.Uint64())
	}
	for _, m := range []int{1, 2, 3, 31, 32, 33, 127, 254, 255, 256, 257, 513, 1027} {
		off := m % 4
		a := make([]int8, 128*m+off)[off:]
		for i := range a {
			a[i] = int8(rng.Uint64() & 1)
		}
		expect, terms, _ := batch512Reference(a, m, &r, extra)
		var data []byte
		var e error
		for _, hint := range []int{terms, 0, terms / 2, 128 * m, 128*m + 1, -1} {
			data, e = batchFast512(a, m, &r, extra, hint)
			base, be := batch512(a, m, &r, extra, hint)
			if e != nil || be != nil || !bytes.Equal(data, expect) || cap(data) != cap(base) ||
				uintptr(unsafe.Pointer(&data[0]))&3 != 0 {
				t.Fatal("packed", m, hint, e, be, cap(data), cap(base))
			}
		}
		if m == 513 {
			allocs := testing.AllocsPerRun(4, func() { data, e = batchFast512(a, m, &r, extra, terms) })
			if e != nil || allocs != 1 {
				t.Fatal("allocs", e, allocs)
			}
			t.Log("tile", unsafe.Sizeof(batch512Tile{}), "scratch reused", batch512FastScratch, "allocs", allocs)
		}
		for _, bad := range []int8{-128, -1, 2, 127} {
			a[len(a)-1] = bad
			for _, hint := range []int{-1, 0, terms, 128 * m} {
				if data, e := batchFast512(a, m, &r, extra, hint); e != ErrShape || data != nil {
					t.Fatal("validation", m, hint, bad)
				}
			}
		}
	}
}

func TestBatchFast512Audit(t *testing.T) {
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
	total, rows, terms, used, held, rounded := 0, 0, 0, 0, 0, 0
	tiles, staged, overlap, spill, rotated, large, maximum := 0, 0, 0, 0, 0, 0, 0
	rawStaged := 0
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
		got, e := batchFast512(a, m, r, extra, hint)
		start := (18 + 2*r.Count() + len(extra) + 3) &^ 3
		if e != nil || !bytes.Equal(got, want) || hint != count || cap(got) != start+batch512Reserve(m, hint) {
			t.Fatal(c[0], count, hint, len(want), len(got), e)
		}
		free := cap(got) - start
		for _, tile := range layout {
			top := free &^ 3
			staged += tile.low
			for _, w := range tile.width[:(tile.rows-1)&^31] {
				rawStaged += int(w)
			}
			if top < 2*tile.low {
				overlap++
				n := tile.rows
				b := 0
				for b < 2*tile.low-top {
					n--
					b += 4 * ((int(tile.width[n]) + 2) / 3)
				}
				maximum = max(maximum, b)
				if b <= batch512FastScratch {
					spill += b
				} else {
					large++
					rotated += tile.low / 4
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
	if total != 42 || rows != 289924 || terms != 1621812 || used != 2728781 || held != 3112089 || rounded != 3112216 {
		t.Fatal(total, rows, terms, used, held, rounded)
	}
	t.Log("cases", total, "rows", rows, "terms", terms, "bytes", used, "reserved", held, "rounded", rounded)
	t.Log("tiles", tiles, "staged", staged, "raw staged in baseline", rawStaged, "overlaps", overlap, "max overlap", maximum, "saved bytes", spill, "large", large, "moved words", rotated)
}
