package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"time"
)

var (
	rows        = flag.Int("m", 0, "A rows")
	depth       = flag.Int("k", 0, "A columns and B rows")
	cols        = flag.Int("n", 0, "B columns")
	leftFile    = flag.String("a", "", "left matrix: raw little-endian float32")
	rightFile   = flag.String("b", "", "right matrix: raw little-endian float32")
	resultFile  = flag.String("out", "", "result file, must not already exist")
	format      = flag.String("format", "auto", "auto, memory, dense, stripe, dict, fused, combined, patch, consensus, compact, wide, adaptive, packed, dsp, scaled8, dsp-slab, scaled8-slab, adaptive24, row16, row16-combined, ternary, signs, affine8, affine8-slab, csr8, tile8, tile8-16, tile8-64, tile8-128, tile8-separate, pair8, pair8-full, pair8-match, scalar4, vector4, scalar4-24, vector4-24, vector4-w16, vector4-w32, vector4-w64, vector4-w32h16, vector4-w32h128, scalar4-w32, vector4-w16-24, vector4-w32-24, vector4-w64-24, vector4-w32h16-24, vector4-w32h128-24, panel4, panel4-24, pair8-2x2, pair8-match-2x2, patch16, patch16-combined, patch8, patch8-combined, patch16-vector, patch16-pipe, patch8-scalar, patch8-vector or v30 patch, v32 projection, v34 full-depth, v35/v37 slab and v38 sum/A16 and v39 stream and v41 INT6 variants listed by -help (w4/w6/w8 are lossy)")
	validate    = flag.Bool("verify", false, "verify every result against float64 on the Mac")
	jsonOutput  = flag.Bool("json", false, "emit one JSON record for plan or mul")
	planVersion = flag.Uint("plan-version", 32, "target application version for offline plans")
)

func readMatrix(name string, count int) ([]float32, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() != 4*int64(count) {
		return nil, fmt.Errorf("%s: expected %d bytes", name, 4*count)
	}
	// The largest supported file is 256 MiB. Decode in chunks instead
	// of temporarily holding two copies of the input on the host.
	a := make([]float32, count)
	const block = 32768
	buf := make([]byte, 4*min(count, block))
	for i := 0; i < count; i += block {
		n := min(block, count-i)
		if _, err := io.ReadFull(f, buf[:4*n]); err != nil {
			return nil, err
		}
		for j := range n {
			x := word(buf, j)
			if x&0x7fffffff >= 0x7f800000 || x&0x7fffffff != 0 && x&0x7f800000 == 0 {
				return nil, fmt.Errorf("%s[%d]: use finite normal floats or zero", name, i+j)
			}
			a[i+j] = math.Float32frombits(x)
		}
	}
	if count > 0 {
		if n, err := f.Read(buf[:1]); n != 0 || err != io.EOF {
			return nil, fmt.Errorf("file size changed")
		}
	}
	return a, nil
}

type calculation struct {
	problem
	req    []byte
	choice string
	prep   time.Duration
}

// The status packet identifies SD generations, not application versions.
// A 1x1 product lets the planner choose once before encoding large files.
func appVersion(p io.ReadWriter, name string) (uint32, error) {
	if p == nil {
		if *planVersion == 0 || *planVersion > math.MaxUint32 {
			return 0, fmt.Errorf("invalid -plan-version")
		}
		if required := minimumVersion(name); uint32(*planVersion) < required {
			return 0, fmt.Errorf("%s requires application v%d or later", name, required)
		}
		return uint32(*planVersion), nil
	}
	required := minimumVersion(name)
	if name != "auto" && name != "memory" && required == 0 {
		return 0, nil
	}
	readLimit = 4 * time.Second
	v, err := call(p, 2, words(0, 1, 1, 1, 1, 0, 0x3f800000, 0x3f800000))
	if err != nil {
		return 0, err
	}
	if len(v) != 20 || word(v, 4) != 0x3f800000 || word(v, 3) == 0 {
		return 0, fmt.Errorf("invalid app probe")
	}
	if word(v, 3) < required {
		return 0, fmt.Errorf("%s requires application v%d or later", name, required)
	}
	return word(v, 3), nil
}

func prepare(p io.ReadWriter) (calculation, error) {
	m, k, n := *rows, *depth, *cols
	if min(m, k, n) <= 0 || max(m, k, n) > 8192 || m*k*n > 1<<36 || 4*m*n > 64<<20 {
		return calculation{}, fmt.Errorf("check -m -k -n and device limits")
	}
	a, e := readMatrix(*leftFile, m*k)
	if e != nil {
		return calculation{}, e
	}
	b, e := readMatrix(*rightFile, k*n)
	if e != nil {
		return calculation{}, e
	}
	version, e := appVersion(p, *format)
	if e != nil {
		return calculation{}, e
	}
	t := time.Now()
	x := problem{a, b, m, k, n, *span, *width}
	req, choice, ok := x.chooseFor(*format, version)
	if !ok {
		return calculation{}, fmt.Errorf("unknown format, invalid span or unsuitable input for %q; try -format auto or -format dense", *format)
	}
	return calculation{x, req, choice, time.Since(t)}, nil
}
func usesStream(size, m, k, n int) bool {
	return *stream || *packOutput || *reuseLeft || size > 0x7ffff8 || m*k*n > 2000000000 || 16+4*m*n > 8<<20
}

type productPlan struct {
	M       int    `json:"m"`
	K       int    `json:"k"`
	N       int    `json:"n"`
	Format  string `json:"format"`
	Mode    uint32 `json:"mode"`
	Input   int    `json:"input_bytes"`
	Encoded int    `json:"encoded_bytes"`
	Output  int    `json:"output_bytes"`
	Stream  bool   `json:"stream"`
	Fits    bool   `json:"fits"`
	WireK   int    `json:"wire_k,omitempty"`
}

func (x problem) describe(req []byte, name string) productPlan {
	wire := 0
	if name == "pair8-match" || name == "pair8-match-2x2" {
		wire = int(word(req, 2))
	}
	return productPlan{x.m, x.k, x.n, name, word(req, 0), 4 * x.k * (x.m + x.n), len(req) - 24,
		4 * x.m * x.n, usesStream(len(req), x.m, x.k, x.n), len(req) <= 129<<20, wire}
}

type productResult struct {
	productPlan
	transferTimes
	UTC       string        `json:"utc"`
	Prepare   time.Duration `json:"prepare_ns"`
	Elapsed   time.Duration `json:"transfer_compute_ns"`
	DeviceUS  uint32        `json:"device_us"`
	Version   uint32        `json:"version"`
	Checksum  string        `json:"checksum"`
	Verified  int           `json:"verified_elements"`
	Worst     *float64      `json:"max_normalized_error,omitempty"`
	Different *int          `json:"different_from_rounded_fp64,omitempty"`
	Verifier  string        `json:"verifier,omitempty"`
}

// plan reads and encodes actual matrices without opening a USB device.
func plan() error {
	if tiled() {
		return tiledProduct(nil)
	}
	x, err := prepare(nil)
	if err != nil {
		return err
	}
	info := x.describe(x.req, x.choice)
	if *jsonOutput {
		if err := json.NewEncoder(os.Stdout).Encode(info); err != nil {
			return err
		}
	} else {
		fmt.Printf("format=%s mode=%d input=%d bytes encoded=%d bytes output=%d bytes saved=%.3f%% stream=%t fits=%t\n",
			info.Format, info.Mode, info.Input, info.Encoded, info.Output, 100*float64(info.Input-info.Encoded)/float64(info.Input), info.Stream, info.Fits)
		if info.WireK != 0 {
			fmt.Printf("original_k=%d wire_k=%d\n", info.K, info.WireK)
		}
	}
	if !info.Fits {
		return fmt.Errorf("encoded request exceeds 129 MiB")
	}
	return nil
}
func minimumVersion(choice string) uint32 {
	if id := modes[choice]; projectionMode(id) && id >= 116 {
		return 43
	}
	if id := modes[choice]; projectionMode(id) && id >= 111 {
		return 41
	}
	if id := modes[choice]; projectionMode(id) && id >= 105 {
		return 39
	}
	if id := modes[choice]; sumMode(id) || id == 103 || id == 104 {
		return 38
	}
	if blockMode(modes[choice]) {
		return 37
	}
	if slabMode(modes[choice]) {
		return 35
	}
	if batchMode(modes[choice]) {
		return 34
	}
	if projectionMode(modes[choice]) {
		return 32
	}
	if id := modes[choice]; id >= 61 && id <= 82 {
		return 30
	}
	switch choice {
	case "patch8", "patch8-combined", "patch16-vector", "patch16-pipe", "patch8-scalar", "patch8-vector":
		return 29
	case "patch16", "patch16-combined", "consensus":
		return 27
	case "vector4-w32h128-24", "panel4", "panel4-24", "pair8-2x2", "pair8-match-2x2":
		return 26
	case "vector4-w16", "vector4-w32", "vector4-w64", "vector4-w32h16", "vector4-w32h128", "scalar4-w32", "vector4-w16-24", "vector4-w32-24", "vector4-w64-24", "vector4-w32h16-24":
		return 25
	case "scalar4", "vector4", "scalar4-24", "vector4-24":
		return 24
	case "pair8", "pair8-full", "pair8-match":
		return 23
	case "csr8", "tile8", "tile8-16", "tile8-64", "tile8-128", "tile8-separate":
		return 22
	case "affine8", "affine8-slab":
		return 21
	case "ternary", "signs":
		return 19
	case "row16", "literal-row16", "row16-combined":
		return 18
	case "adaptive24":
		return 17
	case "dsp-slab", "scaled8-slab":
		return 16
	case "scaled8":
		return 15
	}
	return 0
}

func product(p io.ReadWriter) error {
	if *resultFile == "" {
		return fmt.Errorf("specify a new file with -out")
	}
	if _, e := os.Stat(*resultFile); !os.IsNotExist(e) {
		return fmt.Errorf("refusing to replace %s", *resultFile)
	}
	if tiled() {
		return tiledProduct(p)
	}
	phase("reading and encoding matrices on the Mac")
	job, e := prepare(p)
	if e != nil {
		return e
	}
	var res productResult
	data, e := job.execute(p, &res)
	if e != nil {
		return e
	}
	phase("writing FP32 output to %s", *resultFile)
	file, e := os.OpenFile(*resultFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = file.Write(data)
	closeErr := file.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if *jsonOutput {
		return json.NewEncoder(os.Stdout).Encode(res)
	}
	fmt.Printf("format=%s mode=%d input=%d bytes encoded=%d bytes prepare=%s Pi=%d us transfer+compute=%s\n", res.Format, res.Mode, res.Input, res.Encoded, res.Prepare, res.DeviceUS, res.Elapsed)
	fmt.Printf("output=%d bytes returned=%d bytes packed_chunks=%d checksum=%s app=%d\n", res.Output, res.Returned, res.PackedChunks, res.Checksum, res.Version)
	return nil
}

// execute handles a single request. Tiled and ordinary products follow
// exactly the same transfer, device limit and independent verification path.
func (job calculation) execute(p io.ReadWriter, res *productResult) ([]byte, error) {
	return job.executeWith(p, res, nil, nil)
}

func (job calculation) executeWith(p io.ReadWriter, res *productResult, prior *retainedLeft, original io.ReaderAt) ([]byte, error) {
	x, req, choice, prep := job.problem, job.req, job.choice, job.prep
	m, k, n := x.m, x.k, x.n
	readLimit = 4 * time.Second
	*res = productResult{productPlan: x.describe(req, choice), Prepare: prep}
	if !res.Fits {
		return nil, fmt.Errorf("encoded request exceeds 129 MiB")
	}
	phase("%s, %d encoded input bytes, %d FP32 output bytes", choice, res.Encoded, res.Output)
	t := time.Now()
	var reply []byte
	var e error
	if res.Stream {
		limit := 4*time.Second + time.Duration(m*k*n)*35*time.Nanosecond
		reply, e = res.streamProduct(p, req, m*n, limit, prior)
	} else {
		phase("uploading to RAM")
		if e = store(p, 0, req); e != nil {
			return nil, e
		}
		uploaded := time.Now()
		res.Upload = uploaded.Sub(t)
		phase("Pi computing and returning output")
		readLimit += time.Duration(m*k*n) * 150 * time.Nanosecond
		reply, e = retryProduct(p, words(17, 0, uint32(len(req)), 1, 0))
		if e == nil && panelResult(res.Mode) {
			reply, e = normalizePanels(reply, m, n)
		}
		res.Command = time.Since(uploaded)
		res.Returned = 4 * m * n
	}
	if e != nil {
		return nil, e
	}
	res.Elapsed = time.Since(t)
	res.UTC = t.UTC().Format(time.RFC3339Nano)
	if len(reply) != 16+4*m*n || word(reply, 1) != 1 {
		return nil, fmt.Errorf("unexpected result length or repetition count")
	}
	res.DeviceUS, res.Version = word(reply, 0), word(reply, 3)
	if *validate {
		phase("checking %d results on the Mac", m*n)
		check, verifier, err := verifyMode(reply, x, res.Mode, original)
		if err != nil {
			return nil, err
		}
		res.Verifier = verifier
		if err := check.checkRounding(res.Mode); err != nil {
			return nil, err
		}
		res.Verified, res.Worst, res.Different = m*n, &check.worst, &check.different
		if !*jsonOutput && !tiled() {
			fmt.Printf("max normalized error %.4g\nverified=%d different_from_rounded_fp64=%d\n", check.worst, m*n, check.different)
		}
	}
	var sum uint32
	for i := range m * n {
		v := word(reply, 4+i)
		if v<<1 == 0 {
			v = 0
		}
		sum = sum*16777619 ^ v
	}
	res.Checksum = fmt.Sprintf("%08x", sum)
	return reply[16:], nil
}
