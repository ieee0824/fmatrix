//go:build !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestBandCovers(t *testing.T) {
	// Enumerate all labelled graphs on up to 6 vertices. Map the last
	// vertex to the half band. Exhaust all subsets independently.
	for n := 1; n <= 6; n++ {
		var ids [6]uint64
		for i := range n {
			ids[i] = 1 << i
		}
		ids[n-1] = 1 << 56
		masks := make([]uint64, 1<<n)
		for s := range masks {
			for j := range n {
				if s&(1<<j) != 0 {
					masks[s] |= ids[j]
				}
			}
		}
		for code := 0; code < 1<<(n*(n-1)/2); code++ {
			graph := bandGraph{best: masks[len(masks)-1], left: 4096}
			var edges [15]uint64
			at, size := 0, 0
			for i := range n {
				for j := 0; j < i; j++ {
					if code&(1<<at) != 0 {
						graph.add(ids[i], ids[j])
						edges[size] = ids[i] | ids[j]
						size++
					}
					at++
				}
			}
			if !graph.search(graph.best, 0) {
				t.Fatal("incomplete", n, code)
			}
			want := 1000
			for _, s := range masks {
				ok := true
				for _, e := range edges[:size] {
					if graph.best&e == 0 {
						t.Fatal("uncovered edge", n, code)
					}
					if s&e == 0 {
						ok = false
					}
				}
				if ok {
					want = min(want, bandWeight(s))
				}
			}
			if bandWeight(graph.best) != want {
				t.Fatal(n, code, want, graph.best)
			}
		}
	}
}

func TestBandObligations(t *testing.T) {
	var graph bandGraph
	graph.add(3, 5) // mandatory 1, and 2 or 3
	graph.add(0, 8)
	graph.add(16, 0)
	graph.add(32, 1<<56)
	if graph.fixed != 25 {
		t.Fatal(graph.fixed)
	}
	graph.best = bandLimit
	if graph.search(bandLimit&^graph.fixed, graph.fixed) || graph.best != bandLimit {
		t.Fatal("lost fallback")
	}
	graph.left = 4096
	if !graph.search(bandLimit&^graph.fixed, graph.fixed) || (graph.best != 27|1<<56 && graph.best != 29|1<<56) {
		t.Fatal(graph.best)
	}
}

func TestBandProducts(t *testing.T) {
	cases := [][]byte{quotaColumns(1), quotaColumns(3), quotaColumns(257), quotaColumns(4096),
		circleBoundary(), circleBoundary()[56*16 : 64*16], allQuartetColumns(t)}
	for d := 1; d <= 57; d++ {
		// The 58 in the other phase forces the specified band up to
		// distance 56. For 57 the second long gap is also 57.
		row := make([]byte, 16)
		row[1] = byte(d)
		if d == 57 {
			row[2] = 114
		} else {
			row[2] = byte(d + 58)
		}
		for j := 3; j < 16; j++ {
			row[j] = byte(112 + j)
		}
		cases = append(cases, row)
	}
	for _, cols := range cases {
		m := len(cols) / 16
		best := 14464
		for policy := BandTrim; policy <= BandCover; policy++ {
			input := slices.Clone(cols)
			p, err := PackBands(input, m, 128, 16, policy)
			if err != nil {
				t.Fatal(cols[:16], policy, err)
			}
			clear(input)
			if policy == BandCover && (!p.Optimal() || p.WorkLen4() > best) {
				t.Fatal("cover", m, best, p.ds)
			}
			if m == 8192 && (len(p.ds) != 57 || p.WorkLen4() != 14464) {
				t.Fatal("unused band", p.ds)
			}
			if p.Bytes() != 12*m+len(p.ds) || !slices.IsSorted(p.ds) || len(p.ds) == 0 {
				t.Fatal("bands")
			}
			best = min(best, p.WorkLen4())
			b := make([]int8, 512)
			for j := range b {
				b[j] = int8(97*j + j/5)
			}
			w, ref := make([]uint32, p.WorkLen4()), make([]uint32, p.WorkLen4())
			p.fill(w, b, quotaNative(b, w))
			p.fill(ref, b, false)
			if !slices.Equal(w, ref) {
				t.Fatal("wrong diagonal", p.ds)
			}
			checkNarrowProduct(t, m, cols, p)
			if policy == BandRadius {
				v, err := PackRadiusVector(cols, m, 128, 16)
				if err != nil || !slices.Equal(v.ds, p.ds) || !slices.Equal(v.words, p.words) {
					t.Fatal("different radius stream", m, err)
				}
				wide := &WideBands{v}
				if err := wide.Mul4(make([]int32, 4*m), b, w); err != nil || !slices.Equal(w, ref) {
					t.Fatal("different wide table", m, err)
				}
				checkNarrowProduct(t, m, cols, wide)
			}
		}
	}
}

func TestBandSelector(t *testing.T) {
	// Both odd and even starts, including rows where two long gaps
	// make the lower-maximum orientation incompatible with the code.
	for _, cols := range [][]byte{quotaColumns(65536), circleBoundary(), allQuartetColumns(t)} {
		m := len(cols) / 16
		a, err := PackBands(cols, m, 128, 16, BandRadius)
		if err != nil {
			t.Fatal(err)
		}
		b, err := PackRadiusVector(cols, m, 128, 16)
		if err != nil || !slices.Equal(a.ds, b.ds) {
			t.Fatal("wrong slots", m, err)
		}
		for i := range m {
			if !slices.Equal(a.words[3*i:3*i+3], b.words[3*i:3*i+3]) {
				t.Fatal("orientation", i, cols[16*i:16*i+16])
			}
		}
	}
	x := quotaColumns(5)
	for i := range x {
		old := x[i]
		for v := range 256 {
			x[i] = byte(v)
			_, err := PackRadiusVector(x, 5, 128, 16)
			if (err == nil) != validColumns(x, 5, 128, 16) {
				t.Fatal("validation", i, v, err)
			}
		}
		x[i] = old
	}
}

func TestBandShape(t *testing.T) {
	x := quotaColumns(3)
	for _, args := range [][4]int{{0, 128, 16, 0}, {2, 128, 16, 1}, {3, 127, 16, 2}, {3, 128, 15, 0}, {3, 128, 16, 3}} {
		if _, err := PackBands(x, args[0], args[1], args[2], BandPolicy(args[3])); err != ErrShape {
			t.Fatal("accepted", args)
		}
	}
	for j := range x {
		old := x[j]
		x[j] = 128
		if _, err := PackBands(x, 3, 128, 16, BandCover); err != ErrShape {
			t.Fatal("range", j)
		}
		x[j] = x[j^1]
		if _, err := PackBands(x, 3, 128, 16, BandCover); err != ErrShape {
			t.Fatal("duplicate", j)
		}
		x[j] = old
	}
}
