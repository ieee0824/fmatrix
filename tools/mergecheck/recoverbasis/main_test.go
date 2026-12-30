package main

import (
	"bytes"
	"encoding/csv"
	"slices"
	"strconv"
	"testing"
)

// Labels are used only by the test oracle, after the candidate is built.
func checkHidden(t *testing.T, groups [][]int, b int, seed uint32) {
	t.Helper()
	n := b * b
	rng := stream(seed)
	rng.perm(n) // left rows
	keys := rng.perm(n)
	if len(groups) != b || !partitionOK(groups, n) {
		t.Fatalf("expected %d disjoint groups, got %d", b, len(groups))
	}
	for _, set := range groups {
		if len(set) != b {
			t.Fatalf("group length %d", len(set))
		}
		for _, k := range set {
			if keys[k]/b != keys[set[0]]/b {
				t.Fatalf("mixed groups %v", set)
			}
		}
	}
}

func TestDiscoverAndApply(t *testing.T) {
	for _, family := range []string{"signed", "drift", "flat-signed", "flat-drift"} {
		for _, seed := range []uint32{0, 1, 91, 0xffffffff} {
			m := fixture(16, family, seed)
			if !m.bounded() {
				t.Fatal("unsafe input", family, seed)
			}
			var c counts
			g := m.byCount(&c)
			checkHidden(t, g, 16, seed)
			if c.pairs == 0 || c.delta != c.pairs*m.n || c.radix != 16*c.delta {
				t.Fatal("unaccounted probes", family, seed, c)
			}
			p, err := m.compile(g, &c)
			if err != nil {
				t.Fatal(family, seed, err)
			}
			if seed != 91 {
				continue
			}
			y := p.apply(m, &c)
			if !slices.Equal(y, m.dense()) {
				t.Fatal("wrong permutation or product", family)
			}
			if c.leaves != m.n*m.n || c.columns != (2*m.n-1)*m.n {
				t.Fatal("missing leaf or node", c)
			}
			if c.pairs != 30 {
				t.Fatal("unexpected discovery path", c)
			}
			wantOps, wantEdges := 231040, 259840
			if p.shift != 0 {
				wantOps, wantEdges = 533812, 363949
			}
			if c.ops != wantOps || c.transfers != wantEdges {
				t.Fatal("V8 reference counts", family, c)
			}
			// A second, different right input must see no stale nonzeros.
			m.b = make([]int64, m.n*m.n)
			m.b[2] = -17
			if !slices.Equal(p.apply(m, &counts{}), m.dense()) {
				t.Fatal("stale values", family)
			}
		}
	}
}

func TestReflection(t *testing.T) {
	for _, b := range []int{8, 16} {
		m := fixture(b, "reflection", 91)
		if !m.bounded() {
			t.Fatal("unsafe input")
		}
		var c counts
		g := m.byPeak(8, &c)
		checkHidden(t, g, b, 91)
		y, err := m.oneTerm(g, &c)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(y, m.dense()) || slices.Contains(y, int64(0)) {
			t.Fatal("wrong or non-dense reflection product", b)
		}
		nn := m.n * m.n
		if m.leafPairs() != nn*(2*b-1) || c.leaves != nn || c.gram != m.n*b*(b+1)/2 ||
			c.setup != 2*m.n*b || c.moments != 2*nn || c.roots != nn ||
			c.check != nn || c.energy != nn || c.scatter != nn {
			t.Fatal("reflection counts", c)
		}
	}
}

func TestRejectFalseMoment(t *testing.T) {
	m := input{n: 4, a: make([]int64, 16)}
	for i := range 4 {
		m.a[5*i] = 1
	}
	f, err := m.makeFrame(indices(4), &counts{})
	if err != nil {
		t.Fatal(err)
	}
	// The first two moments of (1,1,-2,1) look like e0. Even the dot
	// product at its apparent support is correct. The energy is not.
	for _, x := range [][]int64{{1, 1, -2, 1}, {1, -2, 1, 0}} {
		if _, _, err := f.locate(x, &counts{}); err == nil {
			t.Fatal("accepted cancelled tail", x)
		}
	}
	if i, v, err := f.locate([]int64{0, 0, -1 << 55, 0}, &counts{}); err != nil || i != 2 || v != -1<<55 {
		t.Fatal("wide squared norm", i, v, err)
	}
	if i, _, err := f.locate(make([]int64, 4), &counts{}); err != nil || i != -1 {
		t.Fatal("zero vector", i, err)
	}
	m.a[1] = 1
	if _, err := m.makeFrame(indices(4), &counts{}); err == nil {
		t.Fatal("accepted a nondiagonal Gram matrix")
	}
}

func TestNoGuessOnFailure(t *testing.T) {
	m := fixture(8, "flat-drift", 91)
	if g := m.byPeak(3, &counts{}); g != nil {
		t.Fatal("flat main term should defeat the peak rule")
	}
	if g := m.byCount(&counts{}); g != nil {
		t.Fatal("below the proved size, this example does not identify the groups")
	}
	m = fixture(8, "signed", 91)
	g := m.byPeak(3, &counts{})
	checkHidden(t, g, 8, 91)
	m.a[0] = 0
	if _, err := m.compile(g, &counts{}); err == nil {
		t.Fatal("accepted a third symbol")
	}
	g[0][0] = g[1][0]
	if _, err := m.compile(g, &counts{}); err == nil {
		t.Fatal("accepted overlapping groups")
	}
	if _, err := m.oneTerm(g, &counts{}); err == nil {
		t.Fatal("accepted overlapping groups for the moment plan")
	}
	m.b[1] = -1 << 63
	if m.bounded() {
		t.Fatal("unsafe coefficient")
	}
}

func TestPhysicalPanels(t *testing.T) {
	m := fixture(8, "reflection", 91)
	var full, panels counts
	y, err := m.frontier(false, m.n, &full)
	if err != nil {
		t.Fatal(err)
	}
	z, err := m.frontier(false, 16, &panels)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(y, z) || !slices.Equal(y, m.dense()) {
		t.Fatal("physical panel result")
	}
	if panels.transfers != full.transfers || panels.leaves != full.leaves || panels.ops != full.ops ||
		panels.permute != 2*m.n*m.n || panels.build != full.build || panels.classes != 4*full.classes {
		t.Fatal(full, panels)
	}
}

func TestReport(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf, 64, 91); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(rows) != 10 || !slices.Equal(rows[0], columns) {
		t.Fatal("CSV shape", len(rows), err)
	}
	for _, row := range rows[1:] {
		field := func(k string) string { return row[slices.Index(columns, k)] }
		number := func(k string) int {
			n, err := strconv.Atoi(field(k))
			if err != nil {
				t.Fatal(k, err)
			}
			return n
		}
		total := number("leaf_cells") + number("transfers") + number("anchor_leaves") + number("anchor_inputs")
		if number("verified_outputs") != 4096 || number("leaf_cells") == 0 || total != number("leaf_plus_transfers") {
			t.Fatal(row)
		}
		if (field("method") == "moment-1") != (field("scalar_ops") == "") {
			t.Fatal(row)
		}
		if field("method") != "frontier-input" && number("search_pairs") == 0 {
			t.Fatal("discovery not charged", row)
		}
	}
	if err := run(&buf, 65, 91); err == nil {
		t.Fatal("accepted invalid size")
	}
}
