package ternplan

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"math/rand/v2"
	"os"
	"reflect"
	"strconv"
	"testing"
)

func TestMethods(t *testing.T) {
	var w Workspace
	for _, m := range []int{1, 7, 16, 31, 257} {
		a := make([]int8, 128*m)
		r := rand.New(rand.NewPCG(uint64(m), 173))
		if m > 1 {
			for i := range a {
				a[i] = int8(r.IntN(3)) - 1
			}
		}
		shared, err := w.Search(a, m, Shared)
		if err != nil {
			t.Fatal(m, err)
		}
		for _, mode := range []Mode{Separate, Unscreened, Pairs} {
			other, err := w.Search(a, m, mode)
			if err != nil {
				t.Fatal(m, mode, err)
			}
			for i, x := range shared {
				if mode == Pairs && i >= int(LUT2) {
					continue
				}
				if !reflect.DeepEqual(x, other[i]) {
					t.Fatal(m, i, mode, "different candidates")
				}
			}
		}
		for i, c := range shared {
			if c.Method != Method(i) || c.Bytes <= 0 || c.Right() > c.Method.Limit() {
				t.Fatal(m, i, "bounds")
			}
			plan, err := c.Pack(a, m)
			if err != nil || plan.Bytes() != c.Bytes || plan.WorkLen4()*4 != c.Right() {
				t.Fatal(m, i, err)
			}
			b := make([]int8, 512)
			for i := range b {
				b[i] = int8(r.Uint32())
			}
			d := make([]int32, 4*m)
			if err := plan.Mul4(d, b, make([]uint32, plan.WorkLen4())); err != nil {
				t.Fatal(err)
			}
			for k, v := range d {
				var want int32
				for j := range 128 {
					want += int32(a[(k/4)*128+j]) * int32(b[4*j+k%4])
				}
				if v != want {
					t.Fatal(m, i, k, v, want)
				}
			}
		}
		if _, err := shared.Best(1, true); err != ErrChoice {
			t.Fatalf("admitted 1 byte")
		}
		a[0] = 2
		if _, err := w.Search(a, m, Shared); err == nil {
			t.Fatal("not ternary")
		}
	}
}

func TestTieBreak(t *testing.T) {
	var v List
	for i := range Count {
		v[i] = Candidate{Method: i, Slots: 128, Bytes: 100, Scan: 300}
	}
	want := func(k Method, actual bool) {
		t.Helper()
		a, err := v.Best(2048, actual)
		if err != nil || a.Method != k {
			t.Fatalf("got %v %v, want %v", a.Method, err, k)
		}
	}
	want(Plain2, false)
	v[Plain4].Bytes--
	want(Plain2, false)
	want(Plain4, true)
	v[Plain2].Slots = 130
	want(PDual2, false)
	v[Plain4].Slots = 257
	want(PDual2, true)
	v[LUT2].Build = 1
	v[LUT2].Scan = 298
	want(LUT2, false)
}

func TestChoices(t *testing.T) {
	if os.Getenv("FMATRIX_TERNPLAN_AUDIT") != "1" {
		t.Skip("requires both cohorts of local signed frames")
	}
	nint := func(s string) int {
		x, e := strconv.Atoi(s)
		if e != nil {
			t.Fatal(e)
		}
		return x
	}
	hash := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	bytesOf := func(s []byte) []int8 {
		out := make([]int8, len(s))
		for i, x := range s {
			out[i] = int8(x)
		}
		return out
	}
	var w Workspace
	var programs, choices, outputs int
	for _, family := range []string{"book", "hold"} {
		read := func(name string) [][]string {
			f, e := os.Open("../../results/row-order/" + family + "/" + name + ".csv")
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			rows, e := csv.NewReader(f).ReadAll()
			if e != nil {
				t.Fatal(e)
			}
			return rows[1:]
		}
		plans, selected := read("plans"), read("selected")
		for j, r := range read("cases") {
			c, m := r[0], nint(r[2])
			data, e := os.ReadFile("../../build/row-groups-inputs/" + c + ".pmm1")
			if e != nil || hash(data) != r[13] {
				t.Fatal(c, e)
			}
			end := 64 + m*128
			a, b := bytesOf(data[64:end]), bytesOf(data[end:end+512])
			expect := data[end+512 : end+512+16*m]
			all, e := w.Search(a, m, Shared)
			if e != nil {
				t.Fatal(c, e)
			}
			for i, k := range all {
				p := plans[20*j+9+i]
				if p[0] != c || p[1] != k.Method.String() || p[14] != hash(k.Program) || p[15] != hash(k.Hints) ||
					nint(p[3]) != k.Terms || nint(p[7]) != k.Bytes || nint(p[8]) != k.Right() || nint(p[10]) != k.Slots || nint(p[11])*4 != len(k.Program) {
					t.Fatal(c, k.Method, "unexpected program")
				}
				programs++
				v, e := k.Pack(a, m)
				if e != nil {
					t.Fatal(c, k.Method, e)
				}
				y := make([]int32, 4*m)
				if e := v.Mul4(y, b, make([]uint32, v.WorkLen4())); e != nil {
					t.Fatal(e)
				}
				for j, x := range y {
					if x != int32(binary.LittleEndian.Uint32(expect[4*j:])) {
						t.Fatal(c, k.Method, j, x)
					}
				}
				outputs += len(y)
			}
			for _, pick := range selected[12*j : 12*j+12] {
				if pick[2] != "book" {
					continue
				}
				k, e := all.Best(nint(pick[1]), pick[3] == "actual")
				if e != nil || pick[0] != c || pick[4] != k.Method.String() || nint(pick[5]) != k.Build || nint(pick[6]) != k.Scan ||
					nint(pick[7]) != k.Instructions() || nint(pick[8]) != k.Bytes || nint(pick[9]) != k.Right() {
					t.Fatal(c, pick, e)
				}
				choices++
			}
			for _, mode := range []Mode{Small, SmallPairs} {
				small, e := w.Search(a, m, mode)
				if e != nil {
					t.Fatal(c, mode, e)
				}
				for i, v := range all {
					if v.Method.Limit() == 2048 && (mode == Small || v.Method < LUT2) {
						if !reflect.DeepEqual(small[i], v) {
							t.Fatal(c, mode, i, "two-KiB plan changed")
						}
					} else if small[i].Slots != 0 {
						t.Fatal(c, mode, i, "extra candidate")
					}
				}
			}
			for _, mode := range []Mode{Separate, Unscreened} {
				q, e := w.Search(a, m, mode)
				if e != nil || !reflect.DeepEqual(all, q) {
					t.Fatal(c, mode, e)
				}
			}
		}
	}
	if programs != 392 || choices != 224 || outputs != 4*7*(34738+66494) {
		t.Fatal(programs, choices, outputs)
	}
	t.Log("programs", programs, "choices", choices, "outputs", outputs)
}
