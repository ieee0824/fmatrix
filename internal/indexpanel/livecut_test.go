//go:build !armprobe

package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"testing"
)

var liveModes = [...]RecutMode{RecutUnitMany, RecutUnitTwo, RecutMany, RecutThreeHits, RecutTwo, RecutThree}

// A separate basis sweep tests all input columns, not just a random
// vector or the row sum. Poison the workspace on each call.
func liveBasis(t *testing.T, p *LiveCutPlan, a []int8) {
	t.Helper()
	b := make([]int8, 4*p.k)
	dst := make([]int32, 4*p.m)
	w := make([]uint32, p.WorkLen4())
	for start := 0; start < p.k; start += 4 {
		clear(b)
		for j := range min(4, p.k-start) {
			b[4*(start+j)+j] = 1
		}
		for i := range w {
			w[i] = uint32(0x6ff09f42 + start)
		}
		if e := p.Mul4(dst, b, w); e != nil {
			t.Fatal(e)
		}
		for i, v := range dst {
			j := start + i%4
			var want int32
			if j < p.k {
				want = int32(a[(i/4)*p.k+j])
			}
			if v != want {
				t.Fatal("basis", p.m, p.k, i/4, j, v, want)
			}
		}
	}
}

func checkLive(t *testing.T, a []int8, k int, mode RecutMode, rebase, basis bool) *LiveCutPlan {
	t.Helper()
	m := len(a) / k
	p, err := PackLiveCut(a, m, k, mode, rebase)
	if err != nil {
		t.Fatal(err)
	}
	q, err := PackRecutLists(a, m, k, mode)
	if err != nil || p.Encoded() != q.Encoded() || p.Width() != q.Width() || p.WorkLen4() != q.WorkLen4() || p.Rules() != q.Rules() {
		t.Fatal("shape", err)
	}
	if p.Encoded() {
		var constant bool
		for j := range k {
			v := true
			for i := 1; i < m; i++ {
				if a[i*k+j] != a[j] {
					v = false
					break
				}
			}
			constant = constant || v
		}
		if p.Common() != (rebase && (constant || mode >= RecutUnitMany)) {
			t.Fatal("common bit", m, k, mode)
		}
		old := q.countOffset() + 1
		if q.Width() != 0 {
			old++
		}
		if !bytes.Equal(p.data[p.start():], q.data[old:]) {
			t.Fatal("changed substitutions or row IDs")
		}
		w1, w2 := make([]uint32, 516), make([]uint32, 516)
		b := make([]int8, 4*k)
		for j := range b {
			b[j] = int8(29*j + 1)
		}
		for j := range w1 {
			w1[j] = 0xaa550100
			w2[j] = w1[j]
		}
		liveBuildGo(w1, b, p.data)
		if liveNativeBuild(w2, b, p.data) && !slices.Equal(w1, w2) {
			t.Fatal("native build", m, k, mode)
		}
	}
	expectColumnProduct(t, p, m, k, p.data, a)
	if p.Encoded() && basis {
		liveBasis(t, p, a)
	}
	return p
}

func TestLiveCut(t *testing.T) {
	rng := rand.New(rand.NewPCG(7378, 166819))
	var all, kept, one int
	var seen [9]int
	for _, k := range []int{1, 2, 3, 8, 15, 28, 63, 96, 127, 128} {
		for _, m := range []int{1, 2, 3, 4, 5, 7, 8, 9, 31, 64, 129, 256, 513} {
			for style := range 4 {
				a := make([]int8, k*m)
				for i := range m {
					x := int8(rng.Uint32() & 1)
					for j := range k {
						switch style {
						case 0:
							a[i*k+j] = int8(i%2) ^ int8(j%2)
						case 1, 2:
							if rng.IntN(15) == 0 {
								x ^= 1
							}
							a[i*k+j] = x ^ int8(j%2)
						case 3:
							if rng.IntN(k) < 4 {
								a[i*k+j] = 1
							}
						}
					}
					if style == 2 {
						a[i*k+k-1] = int8(m & 1)
					}
				}
				for _, mode := range liveModes {
					for _, rebase := range []bool{false, true} {
						p := checkLive(t, a, k, mode, rebase, m == 31)
						all++
						if p.Encoded() {
							kept++
							if p.Common() {
								one++
							}
							for j := 1; j <= 8; j++ {
								seen[j] += int(p.data[j])
							}
						}
					}
				}
			}
		}
	}
	for j, n := range seen[1:] {
		if n == 0 {
			t.Fatal("untested group", j+1)
		}
	}
	if one == 0 || kept == all {
		t.Fatal(all, kept, one)
	}
	t.Log("plans, encoded, common, uses", all, kept, one, seen[1:])
}

func TestLiveCutBounds(t *testing.T) {
	for _, mode := range []RecutMode{RecutPage, RecutRaw, RecutOnce, RecutTwoGo, 255} {
		if p, e := PackLiveCut([]int8{1}, 1, 1, mode, true); p != nil || e != ErrShape {
			t.Fatal("mode", mode)
		}
	}
	for _, a := range [][]int8{nil, {2}, {-1}, {0, 0}} {
		if p, e := PackLiveCut(a, 1, 1, RecutTwo, true); p != nil || e != ErrShape {
			t.Fatal("shape", a)
		}
	}
	for _, p := range []*LiveCutPlan{nil, {}} {
		if p.Mul4(nil, nil, nil) != ErrShape {
			t.Fatal("nil")
		}
	}
	for _, mode := range liveModes {
		for _, x := range []int8{0, 1} {
			a := make([]int8, 128*31)
			for i := range a {
				a[i] = x
			}
			checkLive(t, a, 128, mode, true, true)
		}
	}
}

// Optional independent comparison with the Python compiler. Each row
// checks the entire wire image, including substitutions and all IDs.
func TestLiveCutFixtures(t *testing.T) {
	var manifest [][]string
	if path := os.Getenv("FMATRIX_LIVE_IMAGES"); path != "" {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		manifest, err = csv.NewReader(f).ReadAll()
		if err != nil || len(manifest) != 721 {
			t.Fatal(len(manifest), err)
		}
	}
	n := 0
	forRecutFixture(t, func(name string, a []int8, m, k int) {
		for _, mode := range liveModes {
			for i, rebase := range []bool{false, true} {
				p := checkLive(t, a, k, mode, rebase, true)
				digest := "-"
				if p.Encoded() {
					digest = fmt.Sprintf("%x", sha256.Sum256(p.data))
				}
				if manifest != nil {
					got := []string{name, strconv.Itoa(int(mode)), strconv.Itoa(i), strconv.Itoa(p.Bytes()), digest}
					if !slices.Equal(got, manifest[n+1]) {
						t.Fatal("image", got, manifest[n+1])
					}
				}
				n++
			}
		}
	})
	t.Log("plans", n)
}
