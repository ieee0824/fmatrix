package main

import (
	"fmt"
	"slices"
	"testing"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func TestTimedFragileRoster(t *testing.T) {
	spec := [][2]int{{64, 0}, {64, 4}, {64, 8}, {256, 0}, {256, 8}, {1024, 0}, {1024, 8}}
	names := []string{"dense", "positive", "ready", "ready4", "flat", "raw", "primitive", "majority", "repliteral", "reptable"}
	defer single.Start()()
	if single.DoubleSequence != nil {
		names = append(names, "blas", "blas32")
	}
	jobs := timedJobs()
	if len(jobs) != len(spec) || benchpair.Changes != 4 {
		t.Fatal("roster or number of products changed")
	}
	for i, j := range jobs {
		n, changes := spec[i][0], spec[i][1]
		if j.Name != fmt.Sprintf("pooled-%d-flip%d", n, changes) || j.Group != "pooled" ||
			j.M != n || j.K != n || j.N != n {
			t.Fatal("job metadata", i, j.Name)
		}
		if n != 64 {
			continue // the real driver validates all sizes before calibration
		}
		methods := j.Methods()
		if len(methods) != len(names) {
			t.Fatal("method count", j.Name)
		}
		for k, method := range methods {
			if method.Name != names[k] || method.Run == nil || method.Setup != nil ||
				(method.Batch != nil) != (k >= 10) || method.Cap != 0 {
				t.Fatal("method", j.Name, k)
			}
			if a := testing.AllocsPerRun(3, method.Run); a != 0 {
				t.Fatalf("%s/%s: %.2f allocations per four products", j.Name, method.Name, a)
			}
		}
	}
}

func TestTimedFragileInputs(t *testing.T) {
	sums := [3][4]int64{
		{2072736, 1873584, 1741824, 1701648},
		{-3441312, -3331728, -3189312, -3645360},
		{-10001664, -9515376, -9030816, -9493776},
	}
	for _, r := range []int{8, 16, 32} {
		if testing.Short() && r == 32 {
			continue
		}
		x, err := generate(r, true, 4723)
		if err != nil {
			t.Fatal(err)
		}
		for _, flips := range []int{0, 4, 8} {
			if r != 8 && flips == 4 {
				continue
			}
			f := timedInputs(r, flips)
			if !slices.Equal(x.a, f.a) {
				t.Fatal("A changed")
			}
			if flips == 0 && !slices.Equal(x.b, f.b[0]) ||
				flips == 2*r/x.k && !slices.Equal(x.flip(), f.b[0]) {
				t.Fatal("first RHS does not match the public generator")
			}
			if flips == 0 || flips == 2*r/x.k {
				if err := x.verify(f.want[0], flips != 0); err != nil {
					t.Fatal(err)
				}
			}
			table := timedPrepare("reptable", f.a, f.n, r)
			y := make([]int64, f.n*f.n)
			for k, b := range f.b {
				for j := 0; j < k; j++ {
					if slices.Equal(b, f.b[j]) || slices.Equal(f.want[k], f.want[j]) {
						t.Fatal("repeated input or output", r, flips, j, k)
					}
				}
				if r == 8 {
					var sum int64
					for _, v := range f.want[k] {
						sum += v
					}
					if sum != sums[flips/4][k] || !slices.Equal(dense(x.a, b, f.n), f.want[k]) {
						t.Fatal("literal product", r, flips, k, sum)
					}
				}
				for i, v := range f.want[k] {
					y[i] = ^v
				}
				table.mul(y, b)
				if !slices.Equal(y, f.want[k]) || len(table.prefix) != 16 || len(table.active) != flips {
					t.Fatal("representative table", r, flips, k, len(table.prefix), len(table.active))
				}
			}
		}
	}
}

// Reuse a single prepared table as the set of correction panels changes.
// Compare to the public counting controls as well as the closed form.
func TestTimedFragileResets(t *testing.T) {
	frames := []timedFixture{timedInputs(8, 0), timedInputs(8, 4), timedInputs(8, 8)}
	for _, name := range []string{"raw", "primitive", "majority", "repliteral", "reptable"} {
		p := timedPrepare(name, frames[0].a, 64, 8)
		out := make([]int64, 64*64)
		for z, i := range []int{2, 0, 1, 0, 2, 1} {
			f := frames[i]
			b, want := f.b[z%4], f.want[z%4]
			p.mul(out, b)
			if !slices.Equal(out, want) {
				t.Fatal("stale state", name, i, z)
			}
			var ref []int64
			var err error
			switch name {
			case "raw":
				ref = dense(f.a, b, 64)
			case "primitive", "majority":
				ref, _, err = tableProduct(f.a, b, 64, 8, name == "majority")
			default:
				ref, _, err = repTableProduct(f.a, b, 64, 8, name == "reptable", false)
			}
			if err != nil || !slices.Equal(ref, out) {
				t.Fatal("counting control", name, i, z, err)
			}
		}
	}
}

func TestTimedFragileMissingResiduals(t *testing.T) {
	a, b, y := make([]int64, 64*64), make([]int64, 64*64), make([]int64, 64*64)
	for i := range a {
		a[i] = 1
	}
	for _, name := range []string{"raw", "primitive", "majority", "repliteral", "reptable"} {
		p := timedPrepare(name, a, 64, 8)
		for _, want := range []int64{64, 0, 64} {
			for i := range b {
				b[i] = 1
				if want == 0 && (i/64)%2 == 0 {
					b[i] = -1
				}
				y[i] = ^want
			}
			p.mul(y, b)
			for i, got := range y {
				if got != want {
					t.Fatal("missing or stale output", name, i, got, want)
				}
			}
		}
	}
}
