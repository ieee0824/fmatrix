//go:build !armprobe

package arbor

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"math/bits"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"
)

func quickSame(t *testing.T, a []int8, m, k int) (Recipe, int) {
	t.Helper()
	got, n, err := QuickSized(a, m, k)
	want, size, err2 := DesignSized(a, m, k)
	if err != nil || err2 != nil || got != want || n != size || !got.Valid(k, Center) {
		t.Fatalf("%d×%d got %x, %d, %v want %x, %d, %v", m, k, got, n, err, want, size, err2)
	}
	b, before, extra, after, e := QuickExtended(a, m, k)
	tail, left, e2 := ExtendSized(a, m, k, &want, size)
	if e != nil || e2 != nil || b != want || before != size || !bytes.Equal(extra, tail) || after != left {
		t.Fatalf("%d×%d extended %x, %d, %v want %x, %d, %v", m, k, extra, after, e, tail, left, e2)
	}
	return got, n
}

func TestQuickSized(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261228, 128))
	for _, k := range []int{1, 7, 127, 128} {
		for _, m := range []int{1, 21, 22, 63, 64, 65, 127, 128, 129, 511} {
			a := make([]int8, m*k+7)[m%8:][:m*k]
			for i := range a {
				a[i] = int8(rng.IntN(2))
			}
			quickSame(t, a, m, k)
			a[len(a)-1] = -128
			if r, n, err := QuickSized(a, m, k); err == nil || n != 0 || r != (Recipe{}) {
				t.Fatal("non-binary final byte", m, k)
			}
			if _, _, _, _, err := QuickExtended(a, m, k); err == nil {
				t.Fatal("extension accepted invalid byte", m, k)
			}
		}
	}
	for _, shape := range [][2]int{{0, 128}, {1, 128}, {1, -1}, {1, 129}, {1 << 30, 128}} {
		if _, _, err := QuickSized(nil, shape[0], shape[1]); err == nil {
			t.Fatal("invalid dimensions", shape)
		}
	}
}

func TestQuickExtensionOrder(t *testing.T) {
	// 127 distinct pairs of frequency 12 outrank the final frequency-11
	// pair. Column 1 is followed by many inactive IDs in the compact table.
	const m = 2048
	a := make([]int8, m*MaxK)
	for i := range 11 {
		a[i*MaxK], a[i*MaxK+1] = 1, 1
	}
	for j := range 127 {
		for i := range 12 {
			row := (512 + 12*j + i) * MaxK
			a[row+40+j%88] = 1
			a[row+40+(j%88+1+j/88)%88] = 1
		}
	}
	quickSame(t, a, m, MaxK)
	base, before, extra, after, err := QuickExtended(a, m, MaxK)
	if err != nil || base.Count() != 127 || !bytes.Equal(extra, []byte{0, 1}) || before-after != 11 {
		t.Fatal("extension order", err, base.Count(), before, after, extra)
	}
}

func TestQuickTies(t *testing.T) {
	// All 128 columns tie at exactly half the rows. At 20 rows the best
	// gain is 10, at 22 it is 11. The active set doubles in ID space.
	for _, m := range []int{20, 22, 64, 130} {
		a := make([]int8, m*MaxK)
		for i := range a[:len(a)/2] {
			a[i] = 1
		}
		r, size := quickSame(t, a, m, MaxK)
		if m == 20 {
			if r.Count() != 0 || size != m*MaxK/2 {
				t.Fatal("threshold")
			}
		} else if r.Count() != 127 || size != m/2 {
			t.Fatal("full tied dictionary", m)
		}
		for j := range MaxK {
			if r.Flipped(j) {
				t.Fatal("majority tie", j)
			}
		}
		for j := range r.Count() {
			if x, y := r.Pair(j); x != 2*j || y != 2*j+1 {
				t.Fatal("unstable result", j, x, y)
			}
		}
	}
}

func TestQuickOverlap(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 10))
	for trial := range 24 {
		m := 73 + 8*trial
		a := make([]int8, m*MaxK)
		for i := range m {
			// Nested and repeated columns, inactive gaps, complements
			// and overlapping triples that can change earlier maxima.
			for j := 0; j < MaxK; j += 8 {
				x, y := int8(rng.IntN(2)), int8(rng.IntN(2))
				if j > trial*8 {
					x, y = 1, 0
				}
				copy(a[i*MaxK+j:], []int8{x, 0, y, 1 - x, x & y, x | y, 1, y})
			}
		}
		quickSame(t, a, m, MaxK)
	}
}

func TestQuickLargeCount(t *testing.T) {
	if testing.Short() {
		t.Skip("16 MiB input for the wide counter")
	}
	const m = 131072
	a := make([]int8, m*MaxK)
	for i := range m / 2 {
		a[i*MaxK], a[i*MaxK+127] = 1, 1
	}
	r, n := quickSame(t, a, m, MaxK)
	if x, y := r.Pair(0); r.Count() != 1 || x != 0 || y != 127 || n != 65536 {
		t.Fatal("counter width", r, n)
	}
}

type quickInput struct {
	name, band string
	m, terms   int
	a          []int8
	want       Recipe
}

func quickFixtures(t testing.TB, visit func(quickInput)) {
	t.Helper()
	if os.Getenv("FMATRIX_QUICK_AUDIT") != "1" {
		t.Skip("optional local arbor fixtures")
	}
	f, err := os.Open("../../results/row-order/bias/cases.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) != 43 {
		t.Fatal("case list", err)
	}
	for _, row := range rows[1:] {
		read := func(index int) int {
			v, err := strconv.Atoi(row[index])
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		name, m := row[0], read(1)
		if m <= 0 || m > 65536 || read(2) != MaxK {
			t.Fatal("shape", name)
		}
		raw, err := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		end := 64 + m*MaxK + 512
		at := end + ((m*16 + 31) &^ 31)
		if err != nil || len(raw) < at+Choices*Size ||
			fmt.Sprintf("%x", sha256.Sum256(raw[64:end])) != row[7] ||
			fmt.Sprintf("%x", sha256.Sum256(raw[at:at+Choices*Size])) != row[15] {
			t.Fatal("input or recipe", name, err)
		}
		in := quickInput{name: name, band: row[9], m: m, a: make([]int8, m*MaxK), terms: 2*read(17) + read(18)}
		copy(in.want[:], raw[at+Center*Size:at+(Center+1)*Size])
		for i := range in.a {
			in.a[i] = int8(raw[64+i])
		}
		visit(in)
	}
}

func TestQuickAudit(t *testing.T) {
	seen, rows, terms := 0, 0, 0
	quickFixtures(t, func(in quickInput) {
		r, n := quickSame(t, in.a, in.m, MaxK)
		if !bytes.Equal(r[:], in.want[:]) || n != in.terms {
			t.Fatal("frozen recipe or term count", in.name)
		}
		seen++
		rows += in.m
		terms += n
	})
	t.Log("fixtures, rows, terms", seen, rows, terms)
}

// Count intersection words independently from the optimized search. Use
// original IDs throughout. The general search also verifies stale heap
// offers, so its number here is a lower bound. Extension counts compare
// only initializing candidates, before both use the shared heap.
type quickWork struct {
	general, quick, replay, shared int
}

func (w *quickWork) count(in quickInput) {
	r := in.want
	words := (in.m + 63) / 64
	var freq [extendIDs]int
	var rows [extendIDs][]uint64
	var block [extendIDs]uint64
	data := make([]uint64, words*extendIDs)
	for j := range rows {
		rows[j], data = data[:words], data[words:]
	}
	for i := range words {
		lo, hi := 64*i, min(in.m, 64*i+64)
		extendBlock(&block, in.a[lo*MaxK:hi*MaxK])
		for j, x := range block[:MaxK] {
			if r.Flipped(j) {
				x ^= ^uint64(0) >> (64 - (hi - lo))
			}
			rows[j][i] = x
			freq[j] += bits.OnesCount64(x)
		}
	}
	pairs := func() int {
		n := 0
		for _, v := range freq {
			if v >= extendMin {
				n++
			}
		}
		return n * (n - 1) / 2
	}
	last := MaxK + min(r.Count(), MaxK-2)
	w.general += words * (last*(last-1)/2 + r.Count())
	w.quick += words * pairs()
	for i := range r.Count() {
		x, y := r.Pair(i)
		parent := MaxK + i
		for j, v := range rows[x] {
			both := v & rows[y][j]
			rows[parent][j] = both
			freq[parent] += bits.OnesCount64(both)
		}
		if freq[x] != freq[parent] && freq[y] != freq[parent] {
			for z, f := range freq[:parent] {
				if z == x || z == y || f < extendMin {
					continue
				}
				cx := extendCommon(rows[x], rows[z])
				cy := extendCommon(rows[y], rows[z])
				if cx != 0 && cy != 0 && cx != f && cy != f {
					if parent == extendIDs-1 {
						w.shared += words
					} else {
						w.quick += words
					}
				}
			}
		}
		freq[x] -= freq[parent]
		freq[y] -= freq[parent]
		for j, v := range rows[parent] {
			rows[x][j] ^= v
			rows[y][j] ^= v
		}
	}
	if last == extendIDs-1 && r.Count() == MaxK-1 {
		w.replay += words * pairs()
	}
}

func TestQuickWork(t *testing.T) {
	sums := map[string]*quickWork{"public": {}, "columns": {}, "piece": {}, "held": {}, "all": {}}
	quickFixtures(t, func(in quickInput) {
		band := in.band
		if strings.HasPrefix(band, "piece") {
			band = "piece"
		} else if band != "public" && band != "columns" {
			band = "held"
		}
		var w quickWork
		w.count(in)
		for _, name := range []string{band, "all"} {
			s := sums[name]
			s.general += w.general
			s.quick += w.quick
			s.replay += w.replay
			s.shared += w.shared
		}
	})
	for _, name := range []string{"public", "columns", "piece", "held", "all"} {
		t.Logf("%s %+v", name, *sums[name])
	}
}

func BenchmarkQuickSized(b *testing.B) {
	quickFixtures(b, func(in quickInput) {
		for _, method := range []struct {
			name string
			run  func([]int8, int, int) (Recipe, int, error)
		}{{"general", DesignSized}, {"quick", QuickSized}} {
			b.Run(strings.TrimPrefix(in.name, "arbor-")+"/"+method.name, func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(in.a)))
				var r Recipe
				var n int
				var err error
				for b.Loop() {
					r, n, err = method.run(in.a, in.m, MaxK)
				}
				if err != nil || r != in.want || n != in.terms {
					b.Fatal("wrong recipe", in.name, err)
				}
			})
		}
	})
}

func BenchmarkQuickExtended(b *testing.B) {
	quickFixtures(b, func(in quickInput) {
		want, remaining, err := ExtendSized(in.a, in.m, MaxK, &in.want, in.terms)
		if err != nil {
			b.Fatal(err)
		}
		replay := func(a []int8, m, k int) (Recipe, int, []byte, int, error) {
			r, n, e := QuickSized(a, m, k)
			if e != nil {
				return Recipe{}, 0, nil, 0, e
			}
			ids, left, e := ExtendSized(a, m, k, &r, n)
			return r, n, ids, left, e
		}
		for _, method := range []struct {
			name string
			run  func([]int8, int, int) (Recipe, int, []byte, int, error)
		}{{"replay", replay}, {"shared", QuickExtended}} {
			b.Run(strings.TrimPrefix(in.name, "arbor-")+"/"+method.name, func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(in.a)))
				var r Recipe
				var n, left int
				var extra []byte
				var err error
				for b.Loop() {
					r, n, extra, left, err = method.run(in.a, in.m, MaxK)
				}
				if err != nil || r != in.want || n != in.terms || left != remaining || !bytes.Equal(extra, want) {
					b.Fatal("wrong extended recipe", in.name, err)
				}
			})
		}
	})
}
