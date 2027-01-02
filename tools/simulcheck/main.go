// Command simulcheck compares a batch of six independent ternary
// products or one product using several exact input representations.
package main

//go:generate go run genvector.go

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"slices"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

// Prepared operands for every method. Timed methods access only their
// own representation. The first operand is fixed across the four batches.
type operand struct {
	raw, contiguous six
	signs           [count][]signs
	fp              [count][]float32
	words           [count / 3][]int64
}

func prepare(a six, right bool, n int) *operand {
	if n < 65 || n > 128 {
		panic("unsupported side")
	}
	o := &operand{raw: a, contiguous: a}
	for j, v := range a {
		if len(v) != n*n {
			panic("shape")
		}
		o.fp[j] = make([]float32, len(v))
		for i, x := range v {
			if x < -1 || x > 1 {
				panic("non-ternary")
			}
			o.fp[j][i] = float32(x)
		}
		if right {
			o.contiguous[j] = transpose(v, n)
		}
		o.signs[j] = split(o.contiguous[j], n)
	}
	base := int64(512)
	if n == 128 {
		base = 513
	}
	for i := range o.words {
		group := o.contiguous[3*i : 3*i+3]
		o.words[i] = pack(group[0], group[1], group[2], base)
	}
	return o
}

type answers [count][]int32

func outputs(n int) (y answers) {
	for i := range y {
		y[i] = make([]int32, n*n)
	}
	return
}

func reference(a, b six, n int) answers {
	return referenceRect(a, b, n, n, n)
}

func referenceRect(a, b six, m, depth, n int) answers {
	var y answers
	for v := range y {
		y[v] = make([]int32, m*n)
		for i := range m {
			for k := range depth {
				x := int32(a[v][i*depth+k])
				for j := range n {
					y[v][i*n+j] += x * int32(b[v][k*n+j])
				}
			}
		}
	}
	return y
}

func inputs(n, rowCount int) (*operand, [benchpair.Changes]*operand) {
	return drawInputs(n, rowCount, 553)
}

func drawInputs(n, rowCount int, seed uint64) (*operand, [benchpair.Changes]*operand) {
	r := rand.New(rand.NewPCG(seed, uint64(n)))
	draw := func() (raw six) {
		for h := range raw {
			raw[h] = make([]int8, n*n)
			for i := range raw[h] {
				raw[h][i] = int8(r.IntN(3)) - 1
			}
		}
		return
	}
	left := draw()
	if rowCount > 0 {
		// Separate stream, so replacing the left inputs doesn't change
		// the right inputs in the capped-support job.
		g := rand.New(rand.NewPCG(554, uint64(rowCount)))
		for _, m := range left {
			for i := range n {
				row := m[i*n:][:n]
				clear(row)
				for _, j := range g.Perm(n)[:rowCount] {
					row[j] = int8(2*g.IntN(2) - 1)
				}
			}
		}
	}
	a := prepare(left, false, n)
	var b [benchpair.Changes]*operand
	for j := range b {
		right := draw()
		if rowCount == n {
			for _, m := range right {
				for i := range m {
					m[i] = int8(2*r.IntN(2) - 1)
				}
			}
		}
		b[j] = prepare(right, true, n)
	}
	return a, b
}

func methods(n, rowCount int, fpPairs bool) []single.Method {
	a, b := inputs(n, rowCount)
	return preparedMethods(a, b, n, fpPairs, false)
}

func preparedMethods(a *operand, b [benchpair.Changes]*operand, n int, fpPairs, layout bool) []single.Method {
	var want [benchpair.Changes]answers
	for j := range b {
		want[j] = reference(a.raw, b[j].raw, n)
	}
	r := verified{y: outputs(n), want: &want}
	if fpPairs {
		addPairs(r.add, n, a, b, r.y, layout)
		if layout {
			r.out = append(r.out, nativeOutput(n, a, b, want))
		}
		return r.out
	}
	addOriginal(r.add, n, a, b, r.y)
	return r.out
}

type verified struct {
	y    answers
	want *[benchpair.Changes]answers
	out  []single.Method
}

func (r *verified) add(name string, f func(int)) {
	y, want := r.y, r.want
	for j := range want {
		for h := range y {
			for i, x := range want[j][h] {
				y[h][i] = ^x
			}
		}
		f(j)
		for h := range y {
			if !slices.Equal(y[h], want[j][h]) {
				panic(fmt.Sprintf("%s length %d batch %d result %d", name, len(y[h]), j, h))
			}
		}
	}
	r.out = append(r.out, single.Method{Name: name, Run: func() {
		for j := range benchpair.Changes {
			f(j)
		}
	}})
}

func addOriginal(add func(string, func(int)), n int, a *operand, b [benchpair.Changes]*operand, y answers) {
	var pan [benchpair.Changes][count / 2]panInput
	for j := range b {
		for h := range pan[j] {
			pan[j][h] = preparePan(a.raw[2*h], b[j].raw[2*h], a.raw[2*h+1], b[j].contiguous[2*h+1], n)
		}
	}
	add("dense", func(j int) {
		for h := range count {
			plain(y[h], a.raw[h], b[j].contiguous[h], n)
		}
	})
	work := make([]int32, 2*n)
	add("pan", func(j int) {
		for h := range pan[j] {
			pan[j][h].mul(y[2*h], y[2*h+1], work, n)
		}
	})
	add("radix", func(j int) {
		for h := range a.words {
			radix3(y[3*h], y[3*h+1], y[3*h+2], a.words[h], b[j].words[h], n)
		}
	})
	add("bits", func(j int) {
		for h := range count {
			binaryDot(y[h], a.signs[h], b[j].signs[h], n)
		}
	})
	if single.SGEMM != nil {
		tmp := make([]float32, n*n)
		add("blas32", func(j int) {
			for h := range count {
				single.SGEMM(tmp, a.fp[h], b[j].fp[h], n, n, n, n)
				for i, v := range tmp {
					y[h][i] = int32(v)
				}
			}
		})
	}
}

var vectorMethods func(layoutCase) []single.Method
var rawMethods func(layoutCase) []single.Method

func main() {
	cmd := benchpair.Register(flag.CommandLine, 55301)
	fpPairs := flag.Bool("fp-pairs", false, "compare separate and packed SGEMM on guarded ternary inputs")
	layout := flag.Bool("layout", false, "compare symmetric and unequal shifts on independent ternary inputs")
	vector := flag.Bool("vector", false, "compare SIMD output conversion with and without asymmetric packing")
	raw := flag.Bool("raw", false, "include expanding or packing int8 inputs on every call")
	depth := flag.Bool("depth", false, "vary inner dimension with six equal FP32 output shapes")
	overlap := flag.Bool("overlap", false, "recheck the supports of long rows and columns")
	post := flag.Bool("post", false, "certify exact partial sums from the final packed value")
	rows := flag.Bool("rows", false, "combine disjoint row panels within one product")
	triple := flag.Bool("triple", false, "assign three row panels to digits according to support")
	storage := flag.Bool("storage", false, "convert packed trits to computation digits on each call")
	tile := flag.Bool("tile", false, "decode pairs immediately after each smaller row panel")
	calls := flag.Bool("calls", false, "diagnose the Go to BLAS call boundary without decoding")
	sequence := flag.Bool("sequence", false, "repeat the full reference loop in C while decoding packed outputs in Go")
	cross := flag.Bool("cross", false, "fix the number of trits per byte while varying the number of cross-byte pairs")
	axis := flag.Bool("axis", false, "compare row and column packing on single-thread Gonum")
	columns := flag.Bool("columns", false, "compare row and column packing with a repeated BLAS reference")
	radixRange := flag.Bool("range", false, "use exact nonbinary spacing for three packed rows")
	long := flag.Bool("long", false, "extend two exact signed digits to inner dimension 2895")
	widths := flag.Bool("widths", false, "vary the output width only on unseen Gonum inputs")
	strides := flag.Bool("strides", false, "measure stored right-column pairs and a split dense reference")
	scatter := flag.Bool("scatter", false, "write the three digits to their final rows without a restoring copy")
	confirm := flag.Bool("confirm", false, "repeat the entire split and compressed comparison with independent inputs")
	word := flag.Bool("word", false, "compare signed five-trit tables with one-trit updates on packed columns")
	parity := flag.Bool("parity", false, "repair individual ternary digits using the parity of the support intersection")
	energy := flag.Bool("energy", false, "compare exact lower-digit squared norms and auxiliary check rows")
	carry := flag.Bool("carry", false, "verify both carries from a single weighted row for up to twelve triples")
	chain := flag.Bool("chain", false, "compare linked checks and independent fixed checks on 128 triples")
	stripe := flag.Bool("stripe", false, "share check columns across equally spaced right triples")
	peak := flag.Bool("peak", false, "certify packed integer sums after multiplication")
	geometry := flag.Bool("geometry", false, "compare independent and coupled lower digits with global energy checks")
	margin := flag.Bool("margin", false, "use an a posteriori margin to avoid extra check rows")
	lanes := flag.Bool("lanes", false, "confirm questionable carry bounds using partial supports on either side")
	quartet := flag.Bool("quartet", false, "combine four ternary rows with packed carry words")
	envelope := flag.Bool("envelope", false, "reuse the output for the primary and choose an interval from ternary tails")
	bands := flag.Bool("bands", false, "sparse checks shared by interleaved right triples")
	middle := flag.Bool("middle", false, "right triple checks using middle digits only")
	slab := flag.Bool("slab", false, "four-column products with bounded inner panels")
	scaled := flag.Bool("scaled", false, "turn inexact integer accumulation into detectable overflow")
	nines := flag.Bool("nines", false, "compare eight and nine triples per check at fixed depth")
	adjacent := flag.Bool("adjacent", false, "pack a pair of rows and overlapping right columns")
	fifth := flag.Bool("fifth", false, "recover ten outputs from four products and five-trit bytes")
	duet := flag.Bool("duet", false, "recover five outputs from two products of a shared column")
	powers := flag.Bool("powers", false, "compare five-column shifts with exact power-of-two remainders")
	octets := flag.Bool("octets", false, "recover eight columns from three exact observations at depth 331")
	ladders := flag.Bool("ladders", false, "compare chained projections and selective recovery at larger inner dimensions")
	twist := flag.Bool("twist", false, "compare two-word accumulation with separate decoding over long inner dimensions")
	couple := flag.Bool("couple", false, "compare shared checks and local recovery for two rows by three columns")
	joined := flag.Bool("joined", false, "compare scalar checks placed in the same product as six outputs")
	room := flag.Bool("room", false, "compare in-place panel schedules with compressed inputs on each call")
	norms := flag.Bool("norms", false, "compare two compact sums and a common check across long intervals")
	waves := flag.Bool("waves", false, "add compressed products in their final destination with depth panels")
	prefix := flag.Bool("prefix", false, "carry two certified running sums through long ternary dot products")
	sidon := flag.Bool("sidon", false, "certify one check per 44 triples with bounds from the right columns")
	sixsum := flag.Bool("sixsum", false, "test cumulative carry evidence with integer bounds and selective repairs")
	recenter := flag.Bool("recenter", false, "accumulate five-trit panels with two bounded correction bytes in the destination")
	weave := flag.Bool("weave", false, "compare additive layouts for eight ternary triples and one check from byte tables")
	tall := flag.Bool("tall", false, "compare certified minimum-call bands and right-panel reuse on tall products")
	settle := flag.String("settle", "", "optional pre-run reference warmup log for -scatter, -confirm, -word, -parity, -energy, -carry, -chain, -stripe, -peak, -geometry, -margin, -lanes, -quartet, -envelope, -bands, -middle, -slab, -scaled, -nines, -adjacent, -fifth, -duet, -powers, -octets, -ladders, -twist, -couple, -joined, -room, -norms, -waves, -prefix, -sidon, -sixsum, -recenter, -weave or -tall")
	flag.Parse()
	modes := 0
	for _, selected := range []bool{*fpPairs, *layout, *vector, *raw, *depth, *overlap, *post, *rows, *triple, *storage, *tile, *calls, *sequence, *cross, *axis, *columns, *radixRange, *long, *widths, *strides, *scatter, *confirm, *word, *parity, *energy, *carry, *chain, *stripe, *peak, *geometry, *margin, *lanes, *quartet, *envelope, *bands, *middle, *slab, *scaled, *nines, *adjacent, *fifth, *duet, *powers, *octets, *ladders, *twist, *couple, *joined, *room, *norms, *waves, *prefix, *sidon, *sixsum, *recenter, *weave, *tall} {
		if selected {
			modes++
		}
	}
	if flag.NArg() != 0 || modes > 1 || *settle != "" && !(*scatter || *confirm || *word || *parity || *energy || *carry || *chain || *stripe || *peak || *geometry || *margin || *lanes || *quartet || *envelope || *bands || *middle || *slab || *scaled || *nines || *adjacent || *fifth || *duet || *powers || *octets || *ladders || *twist || *couple || *joined || *room || *norms || *waves || *prefix || *sidon || *sixsum || *recenter || *weave || *tall) {
		panic("unexpected arguments")
	}
	var jobs []benchpair.Job
	if *tall {
		runSettled(cmd, *settle, tallJobs(), "tall")
		return
	}
	if *weave {
		runSettled(cmd, *settle, weaveJobs(), "weave")
		return
	}
	if *recenter {
		runSettled(cmd, *settle, recenterJobs(), "recenter")
		return
	}
	if *sixsum {
		runSettled(cmd, *settle, sixsumJobs(), "sixsum")
		return
	}
	if *sidon {
		runSettled(cmd, *settle, sidonJobs(), "sidon")
		return
	}
	if *prefix {
		runSettled(cmd, *settle, prefixJobs(), "prefix")
		return
	}
	if *waves {
		runSettled(cmd, *settle, wavesJobs(), "waves")
		return
	}
	if *norms {
		runSettled(cmd, *settle, normsJobs(), "norms")
		return
	}
	if *room {
		runSettled(cmd, *settle, roomJobs(), "room")
		return
	}
	if *joined {
		runSettled(cmd, *settle, joinedJobs(), "joined")
		return
	}
	if *couple {
		runSettled(cmd, *settle, coupleJobs(), "couple")
		return
	}
	if *twist {
		runSettled(cmd, *settle, twistJobs(), "twist")
		return
	}
	if *ladders {
		runSettled(cmd, *settle, laddersJobs(), "ladders")
		return
	}
	if *octets {
		runSettled(cmd, *settle, octetsJobs(), "octets")
		return
	}
	if *powers {
		runSettled(cmd, *settle, powersJobs(), "powers")
		return
	}
	if *duet {
		runSettled(cmd, *settle, duetJobs(), "duet")
		return
	}
	if *fifth {
		runSettled(cmd, *settle, fifthJobs(), "fifth")
		return
	}
	if *adjacent {
		runSettled(cmd, *settle, adjacentJobs(), "adjacent")
		return
	}
	if *nines {
		runSettled(cmd, *settle, ninesJobs(), "nines")
		return
	}
	if *scaled {
		runSettled(cmd, *settle, scaledJobs(), "scaled")
		return
	}
	if *slab {
		runSettled(cmd, *settle, slabJobs(), "slab")
		return
	}
	if *middle {
		runSettled(cmd, *settle, middleJobs(), "middle")
		return
	}
	if *bands {
		runSettled(cmd, *settle, bandsJobs(), "bands")
		return
	}
	if *envelope {
		runSettled(cmd, *settle, envelopeJobs(), "envelope")
		return
	}
	if *quartet {
		runSettled(cmd, *settle, quartetJobs(), "quartet")
		return
	}
	if *lanes {
		runSettled(cmd, *settle, lanesJobs(), "lanes")
		return
	}
	if *margin {
		runSettled(cmd, *settle, marginJobs(), "margin")
		return
	}
	if *geometry {
		runSettled(cmd, *settle, geometryJobs(), "diamond")
		return
	}
	if *peak {
		runSettled(cmd, *settle, peakJobs(), "peak")
		return
	}
	if *stripe {
		runSettled(cmd, *settle, stripeJobs(), "stripe")
		return
	}
	if *chain {
		runSettled(cmd, *settle, chainJobs(), "chain")
		return
	}
	if *carry {
		runSettled(cmd, *settle, carryJobs(), "carry")
		return
	}
	if *energy {
		runSettled(cmd, *settle, energyJobs(), "energy")
		return
	}
	if *parity {
		runSettled(cmd, *settle, parityJobs(), "fit")
		return
	}
	if *word {
		runSettled(cmd, *settle, wordJobs(), "guarded")
		return
	}
	if *scatter {
		runSettled(cmd, *settle, scatterJobs(), "scatter")
		return
	}
	if *strides || *confirm {
		runSettled(cmd, *settle, stridesJobs(*confirm), "cols5")
		return
	}
	if *widths {
		cmd.Execute(gonumJobs("widths", widthCases()), "cols")
		return
	}
	if *long {
		cmd.Execute(longJobs(), "wide")
		return
	}
	if *radixRange {
		cmd.Execute(rangeJobs(), "wide")
		return
	}
	if *columns {
		cmd.Execute(columnJobs(), "dense")
		return
	}
	if *axis {
		cmd.Execute(axisJobs(), "cols")
		return
	}
	if *cross {
		cmd.Execute(crossJobs(), "one")
		return
	}
	if *sequence {
		cmd.Execute(sequenceJobs(), "three")
		return
	}
	if *calls {
		cmd.Execute(callJobs(), "loop")
		return
	}
	if *tile {
		cmd.Execute(tileJobs(), "tile")
		return
	}
	if *storage {
		cmd.Execute(storageJobs(), "five")
		return
	}
	if *triple {
		cmd.Execute(tripleJobs(), "three")
		return
	}
	if *rows {
		cmd.Execute(rowJobs(), "two")
		return
	}
	if *post {
		if postMethods == nil || single.SGEMM == nil {
			panic("-post needs GOEXPERIMENT=simd with -tags accelerate")
		}
		for _, c := range postCases {
			jobs = append(jobs, benchpair.Job{Name: c.name, Group: "post", M: c.m, K: c.k, N: c.n,
				Methods: func() []single.Method { return postMethods(c) }})
		}
		cmd.Execute(jobs, "post")
		return
	}
	if *depth || *overlap {
		if *overlap {
			cmd.Execute(depthJobs(true), "limited")
			return
		}
		cmd.Execute(depthJobs(false), "inplace")
		return
	}
	if *layout || *vector || *raw {
		group := "layout"
		cases := layoutCases
		makeMethods := func(c layoutCase) []single.Method {
			a, b := c.inputs()
			return preparedMethods(a, b, c.n, true, true)
		}
		switch {
		case *vector:
			group = "vector"
			makeMethods = vectorMethods
		case *raw:
			group = "inputs"
			cases = rawCases
			makeMethods = rawMethods
		}
		if makeMethods == nil || single.SGEMM == nil {
			panic("check -tags accelerate and enable GOEXPERIMENT=simd for -vector and -raw")
		}
		for _, c := range cases {
			jobs = append(jobs, benchpair.Job{
				Name: c.name, Group: group, M: c.n, K: c.n, N: c.n,
				Methods: func() []single.Method { return makeMethods(c) },
			})
		}
		cmd.Execute(jobs, "shift")
		return
	}
	if *fpPairs {
		for _, c := range pairCases {
			n := c.n
			jobs = append(jobs, benchpair.Job{
				Name: c.name, Group: "fp-pairs", M: n, K: n, N: n,
				Methods: func() []single.Method { return methods(n, c.rowCount, true) },
			})
		}
		cmd.Execute(jobs, "paired")
		return
	}
	for _, n := range []int{96, 128} {
		jobs = append(jobs, benchpair.Job{
			Name: fmt.Sprintf("six-%d", n), Group: "ternary", M: n, K: n, N: n,
			Methods: func() []single.Method { return methods(n, 0, false) },
		})
	}
	cmd.Execute(jobs, "radix")
}
