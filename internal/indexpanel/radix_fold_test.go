//go:build !armprobe

package indexpanel

import (
	"encoding/csv"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
)

// Compare the closed formula with every ordered split, including the
// possibility of keeping a composite radix intact on either side.
func TestRadixHeaders(t *testing.T) {
	const maxRows = 65535
	h := make([]int, maxRows+1)
	for m := 2; m <= maxRows; m++ {
		h[m] = m + 2
		floor := radixInfinity.units
		for q := 2; q*q <= m; q++ {
			if m%q != 0 {
				continue
			}
			fee := h[q] + h[m/q]
			h[m] = min(h[m], fee)
			floor = min(floor, 4+8*(q+m/q)+fee)
		}
		if radixHeaders(m) != h[m] || radixFloor(m) != floor {
			t.Fatal(m, h[m], radixHeaders(m), floor, radixFloor(m))
		}
	}
}

func foldCompare(t *testing.T, x []int8, m, k, c int) {
	t.Helper()
	a, b := newRadixGraph(m, k, c), newRadixGraph(m, k, c)
	if len(a.nodes) == 0 {
		return
	}
	a.prices(x)
	if !b.foldPrices(x, 1<<28) || !slices.Equal(a.tail, b.tail) || a.cap != b.cap {
		t.Fatal("base", m, k, c)
	}
	if !slices.Equal(a.votes, b.votes) {
		for i, v := range a.votes {
			if v != b.votes[i] {
				t.Fatal("price", m, k, c, i/k, i%k, v, b.votes[i])
			}
		}
		t.Fatal("vote length")
	}
	want := a.quoted(1<<28, true)
	if want.q == 0 || b.quoted(1<<28, true) != want {
		t.Fatal("search order", m, k, c)
	}
	if radixReject(x, m, k, c, want.cost.units+1) || !b.foldPrices(x, want.cost.units+1) {
		t.Fatal("false rejection", m, k, c, want)
	}
}

// Use groups of eight distinct binary columns, covering every column
// through length 12 including all the even-size vote ties.
func TestRadixFoldVotes(t *testing.T) {
	total := 0
	for m := 4; m <= 12; m++ {
		if len(radixNodes(m)) == 0 {
			continue
		}
		for mask := 0; mask < 1<<m; mask += 8 {
			x := make([]int8, m*8)
			for i := range x {
				x[i] = int8((mask + i%8) >> (i / 8) & 1)
			}
			for _, c := range []int{3, 11} {
				foldCompare(t, x, m, 8, c)
			}
			total += 8
		}
	}
	t.Log("columns per price", total)
}

func foldPlans(t *testing.T, x []int8, m, k int, mode RadixMode) {
	t.Helper()
	want, err := PackRadix(x, m, k, mode)
	for name, makePlan := range map[string]func([]int8, int, int, RadixMode) (*RadixPlan, error){
		"fold": PackRadixFold, "screen": PackRadixScreen,
	} {
		got, e := makePlan(x, m, k, mode)
		if e != err || !reflect.DeepEqual(want, got) {
			t.Fatal(name, m, k, mode, e, err)
		}
		if e == nil {
			radixAudit(t, got, x)
			expectColumnProduct(t, got, m, k, got.data, x)
		}
	}
}

func TestRadixFoldAdversarial(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261227, 1023))
	sizes := []int{1, 2, 4, 15, 21, 25, 27, 32, 35, 49, 60, 64, 77, 108, 147, 180, 385, 512, 768, 1000, 1050, 1728, 2197, 2520, 4096, 5313, 8124, 12960, 32768, 32771, 42840, 65520, 65535}
	for trial := 0; trial < 3*len(sizes); trial++ {
		m := sizes[trial%len(sizes)]
		k := []int{1, 7, 8, 13, 16, 33, 65, 121, 128}[trial%9]
		if m > 5000 {
			k = 9
		}
		x := make([]int8, m*k)
		for j := range k {
			width := 1 + rng.IntN(16)
			shift := 1 + rng.IntN(m)
			r := rng.Uint32()
			for i := range m {
				v := int8(r >> (i / shift % width) & 1)
				if trial >= len(sizes) && rng.IntN(64) < trial%33 {
					v ^= 1
				}
				x[i*k+j] = v
			}
		}
		for _, c := range []int{3, 11} {
			foldCompare(t, x, m, k, c)
		}
		foldPlans(t, x, m, k, RadixMode(1+trial%4))
	}
	// 255, 256 and 257 lane additions, unaligned input, tails and all bits.
	for _, m := range []int{510, 512, 514, 1024} {
		for _, k := range []int{8, 9, 15, 17, 31, 128} {
			x := make([]int8, m*k+1)[1:]
			for i := range x {
				x[i] = int8((i/k + i/k/(m/2) + i%k) & 1)
			}
			foldCompare(t, x, m, k, 3)
			foldPlans(t, x, m, k, RadixMin)
			x[len(x)-1] = -1
			foldPlans(t, x, m, k, RadixMin)
		}
	}
	foldPlans(t, []int8{2}, 1, 1, RadixMin)
	foldPlans(t, nil, 65536, 1, RadixMin)
	foldPlans(t, nil, 1, 129, RadixMin)
	foldPlans(t, []int8{1}, 1, 1, 0)
	foldPlans(t, nil, 0, 1, RadixWork)
}

func TestRadixFoldCorpus(t *testing.T) {
	root := os.Getenv("FMATRIX_FOLD_ROOT")
	if root == "" {
		t.Skip("optional prepared 64-case corpus")
	}
	file, err := os.Open(filepath.Join(root, "results/row-order/categorical/cartesian/radix/profiles.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	entries, err := csv.NewReader(file).ReadAll()
	if err != nil || len(entries) != 65 {
		t.Fatal("expected 64 fixtures", err)
	}
	for _, r := range entries[1:] {
		m, err := strconv.Atoi(r[4])
		if err != nil {
			t.Fatal(err)
		}
		k, err := strconv.Atoi(r[5])
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(root, "build/row-groups-inputs", r[0]+".pmm1"))
		if err != nil {
			t.Fatal(err)
		}
		x := make([]int8, m*k)
		for i := range x {
			x[i] = int8(b[64+i])
		}
		for _, mode := range []RadixMode{RadixMin, RadixWork} {
			foldPlans(t, x, m, k, mode)
		}
	}
}
