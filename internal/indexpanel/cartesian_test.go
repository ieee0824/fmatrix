//go:build !armprobe

package indexpanel

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"testing"
)

func cartCheck(t *testing.T, a []int8, m, k int, encoded bool) {
	t.Helper()
	for mode := CartesianExpand; mode <= CartesianSplitGo; mode++ {
		p, e := PackCartesian(a, m, k, mode)
		if e != nil || p.Encoded() != encoded {
			t.Fatal(m, k, mode, "recognition", e)
		}
		expectColumnProduct(t, p, m, k, p.data, a)
		if p.Encoded() {
			b := make([]int8, k*4)
			w := make([]uint32, p.WorkLen4())
			dst := make([]int32, m*4)
			for start := 0; start < k; start += 4 {
				clear(b)
				for j := range min(4, k-start) {
					b[(start+j)*4+j] = 1
				}
				for j := range dst {
					dst[j] = 19302
				}
				if e = p.Mul4(dst, b, w); e != nil {
					t.Fatal(e)
				}
				for i, value := range dst {
					want := int32(0)
					if j := start + i%4; j < k {
						want = int32(a[i/4*k+j])
					}
					if value != want {
						t.Fatal("basis", m, k, mode, start, i, value, want)
					}
				}
			}
		}
	}
}

func cartData(radix []int, common, k int, rng *rand.Rand) ([]int8, int) {
	m := 1
	for _, n := range radix {
		m *= n
	}
	a := make([]int8, k*m)
	cols := rng.Perm(k)
	for i := range m {
		for _, j := range cols[:common] {
			a[i*k+j] = 1
		}
		q, pos := i, common
		for _, n := range radix {
			a[i*k+cols[pos+q%n]] = 1
			q /= n
			pos += n
		}
	}
	return a, m
}

func TestCartesian(t *testing.T) {
	rng := rand.New(rand.NewPCG(181231, 771238))
	seen := 0
	for _, tc := range []struct {
		d    []int
		c, k int
	}{
		{[]int{2}, 126, 128}, {[]int{3}, 2, 7}, {[]int{126}, 2, 128},
		{[]int{2, 2}, 1, 5}, {[]int{3, 3, 2, 3, 4, 4, 5, 3}, 0, 28},
		{[]int{2, 2, 2, 2, 2}, 11, 128}, {[]int{5, 4, 2, 3}, 0, 128}, {[]int{2, 3, 4, 7, 5}, 0, 32},
		{[]int{3, 3, 3, 3, 3, 3, 3, 3, 3}, 0, 28},
	} {
		a, m := cartData(tc.d, tc.c, tc.k, rng)
		cartCheck(t, a, m, tc.k, true)
		seen++
	}
	for n := range 180 {
		radix := make([]int, 3+n%2)
		for i := range radix {
			radix[i] = 2 + rng.IntN(5)
		}
		k := 28 + rng.IntN(21)
		a, m := cartData(radix, n%5, k, rng)
		cartCheck(t, a, m, k, true)
		a[(m/2)*k+rng.IntN(k)] ^= 1
		cartCheck(t, a, m, k, false)
		seen += 2
	}
	t.Log("matrices", seen)
}

func TestCartesianBounds(t *testing.T) {
	for _, a := range [][]int8{nil, {-1}, {2}, {0, 0}} {
		if p, e := PackCartesian(a, 1, 1, CartesianSplit); p != nil || e != ErrShape {
			t.Fatal("invalid values", a)
		}
	}
	if p, e := PackCartesian([]int8{0}, 1, 1, 0); p != nil || e != ErrShape {
		t.Fatal("invalid mode")
	}
	cartCheck(t, []int8{0}, 1, 1, false)
	cartCheck(t, make([]int8, 257*8), 257, 8, false)
	// Duplicate indicators with no complete group.
	cartCheck(t, []int8{1, 1, 1, 0, 0, 1}, 2, 3, false)
	// Same column weights as a valid product. Swapping two distant
	// rows makes the periods incompatible.
	rng := rand.New(rand.NewPCG(47, 922))
	a, m := cartData([]int{2, 3, 5}, 0, 12, rng)
	for i := range 12 {
		a[i], a[i+36] = a[i+36], a[i]
	}
	cartCheck(t, a, m, 12, false)
	for _, p := range []*CartesianPlan{nil, {}} {
		if p.Mul4(nil, nil, nil) != ErrShape {
			t.Fatal("empty")
		}
	}
	a, m = cartData([]int{4, 3, 5}, 0, 12, rng)
	p, _ := PackCartesian(a, m, 12, CartesianSplit)
	b, d, w := make([]int8, 48), make([]int32, m*4), make([]uint32, p.WorkLen4())
	if p.Mul4(d, b, w[:len(w)-1]) != ErrShape || p.Mul4(d, b[:47], w) != ErrShape || p.Mul4(d[1:], b, w) != ErrShape {
		t.Fatal("bad lengths")
	}
}

func TestCartesianNursery(t *testing.T) {
	path := os.Getenv("FMATRIX_NURSERY")
	if path == "" {
		t.Skip("set FMATRIX_NURSERY to the pinned UCI zip")
	}
	body, e := os.ReadFile(path)
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(body)) != "914780f5e3050895216cb91f9e4a1408f3c0813b5854d5a6d6c601c2882091dd" {
		t.Fatal("Nursery archive", e)
	}
	z, e := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if e != nil {
		t.Fatal(e)
	}
	f, e := z.Open("nursery.data")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	raw, e := io.ReadAll(f)
	if e != nil {
		t.Fatal(e)
	}
	const m, k = 12960, 28
	a := make([]int8, k*m)
	ids := map[string]int{}
	rows := bytes.Split(bytes.TrimSpace(raw), []byte{'\n'})
	if len(rows) != m {
		t.Fatal(len(rows))
	}
	for i, row := range rows {
		parts := bytes.Split(row, []byte{','})
		if len(parts) != 9 {
			t.Fatal(i)
		}
		for j, word := range parts[:8] {
			key := string(byte(j)) + string(word)
			if _, ok := ids[key]; !ok {
				ids[key] = len(ids)
			}
			a[i*k+ids[key]] = 1
		}
	}
	cartCheck(t, a, m, k, true)
	p, e := PackCartesian(a, m, k, CartesianSplit)
	if e != nil || p.Bytes() != 44 || len(ids) != 27 {
		t.Fatal("unexpected image", p.Bytes(), len(ids), e)
	}
	t.Log("rows, inputs, bytes, two table lengths, work bytes", m, len(ids), p.Bytes(), m/p.span(), p.span(), p.WorkLen4()*4)
}
