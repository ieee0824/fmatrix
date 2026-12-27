//go:build !armprobe

package indexpanel

import (
	"bytes"
	"encoding/csv"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Count table references independently of the atom selector. Check the
// wire size using the actual population of groups and the patch lengths.
func verifyStreamProducts(t *testing.T, p *InsidePlan, x []int8, m, k int) []string {
	t.Helper()
	original := bytes.Clone(p.p.data)
	var rec []string
	for kind := StreamLoad; kind <= StreamAtoms; kind++ {
		for fix := StreamTriples; fix <= StreamRows; fix++ {
			v, e := RecodeStreams(p, kind, fix)
			if e != nil || !bytes.Equal(p.p.data, original) || v.WorkLen4() != p.WorkLen4() || v.Span() != p.Span() {
				t.Fatal("stream conversion", m, k, kind, fix, e)
			}
			size := p.Bytes()
			if v.Encoded() {
				d := original[4+int(original[3]):]
				for _, n := range []int{(m + v.Span() - 1) / v.Span(), v.Span()} {
					lines := linePrefix(d, n)
					if kind == StreamMask {
						size -= 3 * (n / 4)
					}
					if kind == StreamAtoms {
						size += len(packLineBlocks(d, n, true)) - lines
					}
					d = d[lines:]
				}
				switch fix {
				case StreamWords:
					size += patchWordsBytes(d) - len(d)
				case StreamRows:
					size += patchRowsBytes(d, k) - len(d)
				}
				if &v.data[0] == &p.p.data[0] || cap(v.data) != len(v.data) {
					t.Fatal("retained source or extra space")
				}
			}
			if v.Bytes() != size {
				t.Fatal("stream bytes", m, k, kind, fix, size, v.Bytes())
			}
			expectColumnProduct(t, v, m, k, v.data, x)
			rec = append(rec, strconv.Itoa(size))
		}
	}
	return rec
}

func TestStreamProducts(t *testing.T) {
	r := rand.New(rand.NewPCG(457, 128))
	for i, k := range []int{1, 2, 31, 64, 65, 66, 127, 128} {
		for _, m := range []int{1, 2, 78 + i, 227, 533} {
			a := make([]int8, m*k)
			for j := range k {
				u, v := r.IntN(20), r.IntN(17)
				for t := range m {
					one := (t/17 == u || t%17 == v) != (r.IntN(71) == 0)
					if one != (j%3 == 1) {
						a[t*k+j] = 1
					}
				}
			}
			p, e := PackDualInside(a, m, k, AxisMin)
			if e != nil {
				t.Fatal(e)
			}
			verifyStreamProducts(t, p, a, m, k)
		}
	}
	for _, p := range []*InsidePlan{nil, {}, {p: &AxisPlan{m: 1}, digits: true}} {
		if _, e := RecodeStreams(p, StreamSigned, StreamRows); e != ErrShape {
			t.Fatal("invalid source")
		}
	}
	v := &InsidePlan{p: &AxisPlan{m: 1}}
	for _, kind := range []StreamLines{0, StreamAtoms + 1} {
		if _, e := RecodeStreams(v, kind, StreamTriples); e != ErrShape {
			t.Fatal("invalid kind")
		}
	}
	if _, e := RecodeStreams(v, StreamSigned, StreamRows+1); e != ErrShape {
		t.Fatal("invalid patches")
	}
}

func TestStreamArchive(t *testing.T) {
	path := os.Getenv("FMATRIX_STREAM_PROFILE")
	if path == "" {
		t.Skip("optional stream fixtures")
	}
	root := filepath.Join("..", "..")
	f, e := os.Open(filepath.Join(root, "results/row-order/categorical/cartesian/dual/profiles.csv"))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	src, e := csv.NewReader(f).ReadAll()
	if e != nil || len(src) != 61 {
		t.Fatal(e, len(src))
	}
	idx := map[string]int{}
	for k, v := range src[0] {
		idx[v] = k
	}
	header := []string{"case", "m", "k", "encoded", "span", "units", "dual-i"}
	for _, line := range []string{"load", "signed", "mask", "atoms"} {
		for _, patch := range []string{"", "-words", "-rows"} {
			header = append(header, line+patch)
		}
	}
	out := [][]string{header}
	for _, row := range src[1:] {
		read := func(key string) string {
			i, ok := idx[key]
			if !ok {
				t.Fatal(key)
			}
			return row[i]
		}
		number := func(key string) int {
			v, e := strconv.Atoi(read(key))
			if e != nil {
				t.Fatal(e)
			}
			return v
		}
		name := read("case")
		data, e := os.ReadFile(filepath.Join(root, "build/row-groups-inputs", name+".pmm1"))
		if e != nil {
			t.Fatal(e)
		}
		m, k := number("m"), number("k")
		x := make([]int8, m*k)
		for i := range x {
			x[i] = int8(data[64+i])
		}
		p, e := PackDualInside(x, m, k, AxisMin)
		if e != nil || p.Span() != number("dual-i_span") || p.Bytes() != number("dual-i_left") ||
			p.Corrections() != number("dual-i_corrected") || p.Encoded() != (number("dual-i_encoded") != 0) {
			t.Fatal(name, e)
		}
		rec := []string{name, read("m"), read("k"), read("dual-i_encoded"), read("dual-i_span"), read("dual-i_corrected"), read("dual-i_left")}
		out = append(out, append(rec, verifyStreamProducts(t, p, x, m, k)...))
	}
	var b bytes.Buffer
	if e = csv.NewWriter(&b).WriteAll(out); e != nil {
		t.Fatal(e)
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	if e = os.WriteFile(path, b.Bytes(), 0644); e != nil {
		t.Fatal(e)
	}
	t.Log("60 inputs, 12 combinations, five exact products per combination")
}
