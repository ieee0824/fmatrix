package main

import (
	matrixinput "fmatrix/internal/fixture"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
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
		if sumMode(modes[method]) || blockMode(modes[method]) || slabMode(modes[method]) || batchMode(modes[method]) || projectionMode(modes[method]) || method == "ternary" || method == "signs" || modes[method] >= 31 && modes[method] <= 34 || modes[method] == 52 {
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
	if !ok || name != "dsp-slab" || word(req, 0) != 21 {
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
	if _, name, ok = x.choose("auto"); !ok || name != "row16-combined" {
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
	if !ok || name != "adaptive24" || len(req) >= 4*(len(x.a)+len(x.b)) {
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

func TestNewDenseLoopSelection(t *testing.T) {
	const m, k, n = 128, 64, 128
	rng := rand.New(rand.NewPCG(393, 217))
	a, b := matrixinput.Normal(m, k, n, rng)
	x := problem{a, b, m, k, n, 64, 32}
	for _, name := range []string{"auto", "memory"} {
		older, oldf, ok := x.chooseFor(name, 24)
		newer, newf, yes := x.chooseFor(name, 25)
		if !ok || !yes || oldf != "adaptive24" || newf != "vector4-w32-24" || !slices.Equal(older[4:], newer[4:]) {
			t.Fatal(name, oldf, newf)
		}
	}
	// An exponent range of 180 with no removable low fraction bits.
	for _, data := range [][]float32{a, b} {
		for i := range data {
			data[i] = math.Float32frombits((rng.Uint32() & 0x807fffff) | 1 | uint32(30+180*(i%2))<<23)
		}
	}
	for _, name := range []string{"auto", "memory"} {
		req, chosen, ok := x.chooseFor(name, 25)
		if !ok || chosen != "vector4-w32h128" || len(req) != 24+4*k*(m+n) {
			t.Fatal(name, chosen, len(req))
		}
	}
}

func TestAutoMatchesLargePairedSupports(t *testing.T) {
	const m, k, n = 512, 128, 512
	x := problem{make([]float32, m*k), make([]float32, k*n), m, k, n, 64, 32}
	for i := range m {
		for l := range k {
			if (i+7*(l/2))%3 == 0 {
				x.a[i*k+l] = float32(130 + (i+l)%125)
				x.b[l*n+i] = x.a[i*k+l]
			}
		}
	}
	req, name, ok := x.chooseFor("auto", 25)
	if !ok || name != "pair8-match" || word(req, 0) != 33 {
		t.Fatal(name)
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
		expected := "scaled8-slab"
		if name == "scaled8" {
			expected = name
		}
		if !ok || choice != expected || word(req, 0) != modes[expected] {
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

func TestAutoAcrossVersions(t *testing.T) {
	const m, k, n = 65, 64, 73
	x := problem{make([]float32, m*k), make([]float32, k*n), m, k, n, 64, 32}
	for i := range x.a {
		x.a[i] = float32(i%2*2 - 1)
	}
	for i := range x.b {
		x.b[i] = float32((i/3)%2*2 - 1)
	}
	check := func(v uint32, want string) {
		t.Helper()
		req, choice, ok := x.chooseFor("auto", v)
		if !ok || choice != want || word(req, 0) != modes[want] || minimumVersion(choice) > v {
			t.Fatalf("v%d: %s want %s", v, choice, want)
		}
	}
	check(14, "dsp")
	check(16, "dsp-slab")
	check(19, "signs")
	for i := range x.a {
		x.a[i] = 0
	}
	check(22, "dsp-slab")
	a, b := matrixinput.Axes(m, k, n, rand.New(rand.NewPCG(167, 42)))
	x.a, x.b = a, b
	check(15, "scaled8")
	check(16, "scaled8-slab")
}

func TestPairedSelection(t *testing.T) {
	const m, k, n = 67, 129, 71
	x := problem{make([]float32, m*k), make([]float32, k*n), m, k, n, 64, 32}
	for i := range m {
		for l := range k {
			if (i+7*(l/2))%5 == 0 {
				x.a[i*k+l] = float32(1 + (i+k*l)%255)
				x.b[l*n+i] = x.a[i*k+l]
			}
		}
	}
	comp, _, ok := x.choose("pair8")
	full, _, all := x.choose("pair8-full")
	if !ok || !all || word(comp, 0) != 33 || word(full, 0) != 34 || word(comp, 6) != 2 || !slices.Equal(comp[4:], full[4:]) {
		t.Fatal("pair8 wire")
	}
	if v, selected, ok := x.choose("memory"); !ok || len(v) > len(comp) || minimumVersion(selected) > 23 {
		t.Fatal(selected, len(v))
	}
	if _, selected, ok := x.chooseFor("memory", 22); !ok || minimumVersion(selected) > 22 {
		t.Fatal(selected)
	}
}

func TestQuadPayloadEquivalence(t *testing.T) {
	const m, k, n = 37, 127, 273
	rng := rand.New(rand.NewPCG(239, 561))
	x := problem{make([]float32, m*k), make([]float32, k*n), m, k, n, 64, 32}
	for _, v := range [][]float32{x.a, x.b} {
		for i := range v {
			v[i] = rng.Float32() - .5
		}
	}
	for i, name := range []string{
		"scalar4", "vector4", "scalar4-24", "vector4-24",
		"vector4-w16", "vector4-w32", "vector4-w64", "vector4-w32h16", "vector4-w32h128", "scalar4-w32",
		"vector4-w16-24", "vector4-w32-24", "vector4-w64-24", "vector4-w32h16-24",
	} {
		control := "packed"
		if strings.HasSuffix(name, "-24") {
			control = "adaptive24"
		}
		version := uint32(24)
		if i >= 4 {
			version = 25
		}
		raw, ref, valid := x.encode(control, 1)
		req, selected, ok := x.choose(name)
		_, left, _ := x.encode(name, 1)
		if !ok || !valid || name != selected || minimumVersion(name) != version || word(req, 0) != uint32(35+i) || ref != left || !slices.Equal(raw[4:], req[4:]) {
			t.Fatal(name, control, left, ref)
		}
	}
}

func TestMatchWireDepthAndPlan(t *testing.T) {
	const m, k, n = 64, 7, 64
	x := problem{make([]float32, m*k), make([]float32, k*n), m, k, n, 64, 32}
	for i := range m {
		for l := range 4 {
			if i/32 == l%2 {
				x.a[i*k+l] = float32(200 + l)
				x.b[l*n+i] = float32(200 + l)
			}
		}
	}
	req, name, ok := x.choose("pair8-match")
	if !ok || name != "pair8-match" || word(req, 0) != 33 || word(req, 2) != 4 || minimumVersion(name) != 23 {
		t.Fatal(name, ok)
	}
	plan := x.describe(req, name)
	if plan.K != k || plan.WireK != 4 || plan.Input != 4*(m+n)*k || plan.Encoded != len(req)-24 {
		t.Fatal(plan)
	}
	for _, original := range []string{"pair8", "pair8-match"} {
		body, _, ok := x.choose(original)
		batch, chosen, valid := x.choose(original + "-2x2")
		if !ok || !valid || chosen != original+"-2x2" || minimumVersion(chosen) != 26 ||
			word(batch, 0) != 52 || !slices.Equal(body[4:], batch[4:]) ||
			x.describe(body, original).WireK != x.describe(batch, chosen).WireK {
			t.Fatal(original, chosen, ok, valid)
		}
	}
	if _, old, ok := x.chooseFor("memory", 22); !ok || minimumVersion(old) > 22 {
		t.Fatal("old firmware", old)
	}
	if r, n, ok := x.choose("memory"); !ok || len(r) > len(req) {
		t.Fatal(n, len(r), len(req))
	}
}

func TestAutoSparseWork(t *testing.T) {
	const m, k, n = 128, 128, 128
	x := problem{make([]float32, m*k), make([]float32, k*n), m, k, n, 64, 32}
	check := func(v uint32, want string) {
		req, name, ok := x.chooseFor("auto", v)
		if !ok || name != want || minimumVersion(name) > v || word(req, 0) != modes[want] {
			t.Fatal(v, name, want)
		}
	}
	for i := range m {
		x.a[i*k+i] = 255
		x.b[i*n+i] = 254
	}
	check(22, "csr8")
	check(23, "csr8")
	// Co-located nonzeros, with a symmetric prefix.
	for i := range m {
		for l := range k {
			value := float32(0)
			if (i+7*(l/2))%3 == 0 {
				value = float32(130 + (i+l)%125)
			}
			x.a[i*k+l] = value
			x.b[l*n+i] = value
		}
	}
	check(23, "pair8")
	if _, name, ok := x.chooseFor("auto", 22); !ok || minimumVersion(name) > 22 {
		t.Fatal(name)
	}
	for i := range x.a {
		x.a[i] = float32((i*41+i/127*17)%255 + 1)
		x.b[i] = float32((i*29+i/113*43)%255 + 1)
	}
	if _, name, ok := x.chooseFor("auto", 23); !ok || name == "csr8" || name == "pair8" {
		t.Fatal(name)
	}
}

func TestPanel4Commands(t *testing.T) {
	const m, k, n = 137, 65, 267
	a, b := matrixinput.Normal(m, k, n, rand.New(rand.NewPCG(19, 83)))
	x := problem{a, b, m, k, n, 64, 32}
	for i, name := range []string{"vector4-w32h128-24", "panel4", "panel4-24"} {
		req, choice, ok := x.choose(name)
		if !ok || choice != name || word(req, 0) != uint32(49+i) || minimumVersion(name) != 26 {
			t.Fatal(name)
		}
		switch name {
		case "vector4-w32h128-24":
			other, _, _ := x.encode("adaptive24", 1)
			if !slices.Equal(req[4:], other[4:]) {
				t.Fatal("changed control format")
			}
		case "panel4":
			if len(req) != 24+4*(140+268)*66 {
				t.Fatal(len(req))
			}
		case "panel4-24":
			if int(word(req, 6)) >= len(req)-28 || len(req) >= 24+4*(len(a)+len(b)) {
				t.Fatal(len(req))
			}
		}
	}
}

func TestPatch16Plan(t *testing.T) {
	const m, k, n = 256, 256, 256
	a, b := matrixinput.Diagonal(m, k, n, rand.New(rand.NewPCG(2011, uint64(m*k+n))))
	x := problem{a, b, m, k, n, 64, 32}
	compact, chosen, ok := x.choose("patch16-combined")
	raw, rawName, valid := x.choose("patch16")
	if !ok || !valid || chosen != "patch16-combined" || rawName != "patch16" || word(compact, 0) != 54 || word(raw, 0) != 53 || minimumVersion(chosen) != 27 || minimumVersion(rawName) != 27 {
		t.Fatal(chosen, rawName)
	}
	left := len(raw) - 24 - 4*k*n
	if !slices.Equal(compact[24:24+left], raw[24:24+left]) || len(compact) >= len(raw) || int(word(compact, 6)+8*word(compact, 7)+8) != left {
		t.Fatal(left, len(compact), len(raw))
	}
	for _, version := range []uint32{25, 26, 27} {
		p, name, ok := x.chooseFor("memory", version)
		if !ok || minimumVersion(name) > version || version == 27 && len(p) > len(compact) {
			t.Fatal(version, name, len(p))
		}
	}
}

func TestPatch8Plan(t *testing.T) {
	const m, k, n = 256, 256, 256
	a, b := matrixinput.Diagonal(m, k, n, rand.New(rand.NewPCG(2011, uint64(m*k+n))))
	x := problem{a, b, m, k, n, 64, 32}
	long, _, ok := x.chooseFor("patch16-combined", 29)
	short, _, yes := x.chooseFor("patch8-combined", 29)
	if !ok || !yes || len(long)-len(short) != m*(k/64) {
		t.Fatal(len(short), len(long))
	}
	for j, name := range []string{"patch8", "patch8-combined", "patch16-vector", "patch16-pipe", "patch8-scalar", "patch8-vector"} {
		p, selected, valid := x.chooseFor(name, 29)
		if !valid || selected != name || word(p, 0) != uint32(55+j) || minimumVersion(name) != 29 {
			t.Fatal(name)
		}
		ref := short
		if j == 2 || j == 3 {
			ref = long
		}
		if j == 0 {
			left := 8 + int(word(p, 6)+8*word(p, 7))
			if len(p) != 24+left+4*k*n || !slices.Equal(p[24:24+left], short[24:24+left]) {
				t.Fatal(name, left)
			}
		} else if !slices.Equal(p[4:], ref[4:]) {
			t.Fatal("variants must share exact input", name)
		}
	}
	for _, version := range []uint32{27, 28, 29} {
		p, selected, valid := x.chooseFor("memory", version)
		bound := len(long)
		if version >= 29 {
			bound = len(short)
		}
		if !valid || minimumVersion(selected) > version || len(p) > bound {
			t.Fatal(version, selected, len(p), bound)
		}
	}
}
