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

func serial512Reference(t *testing.T, a []int8, m int, r *arbor.Recipe, extra []byte, hint int) ([]byte, int) {
	t.Helper()
	s, err := collect512(a, m, r, extra, hint)
	if err != nil {
		t.Fatal(err)
	}
	return s.pack(18+2*r.Count()+len(extra), PairsSerial), len(s.ids)
}

func TestSerialFast512Packing(t *testing.T) {
	r, extra := batch512Recipe()
	rng := rand.New(rand.NewPCG(32, 511))
	for _, m := range []int{1, 2, 31, 32, 33, 63, 64, 65, 127, 128, 129, 255, 256, 257, 513} {
		for mode := 0; mode < 6; mode++ {
			skip := (mode + m) & 3
			a := make([]int8, m*128+skip)[skip:]
			var rec arbor.Recipe
			var pairs []byte
			switch mode {
			case 0:
				// All empty, including the zero-byte low stream.
			case 1:
				for i := range a {
					a[i] = 1
				}
			case 2:
				for i := range m {
					for j := range i % 129 {
						a[128*i+j] = 1
					}
				}
			case 3, 4:
				rec, pairs = r, extra
				if mode == 4 {
					for i := range rec[2:18] {
						rec[i+2] = byte(3 + 17*i)
					}
				}
				for i := range a {
					a[i] = int8(rng.Uint64() & 1)
				}
				for i := range m {
					if i%32 == 31 || i == m-1 {
						clear(a[128*i : 128*i+128])
						a[128*i], a[128*i+1] = 1, 1
					}
				}
			case 5:
				// A full row appears only after the last 32-row boundary.
				for i := range a[len(a)-128:] {
					a[len(a)-128+i] = 1
				}
			}
			want, count := serial512Reference(t, a, m, &rec, pairs, 0)
			for _, hint := range [...]int{count, count - 1, count + 1, count / 2, 0, 128 * m, 128*m + 1, -1} {
				got, err := serialFast512(a, m, &rec, pairs, hint)
				if err != nil || !bytes.Equal(got, want) || len(got) != cap(got) ||
					len(got) != 18+2*rec.Count()+len(pairs)+m+2*count {
					t.Fatal("layout", m, mode, count, hint, len(got), cap(got), len(want), err)
				}
			}
		}
	}
}

func TestSerialFast512LateFailure(t *testing.T) {
	r, extra := batch512Recipe()
	const m = 97
	a := make([]int8, m*128)
	for j := range a {
		a[j] = 1
	}
	for _, bad := range []int8{-128, -1, 2, 127} {
		a[len(a)-1] = bad
		for _, hint := range []int{-1, 0, 128 * m, 128*m + 1} {
			if got, err := serialFast512(a, m, &r, extra, hint); got != nil || err != ErrShape {
				t.Fatal(bad, hint, err)
			}
		}
	}
}

func TestSerialFast512Storage(t *testing.T) {
	r, extra := batch512Recipe()
	const m = 513
	a := make([]int8, m*128)
	for i := range a {
		a[i] = 1
	}
	want, count := serial512Reference(t, a, m, &r, extra, 0)
	var got []byte
	var err error
	allocs := testing.AllocsPerRun(4, func() { got, err = serialFast512(a, m, &r, extra, count) })
	if err != nil || !bytes.Equal(got, want) || allocs != 1 || unsafe.Sizeof(batch512Block{}) != 5280 {
		t.Fatal(allocs, err, unsafe.Sizeof(batch512Block{}))
	}
	t.Log("scratch", unsafe.Sizeof(batch512Block{}), "heap allocations", allocs, "len/cap", len(got), cap(got))
}

func TestSerialFast512Audit(t *testing.T) {
	if os.Getenv("FMATRIX_SERIAL512_AUDIT") != "1" {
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
	rows, terms, used, blocks, rounded, high := 0, 0, 0, 0, 0, 0
	for _, c := range cases[1:] {
		m, err := strconv.Atoi(c[1])
		if err != nil {
			t.Fatal(err)
		}
		frame, err := os.ReadFile("../../build/row-groups-inputs/" + c[0] + ".pmm1")
		end := 64 + 128*m + 512
		at := end + ((16*m + 31) &^ 31)
		if err != nil || len(frame) < at+arbor.Choices*arbor.Size || digest(frame[64:end]) != c[7] ||
			digest(frame[at:at+arbor.Choices*arbor.Size]) != c[15] {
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
		want, count := serial512Reference(t, a, m, r, extra, hint)
		got, err := serialFast512(a, m, r, extra, hint)
		if err != nil || hint != count || !bytes.Equal(want, got) || cap(got) != len(want) {
			t.Fatal(c[0], err, count, hint, len(got), len(want))
		}
		// The last selector reveals whether this row used an extension.
		pos := 18 + 2*r.Count() + len(extra)
		for i := range m {
			w := int(want[len(want)-i-1])
			pos += 2 * w
			if w > 0 && binary.LittleEndian.Uint16(want[pos-2:]) >= 8*256 {
				high++
			}
		}
		if pos != len(want)-m {
			t.Fatal(c[0], "cursor mismatch")
		}
		rows += m
		terms += count
		used += len(got)
		blocks += (m + 31) / 32
		rounded += (cap(got) + 7) &^ 7
	}
	if len(cases)-1 != 42 || rows != 289924 || terms != 1621812 || used != 3554986 || blocks != 9076 {
		t.Fatal(len(cases)-1, rows, terms, used, blocks)
	}
	t.Log("cases", len(cases)-1, "rows", rows, "terms", terms, "bytes", used, "blocks", blocks, "rounded", rounded,
		"rows with a high ID", high, "ARM emit positions", 15*blocks+14*rows+5*terms+high)
}
