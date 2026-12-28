//go:build !armprobe || (positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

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

func halfFast512Reference(t *testing.T, a []int8, m int, r *arbor.Recipe, extra []byte) ([]byte, int) {
	t.Helper()
	// Use the original whole-matrix reference even when the public
	// entry point has been switched to halfFast512.
	s, err := collect512(a, m, r, extra, 0)
	if err != nil {
		t.Fatal(err)
	}
	return s.pack(18+2*r.Count()+len(extra), PairsHalf), len(s.ids)
}

func TestHalfFast512Packed(t *testing.T) {
	r, x := batch512Recipe()
	rng := rand.New(rand.NewPCG(512, 0x48414c46))
	for _, n := range []int{1, 2, 3, 31, 32, 33, 63, 127, 129, 255, 256, 257, 509, 512, 513, 1027} {
		for trial := range 6 {
			off := (n + trial) & 3
			a := make([]int8, off+n*128)[off:]
			rec, extra := &arbor.Recipe{}, []byte(nil)
			switch trial {
			case 0: // Full empty bucket, including count minus one = 255.
			case 1:
				for j := range a {
					a[j] = 1
				}
			case 2: // All 129 widths, in deliberately unsorted order.
				for i := range n {
					for j := range (i*53 + 19) % 129 {
						a[128*i+j] = 1
					}
				}
			case 3, 4:
				rec, extra = &r, x
				if trial == 3 {
					for j := range a {
						a[j] = int8(rng.Uint64() & 1)
					}
				} else {
					// Both extreme extra IDs and odd/even lengths.
					for i := range n {
						for j := range 2 * (i%63 + 1) {
							a[128*i+j] = 1
						}
					}
				}
			case 5:
				rec[0], rec[18], rec[19] = 1, 0, 1
				rec[2], rec[17] = 0x81, 0x55
				for j := range a {
					a[j] = int8(rng.Uint64() >> 63)
				}
			}
			want, terms := halfFast512Reference(t, a, n, rec, extra)
			start := 18 + 2*rec.Count() + len(extra)
			for _, hint := range []int{terms, 0, terms - 1, terms / 2, terms + 1, 128 * n, 128*n + 1, -1} {
				got, err := halfFast512(a, n, rec, extra, hint)
				if err != nil || !bytes.Equal(got, want) || uintptr(unsafe.Pointer(&got[start]))&1 != 0 {
					t.Fatal("stream", n, trial, hint, err, len(got), len(want))
				}
				if hint == terms && cap(got) != start+halfFast512Reserve(n, terms) ||
					hint > terms && cap(got) != len(want) {
					t.Fatal("capacity", n, trial, hint, cap(got), len(want))
				}
			}
			if n == 513 && trial == 3 {
				var data []byte
				var err error
				allocations := testing.AllocsPerRun(4, func() { data, err = halfFast512(a, n, rec, extra, terms) })
				if err != nil || allocations != 1 || !bytes.Equal(data, want) {
					t.Fatal("accurate hint", err, allocations)
				}
				t.Log("tile bytes", unsafe.Sizeof(halfFast512Tile{}), "allocations", allocations)
			}
			for _, bad := range []int8{-128, -1, 2, 127} {
				a[len(a)-1] = bad
				for _, hint := range []int{terms, 0, -1, 128 * n} {
					if got, err := halfFast512(a, n, rec, extra, hint); err != ErrShape || got != nil {
						t.Fatal("binary validation", n, trial, bad, hint)
					}
				}
			}
		}
	}
}

func TestHalfFast512Overlap(t *testing.T) {
	var s halfFast512Tile
	var r arbor.Recipe
	for _, n := range []int{1, 32, 33, 129, 255, 256} {
		a := make([]int8, 128*n)
		for i := range n {
			for j := range 128 - i%17 {
				a[i*128+j] = 1
			}
		}
		want, terms := halfFast512Reference(t, a, n, &r, nil)
		body := want[18:]
		for _, space := range []int{0, 1, terms - 1, terms, len(body) - 1, len(body), len(body) + 1,
			3*terms - 1, 3 * terms, 3*terms + 1, 4 * terms} {
			raw := bytes.Repeat([]byte{0xa7}, space+8)
			b := raw[4 : len(raw)-4]
			lo, hi, ok := s.write(b, a, n, &r, nil)
			if !ok || lo != 2*terms || lo+hi != len(body) ||
				binary.LittleEndian.Uint32(raw) != 0xa7a7a7a7 || binary.LittleEndian.Uint32(raw[4+space:]) != 0xa7a7a7a7 {
				t.Fatal("guard", n, space, terms, lo, hi)
			}
			if space >= len(body) && (!bytes.Equal(b[:lo], body[:lo]) || !bytes.Equal(b[space-hi:], body[lo:])) {
				t.Fatal("overlap", n, space, lo, hi)
			}
		}
	}
}

// In every tile mark g distinct rows with widths 0..g-1. Raising
// them by a common amount, then raising a suffix by one, fills every
// integral budget up to widths 129-g..128 without a collision.
func TestHalfFast512Reserve(t *testing.T) {
	for _, m := range []int{1, 2, 3, 31, 128, 129, 255, 256, 257, 383, 512, 513, 1025} {
		tiles := (m + 255) / 256
		for total := 0; total <= 128*m; total += max(1, m/3) {
			room := min(total, 128*m-total)
			g := make([]int, tiles)
			for j := 0; j <= 128; j++ {
				for i := range tiles {
					if j < min(256, m-256*i) && room >= j {
						g[i]++
						room -= j
					}
				}
			}
			left := total
			for _, w := range g {
				left -= w * (w - 1) / 2
			}
			seen := 0
			for i, w := range g {
				n := min(256, m-256*i)
				add := min(left, w*(129-w))
				left -= add
				var h [129]bool
				for j := range n {
					v := j + add/w
					if j >= w {
						v = min(128, left)
						left -= v
					} else if w-j <= add%w {
						v++
					}
					if !h[v] {
						h[v] = true
						seen++
					}
				}
			}
			if left != 0 || 2*total+m+tiles+2*seen != halfFast512Reserve(m, total) {
				t.Fatal("group bound not attained", m, total, left, seen)
			}
		}
	}
}

func TestHalfFast512Audit(t *testing.T) {
	if os.Getenv("FMATRIX_HALF512_AUDIT") != "1" {
		t.Skip("optional stored fixtures")
	}
	f, err := os.Open("../../results/row-order/pairs512/cases.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cases, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	digest := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	rows, terms, used, held, rounded := 0, 0, 0, 0, 0
	tiles, overlap, moved, largest := 0, 0, 0, 0
	for _, c := range cases[1:] {
		m, err := strconv.Atoi(c[1])
		if err != nil {
			t.Fatal(err)
		}
		frame, err := os.ReadFile("../../build/row-groups-inputs/" + c[0] + ".pmm1")
		end := 64 + 128*m + 512
		at := end + ((16*m + 31) &^ 31)
		if err != nil || len(frame) < at+arbor.Choices*arbor.Size || digest(frame[64:end]) != c[7] ||
			digest(frame[end:end+16*m]) != c[8] || digest(frame[at:at+arbor.Choices*arbor.Size]) != c[15] {
			t.Fatal("fixture", c[0], err)
		}
		r := (*arbor.Recipe)(frame[at+arbor.Center*arbor.Size:])
		nx := int(binary.LittleEndian.Uint16(frame[at+8:]))
		extra := frame[at+10 : at+10+2*nx]
		hint := int(binary.LittleEndian.Uint32(frame[at+4:]))
		a := make([]int8, m*128)
		for j := range a {
			a[j] = int8(frame[64+j])
		}
		want, count := halfFast512Reference(t, a, m, r, extra)
		got, err := halfFast512(a, m, r, extra, hint)
		start := 18 + 2*r.Count() + len(extra)
		if err != nil || hint != count || !bytes.Equal(got, want) || cap(got) != start+halfFast512Reserve(m, hint) {
			t.Fatal("fixture mismatch", c[0], err, hint, count)
		}
		free, pos := cap(got)-start, len(got)
		for base := 0; base < m; base += 256 {
			pos--
			groups := int(got[pos])
			n, v := 0, 0
			for range groups {
				width, size := int(got[pos-1]), int(got[pos-2])+1
				v += width * size
				n += size
				pos -= 2 + size
			}
			if n != min(256, m-base) {
				t.Fatal("tile length", n, m, base)
			}
			if free < 3*v {
				overlap++
				moved += v
				largest = max(largest, v)
			}
			free -= 2*v + 1 + 2*groups + n
			tiles++
		}
		if pos != start+2*count || free != cap(got)-len(got) {
			t.Fatal("framing", c[0])
		}
		rows += m
		terms += count
		used += len(got)
		held += cap(got)
		rounded += (cap(got) + 7) &^ 7
	}
	if len(cases)-1 != 42 || rows != 289924 || terms != 1621812 || used != 3573657 ||
		held != 3658601 || rounded != 3658736 || tiles != 1155 || overlap != 10 || moved != 26915 || largest != 8176 {
		t.Fatal("aggregate", len(cases)-1, rows, terms, used, held, rounded, tiles, overlap, moved, largest)
	}
	t.Log("cases", len(cases)-1, "rows", rows, "terms", terms, "bytes", used, "reserved", held, "rounded", rounded)
	t.Log("tiles", tiles, "overlap", overlap, "extra copy bytes", moved, "maximum", largest)
}
