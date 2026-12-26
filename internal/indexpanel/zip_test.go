//go:build !armprobe

package indexpanel

import (
	"os"
	"testing"
)

type localProduct interface {
	Mul4([]int32, []int8, []uint32) error
	Bytes() int
	WorkLen4() int
}

func checkLocalProduct(t *testing.T, name string, p localProduct, cols []byte, seed int) {
	t.Helper()
	m := len(cols) / 16
	b := windowRight(seed)
	dst := make([]int32, 4*m+2)
	work := make([]uint32, p.WorkLen4()+2)
	for i := range work {
		work[i] = 0x78787878
	}
	dst[0], dst[len(dst)-1] = 555, 777
	if err := p.Mul4(dst[1:1+4*m:1+4*m], b, work[1:len(work)-1:len(work)-1]); err != nil {
		t.Fatal(name, err)
	}
	if dst[0] != 555 || dst[len(dst)-1] != 777 || work[0] != 0x78787878 || work[len(work)-1] != 0x78787878 {
		t.Fatal(name, "overrun")
	}
	for i := range m {
		var expected [4]int32
		for _, v := range cols[i*16 : i*16+16] {
			for c := range 4 {
				expected[c] += int32(b[4*int(v)+c])
			}
		}
		got := [4]int32(dst[1+4*i : 1+4*i+4])
		if got != expected {
			t.Fatal(name, i, cols[16*i:16*i+16], got, expected)
		}
	}
}

func localRotations() int {
	if os.Getenv("FMATRIX_ALL_LOCAL") == "1" {
		return 128
	}
	return 1
}

func TestZipEverySupport(t *testing.T) {
	for rot := range localRotations() {
		eachLocalShape(t, rot, func(cols []byte, count int) {
			m := len(cols) / 16
			for _, carry := range []bool{false, true} {
				p, err := PackZip(cols, m, 128, 16, carry)
				n := 166
				if carry {
					n = 497
				}
				if err != nil || p.Bytes() != 4*m+8*n || p.WorkLen4() != 4096 {
					t.Fatal("size", err)
				}
				for i, w := range p.words {
					packed := zipRanks(w, p.high[w>>7&511], carry)
					occupied := uint32(1<<24 - 1)
					for _, s := range [4]uint{0, 12, 26, 38} {
						id := uint32(packed >> s & 2047)
						x := (id - w) & 127
						y := x + 1 + (id >> 7)
						if id >= winPairs || y >= 24 || occupied>>x&1 == 0 || occupied>>y&1 == 0 {
							t.Fatal("rank", carry, rot, i, w, id, x, y)
						}
						occupied &^= 1<<x | 1<<y
					}
					for _, v := range cols[16*i : 16*i+16] {
						occupied &^= 1 << ((uint32(v) - w) & 127)
					}
					if occupied != 0 {
						t.Fatal("support", carry, rot, i)
					}
				}
				checkLocalProduct(t, "zip", p, cols, count+rot)
			}
		})
	}
}

func checkLocalInvalid(t *testing.T, p localProduct, m int) {
	t.Helper()
	dst, b, work := make([]int32, 4*m), windowRight(2), make([]uint32, p.WorkLen4())
	// Always prove that the other two arguments are valid. With m>1,
	// a one-row destination would hide missing input and workspace checks.
	if err := p.Mul4(dst, b, work); err != nil {
		t.Fatal("valid control", m, err)
	}
	if p.Mul4(dst[:len(dst)-1], b, work) != ErrShape {
		t.Fatal("short output")
	}
	if p.Mul4(dst, b[:len(b)-1], work) != ErrShape {
		t.Fatal("short input")
	}
	if len(work) > 0 && p.Mul4(dst, b, work[:len(work)-1]) != ErrShape {
		t.Fatal("short work")
	}
}

func TestZipInvalid(t *testing.T) {
	var z *Zip
	if z.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	row := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	for _, carry := range []bool{false, true} {
		p, err := PackZip(row, 1, 128, 16, carry)
		if err != nil {
			t.Fatal(err)
		}
		checkLocalInvalid(t, p, 1)
		checkLocalProduct(t, "zip", p, row, 3)
		for _, v := range []byte{14, 24, 64, 128} {
			row[15] = v
			if _, err := PackZip(row, 1, 128, 16, carry); err != ErrShape {
				t.Fatal("invalid", v)
			}
		}
		row[15] = 15
	}
}
