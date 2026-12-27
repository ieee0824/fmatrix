//go:build !armprobe

package indexpanel

import (
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func checkRecut(t *testing.T, a []int8, k int, mode RecutMode) *RecutPlan {
	t.Helper()
	m := len(a) / k
	p, err := PackRecut(a, m, k, mode)
	if err != nil {
		t.Fatal(err)
	}
	if p.Encoded() {
		if p.WorkLen4() != 516 || p.Width() != 0 && p.Bytes() != p.countOffset()+2+3*p.Rules()+m*p.Width() {
			t.Fatal("invalid wire size")
		}
	} else if p.Bytes() != 1+m*((k+7)/8) || p.Rules() != 0 || p.Width() != 0 {
		t.Fatal("invalid fallback")
	}
	expectColumnProduct(t, p, m, k, p.data, a)
	return p
}

func TestRecut(t *testing.T) {
	rng := rand.New(rand.NewPCG(129177, 3411))
	for _, k := range []int{1, 2, 3, 6, 9, 13, 16, 31, 67, 127, 128} {
		for _, m := range []int{1, 8, 63, 65, 128, 255, 256, 257, 512, 777} {
			a := make([]int8, m*k)
			for i := range m {
				v := int8(rng.Uint32() & 1)
				for j := range k {
					if rng.IntN(max(2, k/7)) == 0 {
						v ^= 1
					}
					a[i*k+j] = v ^ int8(j&1)
				}
			}
			for mode := RecutRaw; mode <= RecutUnitTwo; mode++ {
				checkRecut(t, a, k, mode)
			}
		}
	}
	for _, v := range []int8{0, 1} {
		a := make([]int8, 128*513)
		for i := range a {
			a[i] = v
		}
		for mode := RecutRaw; mode <= RecutUnitTwo; mode++ {
			p := checkRecut(t, a, 128, mode)
			if mode < RecutUnitMany && (!p.Encoded() || p.Rules() != 0) {
				t.Fatal("constant", mode)
			}
		}
	}
	a := make([]int8, 128*513)
	for i := range a {
		a[i] = int8(rng.Uint32() & 1)
	}
	for mode := RecutRaw; mode <= RecutUnitTwo; mode++ {
		if checkRecut(t, a, 128, mode).Encoded() && mode < RecutUnitMany {
			t.Fatal("expected density guard", mode)
		}
	}
}

func TestRecutInvalid(t *testing.T) {
	for _, item := range []struct {
		a    []int8
		m, k int
		mode RecutMode
	}{
		{nil, 0, 128, 0}, {nil, 1, 0, 0}, {nil, -1, 128, 0}, {[]int8{2}, 1, 1, 0}, {[]int8{-1}, 1, 1, 0},
		{[]int8{1}, 1, 1, RecutUnitTwo + 1}, {nil, int(^uint(0) >> 1), 1, 0}, {make([]int8, 129), 1, 129, 0}, {[]int8{1}, 1, 2, 0},
	} {
		if _, e := PackRecut(item.a, item.m, item.k, item.mode); e != ErrShape {
			t.Fatal(item)
		}
	}
	for _, p := range []*RecutPlan{nil, {}} {
		if p.Mul4(nil, nil, nil) != ErrShape {
			t.Fatal("nil plan")
		}
	}
}

// Recompute every pair from scratch, name intermediate values without
// recycling and apply the chosen rule by set subtraction. This checks
// active priorities, ties, overwrite lifetimes and early termination.
func slowRecut(rows [][]int, width, floor, limit int, one bool) ([]byte, bool) {
	ids := make([]byte, 256)
	for i := range ids {
		ids[i] = byte(i)
	}
	var program []byte
	for step := 0; step < limit; step++ {
		type pair struct{ a, b int }
		scores := map[pair][2]int{}
		var count [768]int
		for _, row := range rows {
			for j, x := range row {
				count[x]++
				if one && x >= 256 {
					continue
				}
				for _, y := range row[:j] {
					p := pair{y, x}
					score := scores[p]
					score[1]++
					if len(row) > width {
						score[0]++
					}
					scores[p] = score
				}
			}
		}
		var best pair
		hi, total := 0, 0
		for p, v := range scores {
			if v[0] == 0 || v[1] < floor {
				continue
			}
			if v[0] > hi || v[0] == hi && (v[1] > total || v[1] == total && (p.a < best.a || p.a == best.a && p.b < best.b)) {
				best, hi, total = p, v[0], v[1]
			}
		}
		if hi == 0 {
			break
		}
		var taken [256]bool
		if width > 0 {
			taken[0], taken[128] = true, true
		}
		// One-level rules may only use slots unused by the initial leaves.
		if one {
			for i := 0; i < len(program); i += 3 {
				taken[program[i+1]], taken[program[i+2]] = true, true
			}
		}
		for x, v := range ids {
			if count[x] == 0 {
				continue
			}
			if !one && (x == best.a || x == best.b) && count[x] == total {
				continue
			}
			taken[v] = true
		}
		first := slices.Index(taken[:], false)
		if first < 0 {
			break
		}
		program = append(program, byte(first), ids[best.a], ids[best.b])
		for i, row := range rows {
			if slices.Contains(row, best.a) && slices.Contains(row, best.b) {
				rows[i] = append(slices.DeleteFunc(row, func(x int) bool { return x == best.a || x == best.b }), len(ids))
			}
		}
		ids = append(ids, byte(first))
	}
	if width > 0 {
		for _, row := range rows {
			if len(row) > width {
				return program, false
			}
		}
	}
	return program, true
}

func TestRecutLearner(t *testing.T) {
	rng := rand.New(rand.NewPCG(251, 128))
	for i := range 36 {
		n, k := 17+i, 5+i%9
		a := make([]int8, n*k)
		for j := range a {
			a[j] = int8(rng.Uint32() & 1)
		}
		tree := cutMST(a, n, k, true)
		for _, opts := range []recutLearner{{width: 2, floor: 1, limit: 512}, {width: 3, floor: 1, limit: 512}, {floor: 4, limit: 255}, {floor: 3, limit: 255, one: true}} {
			d := opts
			if !d.encode(&tree, a, n) {
				t.Fatal("capacity")
			}
			rows := make([][]int, n)
			for j, off := range d.at {
				for _, v := range d.rows[off+1 : off+1+int(d.rows[off]&127)] {
					rows[j] = append(rows[j], int(v))
				}
			}
			want, fit := slowRecut(rows, d.width, d.floor, d.limit, d.one)
			actual, ok := d.learn()
			if ok != fit || ok && !slices.Equal(actual, want) {
				t.Fatalf("step %d width %d one=%v got %x want %x", i, d.width, d.one, actual, want)
			}
		}
	}
}

// Optional integration test with the independent Python heap and bitsets.
// The public input matrix starts after the 32-byte frame and 32-byte case.
func TestRecutPublic(t *testing.T) {
	root := os.Getenv("FMATRIX_RECUT_CHECK")
	if root == "" {
		t.Skip("set FMATRIX_RECUT_CHECK to the directory containing the comparison CSVs")
	}
	for i, name := range []string{"raw", "once", "many", "cheap", "two", "three"} {
		f, err := os.Open(filepath.Join(root, "recut-"+name+".csv"))
		if err != nil {
			t.Fatal(err)
		}
		proof, err := csv.NewReader(f).ReadAll()
		f.Close()
		if err != nil || len(proof) != 13 {
			t.Fatal("expected 12 public rows", err)
		}
		for _, row := range proof[1:] {
			data, err := os.ReadFile(filepath.Join(root, "row-groups-inputs", "coltree-512-"+row[0]+".pmm1"))
			if err != nil {
				t.Fatal(err)
			}
			a := make([]int8, 512*128)
			for j := range a {
				a[j] = int8(data[64+j])
			}
			p := checkRecut(t, a, 128, RecutMode(i))
			if got := fmt.Sprintf("%x", sha256.Sum256(p.data[1:])); got != row[7] {
				t.Fatalf("%s %s payload: got %s rules=%d bytes=%d, want %s rules=%s bytes=%s", row[0], name, got, p.Rules(), p.Bytes(), row[7], row[3], row[6])
			}
		}
	}
}
