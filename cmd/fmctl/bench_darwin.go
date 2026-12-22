package main

import (
	"crypto/sha256"
	"flag"
	matrixinput "fmatrix/internal/fixture"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

var pmu = flag.Bool("pmu", false, "record ARM1176 cycle and L1D counters in bench or large (hardware only, large needs v24+)")
var verifyLog = flag.Bool("verify-log", false, "write the SHA-256 and error counts of each verified bench output to stderr")
var placement = flag.Bool("placement", false, "compare streamed input and output alignment for one resident method (app v28+)")
var pairedSlots = flag.Bool("resident16", false, "use four 16 MiB resident slots for large gradients (v35+)")
var resident = flag.Bool("resident", true, "upload once to application v2 RAM")
var rounds = flag.Int("rounds", 8, "rounds per shape")
var benchReps = flag.Int("bench-reps", 0, "products per timed sample (0 for automatic, up to 10000)")
var shapes = flag.String("shapes", "32,64,128", "comma-separated square size or MxKxN")
var kind = flag.String("kind", "gain", "files (-a and -b), gain, random, normal, diagonal, spread, repeat, noisy, int8, bytes, digits, pixels, axes, chess, chess-linear, binary, ternary, mixed, mnist, mnist-cross, mnist-tail, u8-P (P percent nonzeros)")
var seed = flag.Uint64("seed", 31, "input seed")
var vocab = flag.Int("vocab", 8, "templates per group")
var width = flag.Int("width", 32, "initial dictionary width for joined, fused, combined and row16")
var span = flag.Int("span", 64, "columns per group")
var methods = flag.String("only", "", "bench or large methods, separated by commas (run -help for details)")
var benchNames = []string{"ijk", "ikj", "panel", "joined", "literal", "scaled", "compact", "vfp", "compact32", "dsp", "fused", "stripe", "patch", "literal-fused", "wide", "adaptive", "packed", "combined", "scaled8", "dsp-slab", "scaled8-slab", "adaptive24", "row16", "literal-row16", "row16-combined", "ternary", "signs", "affine8", "affine8-slab", "csr8", "tile8", "tile8-16", "tile8-64", "tile8-128", "tile8-separate", "pair8", "pair8-full", "pair8-match", "scalar4", "vector4", "scalar4-24", "vector4-24", "vector4-w16", "vector4-w32", "vector4-w64", "vector4-w32h16", "vector4-w32h128", "scalar4-w32", "vector4-w16-24", "vector4-w32-24", "vector4-w64-24", "vector4-w32h16-24", "vector4-w32h128-24", "panel4", "panel4-24", "pair8-2x2", "pair8-match-2x2", "patch16", "patch16-combined", "patch8", "patch8-combined", "patch16-vector", "patch16-pipe", "patch8-scalar", "patch8-vector"}

func selection(names []string, defaults string) ([]int, error) {
	value := *methods
	if value == "" {
		value = defaults
	}
	var ids []int
	for _, s := range strings.Split(value, ",") {
		i := slices.Index(names, s)
		if i < 0 || slices.Contains(ids, i) {
			return nil, fmt.Errorf("unknown or repeated method %q, choose from %v", s, names)
		}
		ids = append(ids, i)
	}
	return ids, nil
}

func floats(b []byte, v []float32) []byte {
	for _, x := range v {
		b = le.AppendUint32(b, math.Float32bits(x))
	}
	return b
}

// Independent sign and 23 random fraction bits. A wide spread of normal
// exponents removes the common binary grid of rand.Float32()*2-1.
// Products stay normal and sums remain finite even for k=8192.
func dispersed(rng *rand.Rand) float32 {
	u := rng.Uint32() & 0x807fffff
	return math.Float32frombits(u | uint32(127-54+rng.IntN(109))<<23)
}
func density(name string) (int, bool) {
	raw, ok := strings.CutPrefix(name, "u8-")
	v, err := strconv.Atoi(raw)
	return v, ok && err == nil && v >= 0 && v <= 100 && strconv.Itoa(v) == raw
}

func fixture(m, k, n int, rng *rand.Rand) (a, b []float32) {
	if percentage, ok := density(*kind); ok {
		a, b = make([]float32, m*k), make([]float32, k*n)
		for _, dst := range [][]float32{a, b} {
			for i := range dst {
				// Always draw both numbers, so lower densities are nested subsets.
				coin, val := rng.IntN(100), rng.IntN(255)+1
				if coin < percentage {
					dst[i] = float32(val)
				}
			}
		}
		return
	}
	if *kind == "binary" || *kind == "ternary" || *kind == "mixed" {
		a, b = make([]float32, m*k), make([]float32, k*n)
		at := func(depth int) float32 {
			if *kind == "ternary" || *kind == "mixed" && depth == k/2 {
				return float32(rng.IntN(3) - 1)
			}
			return float32(2*rng.IntN(2) - 1)
		}
		for i := range a {
			a[i] = at(i % k)
		}
		for i := range b {
			b[i] = at(i / n)
		}
		return
	}
	if *kind == "axes" {
		return matrixinput.Axes(m, k, n, rng)
	}
	if *kind == "normal" {
		return matrixinput.Normal(m, k, n, rng)
	}
	if *kind == "diagonal" {
		return matrixinput.Diagonal(m, k, n, rng)
	}
	a = make([]float32, m*k)
	b = make([]float32, k*n)
	book := make([]float32, *vocab*k)
	for i := range book {
		book[i] = rng.Float32()*2 - 1
	}
	for i := range b {
		b[i] = rng.Float32()*2 - 1
		if *kind == "spread" {
			b[i] = dispersed(rng)
		}
		if *kind == "bytes" {
			b[i] = float32(rng.IntN(256) - 128)
		}
	}
	for i := 0; i < m; i++ {
		for start := 0; start < k; start += *span {
			id := rng.IntN(*vocab)
			s := []float32{-4, -2, -1, -.5, .5, 1, 2, 4}[rng.IntN(8)]
			for j := start; j < min(start+*span, k); j++ {
				v := book[id*k+j]
				switch *kind {
				case "gain":
					v *= s
				case "repeat":
				case "spread":
					v = dispersed(rng)
				case "random":
					v = rng.Float32()*2 - 1
				case "int8", "bytes":
					v = float32(rng.IntN(255) - 127)
				case "noisy":
					v *= s
					if rng.IntN(100) == 0 {
						v += .001
					}
				default:
					panic("bad kind")
				}
				a[i*k+j] = v
			}
		}
	}
	return
}

// A nil connection is the offline bench-plan command. It shares all
// input generation, shape checks and encoders with the real benchmark.
func bench(p io.ReadWriter) error {
	header := "utc,kind,m,k,n,round,order,method,reps,device_us,roundtrip_us,request_bytes,left_bytes,crc,version,max_error"
	if *pmu {
		header += ",cycles,l1d_access,l1d_miss,overflow,midr,cache_type"
	}
	if p == nil {
		header = "kind,m,k,n,seed,method,mode,wire_k,reps,request_bytes,left_bytes,crc"
	}
	fmt.Println(header)
	selected, err := selection(benchNames, "ijk,ikj,panel,joined,literal,compact,vfp,compact32")
	if err != nil {
		return err
	}
	capacity, slots, firstSlot := 0x7ffff8, 8, 0
	if *verifyOrder && !*verifyLog {
		return fmt.Errorf("-verify-ordered is diagnostic only and requires -verify-log")
	}
	if *pairedSlots {
		if !*resident || *placement {
			return fmt.Errorf("-resident16 requires resident mode without placement")
		}
		capacity, slots, firstSlot = 0xfffff8, 4, 8
	}
	if *placement && (!*resident || len(selected) != 1) {
		return fmt.Errorf("-placement requires a single -only method and -resident")
	}
	if _, ok := density(*kind); !ok && !slices.Contains([]string{"files", "gain", "random", "normal", "diagonal", "spread", "repeat", "noisy", "int8", "bytes", "digits", "pixels", "axes", "chess", "chess-linear", "binary", "ternary", "mixed", "mnist", "mnist-cross", "mnist-tail"}, *kind) {
		return fmt.Errorf("invalid -kind")
	}
	if *kind == "files" && (strings.Contains(*shapes, ",") || *leftFile == "" || *rightFile == "") {
		return fmt.Errorf("-kind files needs -a, -b, and one -shapes entry")
	}
	if *benchReps < 0 || *benchReps > 10000 {
		return fmt.Errorf("invalid -bench-reps")
	}
	if *width < 1 || *width > 8192 || *span < 1 || *span > 8192 || *vocab < 1 || *vocab > 8192 || *rounds < 1 {
		return fmt.Errorf("invalid flags")
	}
	for _, shape := range strings.Split(*shapes, ",") {
		var m, k, n int
		if ct, _ := fmt.Sscanf(shape, "%dx%dx%d", &m, &k, &n); ct != 3 {
			if ct != 1 {
				return fmt.Errorf("bad shape")
			}
			k = m
			n = m
		}
		if min(m, k, n) < 1 || max(m, k, n) > 8192 || m*k*n > 2000000000 || 4*m*n+16 > 64<<20 {
			return fmt.Errorf("invalid dimensions")
		}
		rng := rand.New(rand.NewPCG(*seed, uint64(m*k+n)))
		var a, b []float32
		reps := min(256, max(1, 500000/(m*k*n)))
		if *benchReps != 0 {
			reps = *benchReps
			if reps > 2000000000/(m*k*n) {
				return fmt.Errorf("too many products per sample")
			}
		}
		if *kind == "files" {
			a, err = readMatrix(*leftFile, m*k)
			if err != nil {
				return err
			}
			b, err = readMatrix(*rightFile, k*n)
			if err != nil {
				return err
			}
		} else if *kind == "mnist" || *kind == "mnist-cross" || *kind == "mnist-tail" {
			source := matrixinput.MNIST
			if *kind == "mnist-cross" {
				source = matrixinput.MNISTCross
			} else if *kind == "mnist-tail" {
				source = matrixinput.MNISTTail
			}
			a, b, err = source(m, k, n)
			if err != nil {
				return err
			}
		} else if *kind == "chess" || *kind == "chess-linear" {
			a, b, err = matrixinput.Chess(m, k, n)
			if err != nil {
				return err
			}
			if *kind == "chess-linear" {
				for j := range b {
					b[j] = rng.Float32()*2 - 1
				}
			}
		} else if *kind == "digits" || *kind == "pixels" {
			var err error
			a, b, err = digits(m, k, n)
			if err != nil {
				return err
			}
			if *kind == "pixels" {
				for i := range a {
					a[i] *= 1.0 / 16
				}
				for i := range b {
					b[i] *= 1.0 / 16
				}
			}
		} else {
			a, b = fixture(m, k, n, rng)
		}
		type method struct {
			slot    uint32
			layout  uint32
			left    int
			name    string
			payload []byte
			sum     uint32
			worst   float64
		}
		var list []method
		for mode, name := range benchNames {
			if !slices.Contains(selected, mode) {
				continue
			}
			req, left, ok := (problem{a, b, m, k, n, *span, *width}).encode(name, reps)
			if !ok {
				fmt.Fprintf(os.Stderr, "skip %s %s: input does not fit format\n", shape, name)
				continue
			}
			if len(list) >= slots {
				return fmt.Errorf("select up to %d methods with -only", slots)
			}
			if len(req) > 64<<20 || (*resident && len(req) > capacity) {
				return fmt.Errorf("%s needs %d bytes, check RAM slot capacity or use -resident=false", name, len(req))
			}
			if *placement && 16+4*m*n > 8<<20 {
				return fmt.Errorf("output exceeds placement workspace")
			}
			slot := uint32(firstSlot + len(list))
			if p != nil && *resident {
				readLimit = 4 * time.Second
				if err := store(p, slot, req); err != nil {
					return fmt.Errorf("uploading %s %s: %w", shape, name, err)
				}
			}
			variants := 1
			if *placement {
				variants = 4
			}
			for layout := 0; layout < variants; layout++ {
				label := name
				data := req
				if *placement {
					label = fmt.Sprintf("%s@%d", name, layout)
					if layout > 0 {
						data = slices.Clone(req)
					}
				}
				if p == nil {
					fmt.Printf("%s,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%08x\n", *kind, m, k, n, *seed, label, word(req, 0), word(req, 2), reps, len(req), left, crc32.ChecksumIEEE(req[24:]))
				}
				list = append(list, method{name: label, payload: data, slot: slot, left: left, layout: uint32(layout)})
			}
		}
		if len(list) == 0 {
			return fmt.Errorf("no applicable methods")
		}
		if p == nil {
			continue
		}
		var version uint32
		for round := -1; round < *rounds; round++ {
			if round >= 0 {
				if round%2 == 0 {
					rng.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
				} else {
					slices.Reverse(list)
				}
			}
			for i := range list {
				f := &list[i]
				time.Sleep(6 * time.Millisecond)
				t := time.Now()
				readLimit = 4 * time.Second
				if m*k*n*reps > 25000000 {
					readLimit += time.Duration(m*k*n*reps) * 150 * time.Nanosecond
				}
				request := f.payload
				if *placement {
					request = words(0x31504d46, f.slot, uint32(len(f.payload)), uint32(reps), word(f.payload, 5), f.layout)
				} else if *resident {
					request = words(17, f.slot, uint32(len(f.payload)), uint32(reps), word(f.payload, 5))
				}
				r, e := retryProduct(p, request)
				elapsed := time.Since(t)
				if e != nil {
					return fmt.Errorf("%s %s %d: %w", shape, f.name, round, e)
				}
				if len(r) < 16 || word(r, 1) != uint32(reps) || (round != -1 || i != 0) && word(r, 3) != version {
					return fmt.Errorf("%s %s %d: mismatched repetition count or app version", shape, f.name, round)
				}
				version = word(r, 3)
				if *placement && version < 28 {
					return fmt.Errorf("placement comparison requires app v28")
				}
				expected := 16
				extra := ""
				if *pmu {
					expected = 40
					extra = ",,,,,,"
				}
				if round == -1 {
					if panelResult(word(f.payload, 0)) {
						r, e = normalizePanels(r, m, n)
						if e != nil {
							return fmt.Errorf("%s %s: %w", shape, f.name, e)
						}
					}
					var check comparison
					var overLimit int
					var err error
					if *verifyOrder {
						check, overLimit, err = verifySequential(r, a, b, m, k, n)
					} else if quantizedMode(word(f.payload, 0)) {
						check, err = verifyProjection(r, problem{a, b, m, k, n, *span, *width}, word(f.payload, 0))
					} else {
						check, err = verifyAll(r, a, b, m, k, n)
					}
					if err == nil {
						err = check.checkRounding(word(f.payload, 0))
					}
					if err != nil {
						return fmt.Errorf("%s %s: %w", shape, f.name, err)
					}
					f.worst = check.worst
					f.sum = word(r, 2)
					if *verifyLog {
						// Log SHA-256 and rolling sum in the same row-major order
						// for all layouts. Timed replies still return the wire sum.
						sum, suffix := f.sum, ""
						if *verifyOrder {
							suffix = fmt.Sprintf(" ordered_fp32=1 over_limit=%d", overLimit)
						} else if quantizedMode(word(f.payload, 0)) {
							suffix = " integer_exact=1"
						}
						if panelResult(word(f.payload, 0)) {
							sum = 0
							for q := range m * n {
								sum = sum*31 + word(r, 4+q)
							}
							suffix = fmt.Sprintf(" wire_checksum=%08x", f.sum)
						}
						fmt.Fprintf(os.Stderr, "verified kind=%s shape=%dx%dx%d seed=%d method=%s count=%d different=%d checksum=%08x sha256=%x%s\n",
							*kind, m, k, n, *seed, f.name, m*n, check.different, sum, sha256.Sum256(r[16:]), suffix)
					}
					le.PutUint32(f.payload[20:], 1)
					if *pmu {
						le.PutUint32(f.payload[20:], 2)
					}
				} else if len(r) != expected || word(r, 2) != f.sum {
					return fmt.Errorf("output changed: %s", f.name)
				}
				if *pmu && round >= 0 {
					extra = fmt.Sprintf(",%d,%d,%d,%d,%08x,%08x", word(r, 4), word(r, 5), word(r, 6), word(r, 7), word(r, 8), word(r, 9))
				}
				fmt.Printf("%s,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%08x,%d,%.3g%s\n", time.Now().UTC().Format(time.RFC3339Nano), *kind, m, k, n, round, i, f.name, word(r, 1), word(r, 0), elapsed.Microseconds(), len(f.payload), f.left, crc32.ChecksumIEEE(f.payload[24:]), word(r, 3), f.worst, extra)
			}
		}
	}
	return nil
}

func store(p io.ReadWriter, slot uint32, data []byte) error {
	for pos := 0; pos < len(data); {
		end := min(len(data), pos+4064)
		req := append(words(16, slot, uint32(pos)), data[pos:end]...)
		r, err := retryProduct(p, req)
		if err != nil {
			return fmt.Errorf("at byte %d: %w", pos, err)
		}
		if len(r) != 4 || word(r, 0) != uint32(end) {
			return fmt.Errorf("wrong upload acknowledgement")
		}
		pos = end
	}
	return nil
}

// Repeating a matrix product or an absolute-offset RAM fragment is safe.
// Never automatically resend a flash commit.
func retryProduct(p io.ReadWriter, data []byte) ([]byte, error) {
	for retry := 0; ; retry++ {
		r, e := call(p, 2, data)
		if e != os.ErrDeadlineExceeded || retry >= 3 {
			return r, e
		}
		fmt.Fprintln(os.Stderr, time.Now().UTC(), "retry after serial timeout, op", word(data, 0), "index", word(data, 1))
		time.Sleep(30 * time.Millisecond)
	}
}
