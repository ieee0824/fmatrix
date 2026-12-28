//go:build !armprobe || (unfoldprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"

	"fmatrix/internal/arbor"
)

func TestUnfoldPriceWide(t *testing.T) {
	r := arbor.Recipe{1, 19: 1}
	for n := 1; n <= 127; n++ {
		a := make([]int8, 128)
		for j := range n + 1 {
			a[j] = 1
		}
		before, err := PackUnfoldPriced(a, 1, 128, &r, n, 0)
		if err != nil || int(before.data[before.Bytes()-1]) != n {
			t.Fatal("baseline", n, err)
		}
		for _, lim := range []int{7, 123} {
			p, err := PackUnfoldPriced(a, 1, 128, &r, n, lim)
			width := n
			if n&3 == 3 && n <= lim {
				width++
			}
			if err != nil || int(p.data[p.Bytes()-1]) != width || p.Bytes() != p.start+width+1 {
				t.Fatal(n, lim, err)
			}
			if width != n {
				for i, x := range p.data[p.start : p.Bytes()-1] {
					if int(x) != i {
						t.Fatal("child order", n, lim, i, x)
					}
				}
			} else if !bytes.Equal(p.data, before.data) {
				t.Fatal("extra split", n, lim)
			}
		}
	}
	for _, pack := range []func([]int8, int, int, *arbor.Recipe, int, int) (*Ribbon, error){PackUnfoldPad, PackUnfoldPriced} {
		if _, err := pack(make([]int8, 128), 1, 128, &r, 0, 127); err != ErrShape {
			t.Fatal("invalid cutoff", err)
		}
		if _, err := pack(make([]int8, 128), 1, 128, nil, -1, 7); err != ErrShape {
			t.Fatal("missing recipe", err)
		}
	}
}

func TestUnfoldPriceEdges(t *testing.T) {
	r := arbor.Recipe{5, 2: 1, 19: 1, 20: 2, 21: 3, 22: 128, 23: 129, 24: 4, 25: 130, 26: 5, 27: 131}
	for _, m := range []int{1, 2, 3, 4, 31, 32, 33, 65, 255, 256, 513} {
		for _, rec := range []*arbor.Recipe{&r, {}, {1, 19: 1}} {
			raw := make([]int8, 128*m+1)
			a := raw[1:]
			b := make([]int8, 512)
			for j := range b {
				b[j] = int8(157*j - 128)
			}
			dst, want := make([]int32, 4*m), make([]int32, 4*m)
			for i := range m {
				width := []int{0, 4, 4, 4, 6, 8, 11, 12, 16, 7, 7, 0, 124, 126, 127, 128}[i%16]
				for j := range width {
					a[128*i+j] = 1
					for lane := range 4 {
						want[4*i+lane] += int32(b[4*j+lane])
					}
				}
			}
			original, old := slices.Clone(a), *rec
			for mode := unfoldPrice; mode <= unfoldPad; mode++ {
				ref, err := packUnfold(a, m, 128, rec, -1, mode)
				if err != nil {
					t.Fatal(m, mode, err)
				}
				w := make([]uint32, ref.WorkLen4())
				for _, hint := range []int{0, 1, m, 128 * m, 128*m + 1} {
					p, e := packUnfold(a, m, 128, rec, hint, mode)
					if e != nil || p.signed != ref.signed || !bytes.Equal(ref.data, p.data) {
						t.Fatal("hint", m, mode, hint, e)
					}
					for i := range dst {
						dst[i] = 1 << 30
					}
					if e = p.Mul4(dst, b, w); e != nil || !slices.Equal(dst, want) {
						t.Fatal("product", m, mode, hint, e)
					}
				}
			}
			if old != *rec || !slices.Equal(a, original) {
				t.Fatal("input changed")
			}
			a[len(a)-1] = -1
			for mode := unfoldPrice; mode <= unfoldPad; mode++ {
				if _, err := packUnfold(a, m, 128, rec, 0, mode); err != ErrShape {
					t.Fatal("non-binary", m, mode, err)
				}
			}
		}
	}
}

// Compare against independent scalar plans. These fixture files stay
// local. The small boundary tests above always run, including in CI.
func TestUnfoldStreams(t *testing.T) {
	if os.Getenv("FMATRIX_UNFOLD_AUDIT") != "1" {
		t.Skip("optional local frames")
	}
	for _, folder := range []string{"unfold"} {
		load := func(kind string) [][]string {
			f, e := os.Open("../../results/row-order/" + folder + "/" + kind + ".csv")
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			z, e := csv.NewReader(f).ReadAll()
			if e != nil {
				t.Fatal(e)
			}
			return z[1:]
		}
		num := func(x string) int {
			n, e := strconv.Atoi(x)
			if e != nil {
				t.Fatal(e)
			}
			return n
		}
		digest := func(v []byte) string { return fmt.Sprintf("%x", sha256.Sum256(v)) }
		cases, plans := load("cases"), load("plans")
		labels := []string{"free", "one", "bank", "price", "round8", "round", "pad3", "pad7", "pad"}
		if len(cases) != 42 || len(plans) != len(cases)*len(labels) {
			t.Fatal("roster")
		}
		components := 0
		for i, row := range cases {
			c, m, hint := row[0], num(row[1]), num(row[17])
			data, e := os.ReadFile("../../build/row-groups-inputs/" + c + ".pmm1")
			end := 64 + 128*m + 512
			at := end + ((16*m + 31) &^ 31)
			if e != nil || len(data) < at+arbor.Size*arbor.Choices || digest(data[64:end]) != row[7] ||
				digest(data[end:end+16*m]) != row[8] || digest(data[at:at+arbor.Size*arbor.Choices]) != row[15] ||
				hint != int(binary.LittleEndian.Uint32(data[at:])) {
				t.Fatal(c, e)
			}
			rec := (*arbor.Recipe)(data[at+arbor.Center*arbor.Size:])
			a, b := make([]int8, 128*m), make([]int8, 512)
			for j := range a {
				a[j] = int8(data[64+j])
			}
			for j := range b {
				b[j] = int8(data[end-512+j])
			}
			dst := make([]int32, m*4)
			for mode, name := range labels {
				saved := plans[len(labels)*i+mode]
				p, err := packUnfold(a, m, 128, rec, hint, unfoldMode(mode))
				if err != nil || saved[0] != c || saved[1] != name || p.Bytes() != num(saved[2]) || p.BackingBytes() != num(saved[15]) || digest(p.data) != saved[3] {
					t.Fatal(c, name, "stream", err)
				}
				for j := range dst {
					dst[j] = 1 << 30
				}
				if e := p.Mul4(dst, b, make([]uint32, p.WorkLen4())); e != nil {
					t.Fatal(c, name, e)
				}
				for j, x := range dst {
					if x != int32(binary.LittleEndian.Uint32(data[end+4*j:])) {
						t.Fatal(c, name, j)
					}
				}
				components += len(dst)
			}
		}
		t.Log(folder, len(plans), "checked streams", components, "results")
	}
}
