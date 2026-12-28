//go:build !armprobe

package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"testing"
)

func checkDirect(t *testing.T, a []int8, dual, guards bool) []byte {
	t.Helper()
	m := len(a) / 128
	size, mode, slots := m, TritHalf, 256
	if !dual {
		size, mode, slots = 2*m, TritSplit, 512
	}
	for _, x := range a {
		if x != 0 {
			size += 2
		}
	}
	want := make([]byte, size)
	got := make([]byte, size)
	if !tritBookBasis(want, a, m, slots, dual, nil) ||
		!tritBookTile(got, a, m, slots, dual, nil) || !bytes.Equal(got, want) {
		t.Fatal("basis vs tile", m, dual, size)
	}
	p, err := PackTrit(a, m, 128, mode, size, nil)
	if err != nil || !bytes.Equal(p.data, want) {
		t.Fatal("legacy", m, dual, size, err)
	}
	if dual {
		ref, err := PackTrit(a, m, 128, TritRefZero, size, nil)
		if err != nil || !bytes.Equal(ref.data, want) {
			t.Fatal("ref zero", m, size, err)
		}
	}
	clear(got)
	if !tritDirect(got, a, m, dual) || !bytes.Equal(got, want) {
		t.Fatal("direct", m, dual, size)
	}
	if guards {
		for align := 4; align < 8; align++ {
			for delta := -2; delta <= 2; delta++ {
				if size+delta < 0 {
					continue
				}
				end := align + size + delta
				backing := bytes.Repeat([]byte{0xd3}, end+8)
				if tritDirect(backing[align:end], a, m, dual) != (delta == 0) {
					t.Fatal("length", m, dual, size, delta)
				}
				if !bytes.Equal(backing[:align], bytes.Repeat([]byte{0xd3}, align)) ||
					!bytes.Equal(backing[end:], bytes.Repeat([]byte{0xd3}, 8)) ||
					delta == 0 && !bytes.Equal(backing[align:end], want) {
					t.Fatal("guard or payload", m, dual, size, delta)
				}
			}
		}
	}
	return got
}

func TestTritDirect(t *testing.T) {
	for _, dual := range []bool{false, true} {
		for n := 0; n <= 128; n++ {
			var input [3*128 + 3]int8
			a := input[n&3 : n&3+384]
			for j := range n {
				a[j], a[128+127-j], a[256+(53*j+7)&127] = 1, -1, 1-2*int8(j&1)
			}
			before := input
			checkDirect(t, a, dual, true)
			if input != before {
				t.Fatal("input changed", n, dual)
			}
		}
		for _, m := range []int{1, 15, 16, 17, 33, 4096} {
			a := make([]int8, 128*m)
			for i := range m {
				for j := range (37 * i) % 129 {
					a[128*i+j] = 1 - 2*int8((i+j)&1)
				}
			}
			got := checkDirect(t, a, dual, m < 64)
			if m == 17 {
				alloc := testing.AllocsPerRun(100, func() {
					if !tritDirect(got, a, m, dual) {
						t.Fatal("allocation check failed")
					}
				})
				if alloc != 0 {
					t.Fatal("allocated", alloc)
				}
			}
		}
		if tritDirect(nil, nil, 0, dual) ||
			tritDirect([]byte{0}, make([]int8, 127), 1, dual) ||
			tritDirect(make([]byte, 259), make([]int8, 128), 1, dual) ||
			tritDirect(nil, make([]int8, 128), 1, dual) ||
			tritDirect(nil, nil, 4097, dual) {
			t.Fatal("shape", dual)
		}
	}
}

func TestTritDirectAudit(t *testing.T) {
	if os.Getenv("FMATRIX_TRIT_DIRECT_AUDIT") != "1" {
		t.Skip("optional local development frames")
	}
	read := func(name string) [][]string {
		f, err := os.Open("../../results/row-order/book/" + name + ".csv")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		rows, err := csv.NewReader(f).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows[1:]
	}
	hash := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	cases, plans := read("cases"), read("plans")
	if len(cases) != 26 || len(plans) != 20*len(cases) {
		t.Fatal("development roster")
	}
	var rows, matched int
	for i, c := range cases {
		m, err := strconv.Atoi(c[2])
		if err != nil || m < 1 || m > 4096 {
			t.Fatal("rows", c[0])
		}
		f, err := os.ReadFile("../../build/row-groups-inputs/" + c[0] + ".pmm1")
		if err != nil || hash(f) != c[13] {
			t.Fatal("frame", c[0], err)
		}
		a := make([]int8, 128*m)
		for j, v := range f[64 : 64+128*m] {
			a[j] = int8(v)
		}
		rows += m
		for _, dual := range []bool{false, true} {
			body := checkDirect(t, a, dual, false)
			digest := hash(body)
			for _, id := range [...]int{9, 10, 11, 12, 16, 17, 18, 19} {
				p := plans[20*i+id]
				if (p[9] == "1") != dual || p[11] != "0" {
					continue
				}
				if p[0] != c[0] || p[16] != digest || p[7] != strconv.Itoa(len(body)) {
					t.Fatal("pre-existing bytes", c[0], p[1])
				}
				matched++
			}
		}
	}
	if rows != 34738 || matched != 32 {
		t.Fatal("totals", rows, matched)
	}
	t.Log("rows", rows, "layouts", 2*len(cases), "no-update hashes", matched)
}
