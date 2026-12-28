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

type grayReader interface {
	Bytes() int
	BackingBytes() int
	WorkLen4() int
	Mul4([]int32, []int8, []uint32) error
}

func grayPack(name string, a []int8, m int) (grayReader, error) {
	switch name {
	case "mask2":
		return PackTritMasks2(a, m, 128)
	case "mask4":
		return PackTritMasks(a, m, 128)
	case "skip2":
		return PackTritSkip2(a, m, 128)
	case "skip4":
		return PackTritSkip(a, m, 128)
	case "walk2", "walk4", "walk20":
		return PackTritWalk(a, m, 128, map[string]int{"walk2": 3, "walk4": 6, "walk20": 32}[name])
	case "delta2", "delta4", "tri2", "tri4":
		return PackTritDigits(a, m, 128, name[len(name)-1] == '2', name[0] == 'd')
	}
	return nil, ErrShape
}

// The probe verifies the products. Separately check the entire retained
// representation byte for byte against the independently built Python plans.
func TestGrayFrames(t *testing.T) {
	if os.Getenv("FMATRIX_GRAY_AUDIT") != "1" {
		t.Skip("needs the book and hold PMM1 frames")
	}
	rows := func(name string, n int) [][]string {
		f, err := os.Open("../../results/row-order/gray/" + name + ".csv")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		a, err := csv.NewReader(f).ReadAll()
		if err != nil || len(a) != n+1 {
			t.Fatal(name, len(a), err)
		}
		return a[1:]
	}
	digest := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	cases, plans := rows("cases", 56), rows("plans", 56*20)
	outputs := 0
	for ix, r := range cases {
		buf, err := os.ReadFile("../../build/row-groups-inputs/" + r[0] + ".pmm1")
		if err != nil || digest(buf) != r[13] {
			t.Fatal(r[0], err)
		}
		m, err := strconv.Atoi(r[2])
		if err != nil {
			t.Fatal(err)
		}
		a, b := make([]int8, 128*m), make([]int8, 512)
		for i := range a {
			a[i] = int8(buf[64+i])
		}
		for i := range b {
			b[i] = int8(buf[64+len(a)+i])
		}
		seen := map[string]bool{}
		for _, h := range plans[ix*20+9 : (ix+1)*20] {
			name := h[1]
			if seen[name] || h[0] != r[0] {
				t.Fatal("roster", r[0], name)
			}
			seen[name] = true
			p, err := grayPack(name, a, m)
			if err != nil {
				t.Fatal(r[0], name, err)
			}
			var data []byte
			switch v := p.(type) {
			case *TritMasks:
				data = v.data
			case *TritSkip:
				data = v.data
			case *TritWalk:
				data = v.data
			case *TritDigits:
				data = v.data
			default:
				t.Fatal(name)
			}
			if digest(data) != h[8] || strconv.Itoa(p.Bytes()) != h[2] || p.BackingBytes() != p.Bytes() || strconv.Itoa(p.WorkLen4()*4) != h[3] {
				t.Fatal("layout", r[0], name)
			}
			d, w := make([]int32, 4*m), make([]uint32, p.WorkLen4())
			for i := range d {
				d[i] = -12345678
			}
			for i := range w {
				w[i] = 0xcdef0123
			}
			if err := p.Mul4(d, b, w); err != nil {
				t.Fatal(r[0], name, err)
			}
			for i, x := range d {
				if x != int32(binary.LittleEndian.Uint32(buf[576+len(a)+4*i:])) {
					t.Fatal("product", r[0], name, i, x)
				}
			}
			outputs += len(d)
		}
	}
	t.Logf("checked %d byte streams and %d outputs", len(cases)*11, outputs)
}
