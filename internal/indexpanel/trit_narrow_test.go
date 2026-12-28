//go:build !armprobe

package indexpanel

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"testing"
)

func packNarrowFrame(n string, a []int8, m int, h []byte) (grayReader, []byte, error) {
	word := binary.LittleEndian.Uint32
	half := binary.LittleEndian.Uint16
	switch n {
	case "byte2", "byte4", "bytedual2", "bytedual4":
		id := map[string]int{"byte2": 16, "byte4": 17, "bytedual2": 18, "bytedual4": 19}[n]
		item := h[id*16:]
		off, d := int(word(item[8:])), int(half(item[6:]))
		b, e := PackTritByteBook(a, m, 128, id >= 18, int(half(item[4:])), int(word(item)), h[off:off+4*d])
		if e != nil {
			return nil, nil, e
		}
		return b, b.data, nil
	case "escaperef", "escape":
		var hints []byte
		if n == "escaperef" {
			off := int(word(h[16*5+8:]))
			hints = h[off : off+2*m]
		}
		b, e := PackTritEscape(a, m, 128, hints)
		if e != nil {
			return nil, nil, e
		}
		return b, b.data, nil
	case "five2", "five4":
		b, e := PackTritFive(a, m, 128, n == "five2")
		if e != nil {
			return nil, nil, e
		}
		return b, b.data, nil
	case "signs42", "signs44", "signs672", "signs674":
		mode := map[string]int{"signs42": 0, "signs44": 1, "signs672": 2, "signs674": 3}[n]
		b, e := PackTritSigns(a, m, 128, mode)
		if e != nil {
			return nil, nil, e
		}
		return b, b.data, nil
	}
	return nil, nil, nil
}

func TestNarrowFrames(t *testing.T) {
	if os.Getenv("FMATRIX_NARROW_AUDIT") != "1" {
		t.Skip("requires narrow and bipolar PMM1 inputs")
	}
	digest := func(buf []byte) string { return fmt.Sprintf("%x", sha256.Sum256(buf)) }
	for _, family := range []string{"narrow", "bipolar"} {
		t.Run(family, func(t *testing.T) {
			rows := func(name string) [][]string {
				f, e := os.Open("../../results/row-order/" + family + "/" + name + ".csv")
				if e != nil {
					t.Fatal(e)
				}
				defer f.Close()
				all, e := csv.NewReader(f).ReadAll()
				if e != nil {
					t.Fatal(e)
				}
				return all[1:]
			}
			panels, plans := rows("cases"), rows("plans")
			n, w := 56, 27
			if family == "bipolar" {
				n, w = 26, 18
			}
			if len(panels) != n || len(plans) != n*w {
				t.Fatal("roster")
			}
			checks := 0
			for j, r := range panels {
				frame, e := os.ReadFile("../../build/row-groups-inputs/" + r[0] + ".pmm1")
				if e != nil || digest(frame) != r[13] {
					t.Fatal(r[0], e)
				}
				m, e := strconv.Atoi(r[2])
				if e != nil {
					t.Fatal(e)
				}
				a, b := make([]int8, 128*m), make([]int8, 512)
				for i := range a {
					a[i] = int8(frame[64+i])
				}
				for i := range b {
					b[i] = int8(frame[64+len(a)+i])
				}
				h := frame[576+len(a)+(16*m+31)&^31:]
				seen := map[string]bool{}
				for _, row := range plans[j*w : (j+1)*w] {
					name := row[1]
					if row[0] != r[0] || seen[name] {
						t.Fatal("plan order", r[0], name)
					}
					p, data, e := packNarrowFrame(name, a, m, h)
					if e != nil {
						t.Fatal(r[0], name, e)
					}
					if p == nil {
						continue
					}
					seen[name] = true
					if p.BackingBytes() != p.Bytes() || strconv.Itoa(p.Bytes()) != row[2] || strconv.Itoa(4*p.WorkLen4()) != row[3] || digest(data) != row[len(row)-1] {
						t.Fatal("retained", r[0], name)
					}
					d, work := make([]int32, 4*m), make([]uint32, p.WorkLen4())
					for i := range d {
						d[i] = -1111111
					}
					for i := range work {
						work[i] = 0x3456abcd
					}
					if e = p.Mul4(d, b, work); e != nil {
						t.Fatal(r[0], name, e)
					}
					for i, x := range d {
						if x != int32(binary.LittleEndian.Uint32(frame[576+128*m+4*i:])) {
							t.Fatal("product", r[0], name, i, x)
						}
					}
					checks += len(d)
				}
				if len(seen) != 8 {
					t.Fatal("reader count", r[0], len(seen))
				}
			}
			t.Logf("%d streams, %d int32 outputs", 8*n, checks)
		})
	}
}
