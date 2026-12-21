package main

import (
	matrixinput "fmatrix/internal/fixture"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestEncoders(t *testing.T) {
	const m, k, n = 144, 130, 37
	x := problem{make([]float32, m*k), make([]float32, k*n), m, k, n, 64, 32}
	for i := range x.a {
		x.a[i] = float32(i%k%7 - 3)
	}
	for i := range x.b {
		x.b[i] = float32(i%19 - 11)
	}
	if len(benchNames) != len(modes) {
		t.Fatal("unlisted method")
	}
	for _, method := range benchNames {
		req, left, ok := x.encode(method, 3)
		if method == "ternary" || method == "signs" || modes[method] >= 31 {
			if ok {
				t.Fatal("accepted unrepresentable data")
			}
			continue
		}
		if !ok || left <= 0 || word(req, 0) != modes[method] || word(req, 1) != m || word(req, 2) != k || word(req, 3) != n || word(req, 4) != 3 || word(req, 5) != 0 {
			t.Fatal(method, len(req), left, ok)
		}
	}
	req, name, ok := x.choose("auto")
	if !ok || name != "dsp" || word(req, 0) != 7 {
		t.Fatal(name)
	}
	smallest, name, ok := x.choose("memory")
	if !ok || len(smallest) > len(req) {
		t.Fatal(name)
	}
	for _, method := range []string{"dsp", "combined", "adaptive", "fused", "patch", "stripe"} {
		if other, _, yes := x.encode(method, 1); yes && len(other) < len(smallest) {
			t.Fatalf("%s shorter than %s", method, name)
		}
	}
	x.b[0] = .5
	if _, name, ok = x.choose("auto"); !ok || name != "combined" {
		t.Fatal(name)
	}
	for _, version := range []uint32{14, 15, 17, 18} {
		req, chosen, yes := x.chooseFor("memory", version)
		if !yes || minimumVersion(chosen) > version || version == 18 && chosen != "row16-combined" {
			t.Fatal(version, chosen)
		}
		for _, name := range []string{"row16", "row16-combined", "combined", "adaptive", "patch", "fused", "scaled8", "stripe"} {
			if other, _, yes := x.encode(name, 1); minimumVersion(name) <= version && yes && len(other) < len(req) {
				t.Fatal(version, name, chosen)
			}
		}
	}
	if _, _, ok = x.choose("dsp"); ok {
		t.Fatal("rounded")
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for _, values := range [][]float32{x.a, x.b} {
		for j := range values {
			values[j] = rng.Float32()*2 - 1
		}
	}
	req, name, ok = x.choose("auto")
	if !ok || name != "adaptive" || len(req) >= 4*(len(x.a)+len(x.b)) {
		t.Fatal(name)
	}
	raw, _, ok := x.choose("dense")
	if !ok || !slices.Equal(raw[24:], floats(floats(nil, x.b), x.a)) {
		t.Fatal("dense order")
	}
	for _, bad := range []string{"", "not-a-method", "patch", "fused", "combined"} {
		if _, _, ok := x.choose(bad); ok {
			t.Fatal(bad)
		}
	}
}

func TestTinyNoExpansion(t *testing.T) {
	x := problem{[]float32{math.Float32frombits(0x80000000)}, []float32{1}, 1, 1, 1, 64, 32}
	for _, name := range []string{"auto", "memory"} {
		b, kind, ok := x.choose(name)
		if !ok || kind != "stripe" || len(b) != 32 || word(b, 7) != 0x80000000 {
			t.Fatal(name, kind)
		}
	}
}

func TestBroadExponents(t *testing.T) {
	rng := rand.New(rand.NewPCG(81, 3))
	for i := 0; i < 10000; i++ {
		f := dispersed(rng)
		e := math.Float32bits(f) >> 23 & 255
		if e < 73 || e > 181 {
			t.Fatal(f)
		}
	}
}

func TestAxisSelection(t *testing.T) {
	const m, k, n = 65, 64, 73
	a, b := matrixinput.Axes(m, k, n, rand.New(rand.NewPCG(167, 42)))
	x := problem{a, b, m, k, n, 64, 32}
	if _, _, ok := x.choose("dsp"); ok {
		t.Fatal("requires scales")
	}
	for _, name := range []string{"auto", "memory", "scaled8"} {
		req, choice, ok := x.choose(name)
		if !ok || choice != "scaled8" || word(req, 0) != 15 {
			t.Fatal(name, choice)
		}
		want := 24 + 2*(m+k+n) + (66+74)*64
		if len(req) != want {
			t.Fatal(len(req), want)
		}
	}
	for _, name := range []string{"auto", "memory"} {
		_, choice, ok := x.chooseFor(name, 14)
		if !ok || choice == "scaled8" {
			t.Fatal(name, choice)
		}
	}
}

func TestSignSelection(t *testing.T) {
	const m, k, n = 65, 36, 121
	for _, distribution := range []string{"binary", "ternary", "mixed"} {
		old := *kind
		*kind = distribution
		a, b := fixture(m, k, n, rand.New(rand.NewPCG(123, 5)))
		*kind = old
		x := problem{a, b, m, k, n, 64, 32}
		for _, mode := range []string{"signs", "ternary"} {
			q, _, ok := x.encode(mode, 1)
			if !ok || word(q, 0) != modes[mode] {
				t.Fatal(distribution, mode)
			}
		}
		for _, version := range []uint32{14, 18, 19} {
			req, choice, ok := x.chooseFor("memory", version)
			if !ok || minimumVersion(choice) > version {
				t.Fatal(distribution, choice)
			}
			if version == 19 {
				for _, mode := range []string{"signs", "ternary", "dsp", "adaptive", "row16-combined"} {
					q, _, ok := x.encode(mode, 1)
					if ok && len(q) < len(req) {
						t.Fatal(distribution, choice, mode)
					}
				}
			}
		}
	}
}

func TestSparseSelection(t *testing.T) {
	const m, k, n = 65, 65, 34
	x := problem{make([]float32, m*k), make([]float32, k*n), m, k, n, 64, 32}
	for i := range m {
		x.a[i*k+i] = 255
		if i < n {
			x.b[i*n+i] = 255
		}
	}
	for _, name := range []string{"csr8", "tile8", "tile8-16", "tile8-64", "tile8-128", "tile8-separate"} {
		req, actual, ok := x.choose(name)
		if !ok || actual != name || word(req, 0) != modes[name] || minimumVersion(name) != 22 {
			t.Fatal(name)
		}
	}
	req, choice, ok := x.choose("memory")
	if !ok {
		t.Fatal(choice)
	}
	for _, name := range []string{"csr8", "tile8", "tile8-16", "tile8-64", "tile8-128", "tile8-separate"} {
		other, _, _ := x.choose(name)
		if len(other) < len(req) {
			t.Fatal(name, choice)
		}
	}
	for _, v := range []uint32{14, 19, 20, 21} {
		_, name, ok := x.chooseFor("memory", v)
		if !ok || minimumVersion(name) > v {
			t.Fatal(v, name)
		}
	}
}
