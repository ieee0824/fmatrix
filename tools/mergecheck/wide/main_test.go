package main

import (
	"bytes"
	"encoding/csv"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
)

// Independent expected values from an exact-integer implementation
// without any calls to factorgrid or the predictors in this command.
func TestReferenceCounts(t *testing.T) {
	columns := []string{"peak", "raw_full", "raw_selected", "raw_ops", "full", "selected", "operations",
		"affine_errors", "affine_ops", "center_errors", "center_ops", "cross_pairs", "combined_ops",
		"left_runs", "left_ops", "right_runs", "right_ops",
		"local_hits", "local_ring", "local_verify", "local_shift", "local_full", "local_ops"}
	cases := []struct {
		family string
		n      int
		want   []uint64
	}{
		{"patch", 16, []uint64{8436, 1666, 1026, 1300, 1394, 1026, 1428, 20, 888, 52, 2276, 70, 1534, 138, 5488, 130, 5136, 0, 314, 0, 0, 1666, 1980}},
		{"patch", 64, []uint64{546202, 76552, 17174, 21342, 30408, 17174, 22878, 80, 12384, 1156, 158788, 1606, 24902, 1894, 321216, 1678, 279744, 0, 1264, 0, 0, 76552, 77816}},
		{"kernel", 16, []uint64{1633323, 1477, 1477, 1477, 1465, 1465, 1465, 148, 5864, 20, 724, 167, 1383, 120, 4624, 256, 12016, 0, 326, 0, 0, 1477, 1803}},
		{"kernel", 64, []uint64{105296042, 32951, 32951, 32951, 25303, 25303, 25303, 2509, 336349, 80, 10704, 2777, 19478, 1606, 265408, 4096, 782272, 0, 1304, 0, 0, 32951, 34255}},
		{"wide", 16, []uint64{3336568875, 2236, 2236, 2236, 2236, 2236, 2236, 209, 8233, 80, 2896, 1140, 3992, 133, 5280, 256, 12016, 1, 501, 282, 272, 1252, 2307}},
		{"wide", 64, []uint64{3426712813737, 50272, 50272, 50272, 47632, 47632, 47632, 3520, 472928, 1280, 163264, 78593, 177383, 1863, 312384, 4090, 781120, 4, 2090, 4392, 4352, 21341, 32175}},
	}
	var b bytes.Buffer
	if err := run(&b, 64, "all", uint64(defaultSeed), true); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(cases)+1 {
		t.Fatal("incomplete CSV")
	}
	idx := make(map[string]int)
	for k, col := range rows[0] {
		idx[col] = k
	}
	for j, c := range cases {
		row := rows[j+1]
		if row[idx["family"]] != c.family || row[idx["n"]] != strconv.Itoa(c.n) ||
			row[idx["wide_theory"]] != "false" {
			t.Fatalf("bad case %v", row)
		}
		for k, name := range columns {
			p, ok := idx[name]
			if !ok {
				t.Fatal("missing", name)
			}
			got, err := strconv.ParseUint(row[p], 10, 64)
			if err != nil || got != c.want[k] {
				t.Errorf("%s n=%d %s=%s want %d", c.family, c.n, name, row[p], c.want[k])
			}
		}
	}
}

func TestControlsWrap(t *testing.T) {
	rng := rand.New(rand.NewPCG(99, 121))
	alphabet := []int64{math.MinInt64, math.MaxInt64, -3, -1, 0, 0, 1, 2, 3}
	for _, n := range []int{1, 3, 9, 10, 16} {
		for pass := range 12 {
			a, b, want := make([]int64, n*n), make([]int64, n*n), make([]int64, n*n)
			for _, v := range [][]int64{a, b} {
				for j := range v {
					switch pass {
					case 0:
						v[j] = 0
					case 1:
						v[j] = math.MinInt64
					case 2:
						v[j] = int64(rng.Uint64())
					default:
						v[j] = alphabet[rng.IntN(len(alphabet))]
					}
				}
			}
			for i := range n {
				for j := range n {
					for k := range n {
						want[i*n+j] += a[i*n+k] * b[k*n+j]
					}
				}
			}
			check := func(name string, x []int64) {
				t.Helper()
				if !slices.Equal(x, want) {
					t.Fatalf("%s n=%d pass=%d", name, n, pass)
				}
			}
			l, r := centers(a, n), predict(b, n)
			y, _ := affine(a, r, n)
			check("affine", y)
			y, _ = centered(l, b, n)
			check("center", y)
			y, _, pairs := combined(l, r, b, n)
			check("combined", y)
			var count uint64
			for k := range n {
				// Count from the actual decompositions, not from the lists.
				var e, f uint64
				for i := range n {
					if a[i*n+k] != l.u[k]+l.v[i]*indicator(slices.Contains(l.high, k)) {
						e++
					}
					if b[k*n+i] != r.u[k]+int64(i)*r.v[k] {
						f++
					}
				}
				count += e * f
			}
			if count != pairs {
				t.Errorf("pairs %d want %d", pairs, count)
			}
			y, _, _ = runs(a, b, n)
			check("left", y)
			y, _, _ = runs(transpose(b, n), transpose(a, n), n)
			check("right", transpose(y, n))
			h, _ := local(a, b, n)
			clear(y)
			for k := range n {
				for i := range n {
					for j := range n {
						y[i*n+j] += a[i*n+k] * h[k*n+j]
					}
				}
			}
			check("local", y)
		}
	}
}

func TestWideStructure(t *testing.T) {
	const root = 16
	const n = root * root
	const p = block - 2
	const scale int64 = 8 * block * block * n * n * n
	for _, seed := range []uint32{0, defaultSeed, math.MaxUint32} {
		a, b := matrices(root, "wide", seed)
		_, err := record(4, "wide", seed, true)
		if err != nil {
			t.Fatal(err)
		}
		for start := 0; start < n; start += 2 * block {
			z := start + p
			for j := range n {
				var u, v int64
				for l := range p {
					k := start + l
					w := a[j*n+k]
					u += w
					v += int64(l+1) * w
					freq := 1
					if k != 0 {
						freq = n / (k & -k)
					}
					want := 1 + scale*(2*n+int64(freq)*(1-2*parity(k&j))) + indicator(k == j)
					got := b[k*n+j] + b[z*n+j] + int64(l+1)*b[(z+1)*n+j]
					if got != want {
						t.Fatalf("uncancelled row at k=%d j=%d", k, j)
					}
				}
				if a[j*n+z] != u || a[j*n+z+1] != v {
					t.Fatal("broken column identity")
				}
				for _, row := range []int{z, z + 1} {
					value := b[row*n+j]
					if value <= 0 || value > 3*n*n*n {
						t.Fatal("auxiliary entry outside bound")
					}
					if j >= 2 && value-2*b[row*n+j-1]+b[row*n+j-2] <= 0 {
						t.Fatal("second difference")
					}
				}
			}
		}
	}
}

func TestLocalChecksAllRowsAndBits(t *testing.T) {
	const n = 10
	a, b := make([]int64, n*n), make([]int64, n*n)
	for i := range n {
		for j := range n {
			b[i*n+j] = int64(1 + i - j)
		}
		for k := range basis {
			x := indicator(i == k)
			if i >= basis {
				x = int64(k + 1)
			}
			a[i*n+k] = x
			a[i*n+basis] += int64(k) * x
			a[i*n+basis+1] += 7 * x
		}
	}
	moved, s := local(a, b, n)
	if s.hits != 1 || slices.Equal(moved, b) {
		t.Fatal("failed to find the known local relation")
	}
	for _, i := range []int{0, n - 1} {
		p := i*n + basis
		a[p] += 8 // invisible to the proposal, both inside and outside the six rows
		moved, s = local(a, b, n)
		if s.hits != 0 || !slices.Equal(moved, b) {
			t.Fatal("accepted an unverified proposal")
		}
		a[p] -= 8
	}
}

func TestInvalidCases(t *testing.T) {
	for _, c := range []struct {
		limit  int
		family string
		seed   uint64
	}{
		{8, "all", 0}, {257, "wide", 7}, {16, "other", 2}, {16, "patch", 1 << 32},
	} {
		var b bytes.Buffer
		if run(&b, c.limit, c.family, c.seed, false) == nil || b.Len() != 0 {
			t.Fatalf("accepted %+v", c)
		}
	}
	for _, c := range [][2]int64{{0, 1}, {-1, 1}, {math.MaxInt64, 2}, {math.MaxInt64, math.MaxInt64}} {
		if _, _, err := denseChecked([]int64{c[0]}, []int64{c[1]}, 1); err == nil {
			t.Fatal(c)
		}
	}
	if _, _, err := denseChecked([]int64{math.MaxInt64, 1, 1, 1}, []int64{1, 1, 1, 1}, 2); err == nil {
		t.Fatal("sum overflow")
	}
}
