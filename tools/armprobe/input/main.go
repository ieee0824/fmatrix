// Command input prepares internal ARM test records with independent
// answers. Only this host program knows the generators or the oracle.
package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"fmatrix/corner"
	"fmatrix/internal/intproduct"
	"fmatrix/tools/armprobe/wire"
)

type pair struct {
	name                string
	m, k, n             int
	x, y, before, after []int32
	e, f                []corner.Entry
	closed              func([]int64)
}

type info struct {
	Name                                 string
	M, K, N, ZA, ZB                      int
	Source, Oracle                       string
	S, R, V                              uint64
	D                                    int
	P, Rank                              uint64
	Changes                              int
	Factor, Shear, Bits, Packed, Updates int
	Methods                              []int
	Windows                              *directWindows `json:",omitempty"`
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func write(buf *bytes.Buffer, v any) {
	if err := binary.Write(buf, binary.LittleEndian, v); err != nil {
		panic(err)
	}
}

func expand(a *corner.Matrix) []int32 {
	m, n := a.Dims()
	d := make([]int64, m*n)
	if err := a.Expand(d); err != nil {
		panic(err)
	}
	x := make([]int32, len(d))
	for i, v := range d {
		x[i] = int32(v)
		if int64(x[i]) != v {
			panic("input outside int32")
		}
	}
	return x
}

func fromMarks(name string, m, k, n int, e, f []corner.Entry) pair {
	a, b := must(corner.New(m, k, e)), must(corner.New(k, n, f))
	return pair{name: name, m: m, k: k, n: n, x: expand(a), y: expand(b)}
}

// The explicit double sum is deliberately quadratic in the number of
// changes. It remains usable for very large gaps between a few changes.
func quadratic(dst []int64, p pair) {
	for _, x := range p.e {
		for _, y := range p.f {
			v := x.Value * y.Value * int64(p.k-int(max(x.Col, y.Row)))
			for i := int(x.Row); i < p.m; i++ {
				for j := int(y.Col); j < p.n; j++ {
					dst[i*p.n+j] += v
				}
			}
		}
	}
}

func encode(buf *bytes.Buffer, p pair, include ...int) info {
	return encodeInput(buf, p, false, include...)
}

func encodeInput(buf *bytes.Buffer, p pair, windows bool, include ...int) info {
	m, k, n := p.m, p.k, p.n
	if m <= 0 || n <= 0 || k <= 0 || m*n*8 >= wire.MaxOutput {
		panic("output size")
	}
	a, b := new(corner.Matrix), new(corner.Matrix)
	flags := 0
	meta := info{Name: p.name, M: m, K: k, N: n}
	dense := p.x != nil
	if dense {
		a, b = must(corner.Pack(p.x, m, k)), must(corner.Pack(p.y, k, n))
		flags |= wire.DenseInput
		meta.Source = "dense"
	} else {
		a, b = must(corner.New(m, k, p.e)), must(corner.New(k, n, p.f))
		meta.Source = "marks"
	}
	if p.before != nil {
		if len(p.before) != m || len(p.after) != n {
			panic("gap sizes")
		}
		flags |= wire.TimeGaps
	}
	base := must(corner.Prepare(a, b))
	span := must(corner.PrepareSpans(a, b))
	sw := must(corner.PrepareSwitches(a, b))
	position := must(corner.PreparePositions(a, b))
	meta.ZA, meta.ZB = a.Count(), b.Count()
	meta.S = base.Counts().Rows + base.Counts().Cols
	meta.R, meta.V = span.Counts().Visits, sw.Visits()
	meta.D = position.WorkLen()
	meta.P, meta.Rank = rankCounts(a, b)
	if windows {
		meta.Windows = windowOracle(a, b)
	}
	methods := []int{wire.Degree, wire.Span, wire.Switch, wire.Position, wire.Stars, wire.Overlap}
	if word, err := corner.PrepareWordSwitches(a, b); err == nil {
		meta.Changes = word.Changes()
		methods = append(methods, wire.Word, wire.WordAdd, wire.WordRun, wire.WordLift, wire.Stream)
	} else if err != corner.ErrWordRange {
		panic(err)
	}
	if scaled, err := corner.PrepareScaledSwitches(a, b); err == nil {
		scale := scaled.Info()
		meta.Factor, meta.Shear, meta.Bits, meta.Updates = int(scale.TimeShift), int(scale.Shear), scale.ResidueBits, scale.Changes
		if scale.Packed {
			meta.Packed = 1
		}
		methods = append(methods, wire.Scaled, wire.ScaledGo, wire.Unpacked, wire.ScaledRuns)
	} else if err != corner.ErrWordRange {
		panic(err)
	}
	if _, err := corner.PreparePoints(a, b); err == nil {
		methods = append(methods, wire.Point)
	} else if err != corner.ErrMultiple {
		panic(err)
	}
	want := make([]int64, m*n)
	if dense {
		methods = append(methods, wire.Right, wire.Left)
		if int64(m)*int64(k)*int64(n) <= 4<<20 {
			methods = append(methods, wire.Dense)
			intproduct.Triple(want, p.x, p.y, m, k, n)
			meta.Oracle = "ikj"
		} else {
			intproduct.OneRight(want, p.x, b.Entries(nil), make([]int64, k), k, n)
			meta.Oracle = "suffix"
		}
	} else if p.closed != nil {
		p.closed(want)
		meta.Oracle = "closed"
	} else {
		quadratic(want, p)
		meta.Oracle = "pairs"
	}
	if p.before != nil {
		methods = append(methods, wire.Gap, wire.GapRows, wire.Unit)
		check := make([]int64, m*n)
		intproduct.Gaps(check, p.before, p.after, k)
		if !slices.Equal(check, want) {
			panic("gap oracle mismatch")
		}
	}
	if base.Counts().Cols > 0 {
		methods = append(methods, wire.Rows)
	}
	slices.Sort(methods)
	if len(include) > 0 {
		methods = slices.DeleteFunc(methods, func(id int) bool { return !slices.Contains(include, id) })
		if len(methods) == 0 {
			panic("no applicable algorithm for " + p.name)
		}
	}
	meta.Methods = methods
	got := make([]int64, len(want))
	if err := base.Mul(got); err != nil || !slices.Equal(got, want) {
		panic("reference mismatch " + p.name)
	}
	mask := 0
	for _, v := range methods {
		mask |= 1 << v
	}
	at := buf.Len()
	write(buf, [8]uint32{0, uint32(m), uint32(k), uint32(n), uint32(a.Count()), uint32(b.Count()), uint32(mask), uint32(flags)})
	if dense {
		write(buf, p.x)
		write(buf, p.y)
	} else {
		write(buf, p.e)
		write(buf, p.f)
	}
	if p.before != nil {
		write(buf, p.before)
		write(buf, p.after)
	}
	write(buf, want)
	binary.LittleEndian.PutUint32(buf.Bytes()[at:], uint32(buf.Len()-at))
	return meta
}

func pilot() []pair {
	r := rand.New(rand.NewPCG(4187, 8343))
	var e, f []corner.Entry
	for i := range 17 {
		if i%5 != 0 {
			e = append(e, corner.Entry{Row: int32(i), Col: int32(r.IntN(29)), Value: int64(1 - 2*(i%3))})
		}
	}
	for j := range 23 {
		if j%7 != 0 {
			f = append(f, corner.Entry{Row: int32(r.IntN(4)), Col: int32(j), Value: int64(1 - 2*(j%4))})
		}
	}
	signed := fromMarks("signed", 17, 29, 23, e, f)
	fill := func(n int) []int32 {
		x := make([]int32, n)
		for i := range x {
			x[i] = int32(r.IntN(9) - 4)
		}
		return x
	}
	const k = math.MaxInt32
	return []pair{
		signed,
		{name: "empty", m: 7, k: 13, n: 9, x: make([]int32, 7*13), y: fill(13 * 9)},
		{name: "random", m: 11, k: 29, n: 17, x: fill(11 * 29), y: fill(29 * 17)},
		{name: "long", m: 2, k: k, n: 3, e: []corner.Entry{{Row: 0, Col: k - 2, Value: 3}, {Row: 1, Col: 0, Value: -2}},
			f: []corner.Entry{{Row: 0, Col: 0, Value: 1}, {Row: 2, Col: 0, Value: 1}, {Row: k - 1, Col: 1, Value: -3}}},
		{name: "wrap", m: 2, k: 1, n: 2, x: []int32{math.MinInt32, math.MaxInt32}, y: []int32{math.MinInt32, math.MaxInt32}},
	}
}

func cases(name string) []pair {
	if strings.HasPrefix(name, "series-") {
		return series(name)
	}
	switch name {
	case "grid":
		return grids()
	case "lift-edges":
		return liftEdges()
	case "scale-edges":
		return scaleEdges()
	case "controls":
		return controls()
	case "pilot":
		return pilot()
	case "limits":
		return limits()
	case "structure":
		return structures(2, 3, 4)
	case "big-waves":
		return []pair{waves(1024, 32, false), waves(1024, 32, true)}
	case "big-tree":
		return []pair{changeTree(5, false), changeTree(5, true)}
	case "points":
		return positions(64)
	case "more-points":
		return positions(512)
	case "gaps":
		return []pair{gaps(512, 300, 512, 8192), gaps(1024, 3600, 1024, 29917), gaps(1537, 3600, 773, 29917)}
	case "islands":
		return []pair{islands(16, 4, false, true), islands(16, 4, true, true),
			islands(64, 8, false, true), islands(64, 8, true, true),
			islands(256, 16, false, false), islands(256, 16, true, false)}
	case "big-islands":
		return []pair{islands(1024, 32, false, false), islands(1024, 32, true, false)}
	}
	panic("unknown suite " + name)
}

func main() {
	suite := flag.String("suite", "pilot", "case family")
	out := flag.String("out", "", "private working directory")
	only := flag.String("methods", "", "optional comma-separated list of algorithms")
	windows := flag.Bool("windows", false, "also enumerate parent paths by cell for window validation")
	flag.Parse()
	if *out == "" {
		panic("missing output directory")
	}
	var buf bytes.Buffer
	var selected []int
	if *only != "" {
		for _, name := range strings.Split(*only, ",") {
			id := slices.Index(wire.Names[:], name)
			if id < 0 || slices.Contains(selected, id) {
				panic("unknown or duplicate method " + name)
			}
			selected = append(selected, id)
		}
	}
	var manifest []info
	write(&buf, [4]uint32{wire.Magic})
	for _, p := range cases(*suite) {
		manifest = append(manifest, encodeInput(&buf, p, *windows, selected...))
	}
	if buf.Len() > wire.MaxInput {
		panic(fmt.Sprintf("suite exceeds guest input region: %d", buf.Len()))
	}
	binary.LittleEndian.PutUint32(buf.Bytes()[4:], uint32(buf.Len()))
	binary.LittleEndian.PutUint32(buf.Bytes()[8:], uint32(len(manifest)))
	path := filepath.Join(*out, *suite)
	if err := os.WriteFile(path+".bin", buf.Bytes(), 0600); err != nil {
		panic(err)
	}
	metadata := struct {
		Names [wire.Methods]string
		Cases []info
	}{wire.Names, manifest}
	if err := os.WriteFile(path+".json", must(json.Marshal(metadata)), 0600); err != nil {
		panic(err)
	}
}
