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
	rows       = flag.Int("m", 0, "A rows")
	depth      = flag.Int("k", 0, "A columns and B rows")
	cols       = flag.Int("n", 0, "B columns")
	leftFile   = flag.String("a", "", "left matrix: raw little-endian float32")
	rightFile  = flag.String("b", "", "right matrix: raw little-endian float32")
	resultFile = flag.String("out", "", "result file, must not already exist")
	format     = flag.String("format", "auto", "auto, memory, dense, stripe, dict, fused, combined, patch, compact, wide, adaptive, packed, dsp, scaled8, dsp-slab, scaled8-slab, adaptive24, row16, row16-combined, ternary, signs, affine8, affine8-slab, csr8, tile8, tile8-16, tile8-64, tile8-128, tile8-separate, pair8, pair8-full, pair8-match, scalar4, vector4, scalar4-24, vector4-24, vector4-w16, vector4-w32, vector4-w64, vector4-w32h16, vector4-w32h128, scalar4-w32, vector4-w16-24, vector4-w32-24, vector4-w64-24, vector4-w32h16-24, vector4-w32h128-24, panel4, panel4-24, pair8-2x2, pair8-match-2x2, patch16, patch16-combined")
	validate   = flag.Bool("verify", false, "verify every result against float64 on the Mac")
	jsonOutput = flag.Bool("json", false, "emit one JSON record for plan or mul")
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

func prepare() (calculation, error) {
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
	t := time.Now()
	x := problem{a, b, m, k, n, *span, *width}
	req, choice, ok := x.choose(*format)
	if !ok {
		return calculation{}, fmt.Errorf("unknown format, invalid span or unsuitable input for %q; try -format auto or -format dense", *format)
	}
	return calculation{x, req, choice, time.Since(t)}, nil
}
func usesStream(size, m, k, n int) bool {
	return *stream || *packOutput || size > 0x7ffff8 || m*k*n > 2000000000 || 16+4*m*n > 8<<20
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
	return productPlan{x.m, x.k, x.n, name, word(req, 0), 4 * (len(x.a) + len(x.b)), len(req) - 24,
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
}

// plan reads and encodes actual matrices without opening a USB device.
func plan() error {
	x, err := prepare()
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
	switch choice {
	case "patch16", "patch16-combined":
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
	phase("reading and encoding matrices on the Mac")
	job, e := prepare()
	if e != nil {
		return e
	}
	x, req, choice, prep := job.problem, job.req, job.choice, job.prep
	m, k, n := x.m, x.k, x.n
	readLimit = 4 * time.Second
	var t time.Time
	// STATUS was defined before app versions were added. Check a tiny
	// product only for the new format, before transmitting either matrix.
	if required := minimumVersion(choice); required > 0 {
		v, err := call(p, 2, words(0, 1, 1, 1, 1, 0, 0x3f800000, 0x3f800000))
		if err != nil {
			return err
		}
		if len(v) != 20 || word(v, 4) != 0x3f800000 {
			return fmt.Errorf("invalid app probe")
		}
		if word(v, 3) < required {
			if *format != "auto" && *format != "memory" {
				return fmt.Errorf("%s requires application v%d or later", choice, required)
			}
			t = time.Now()
			var ok bool
			req, choice, ok = x.chooseFor(*format, word(v, 3))
			if !ok {
				return fmt.Errorf("cannot select compatible format")
			}
			prep += time.Since(t)
		}
	}
	res := productResult{productPlan: x.describe(req, choice), Prepare: prep}
	if !res.Fits {
		return fmt.Errorf("encoded request exceeds 129 MiB")
	}
	phase("%s, %d encoded input bytes, %d FP32 output bytes", choice, res.Encoded, res.Output)
	t = time.Now()
	var reply []byte
	if res.Stream {
		limit := 4*time.Second + time.Duration(m*k*n)*35*time.Nanosecond
		reply, e = res.bulkProduct(p, req, m*n, limit)
	} else {
		phase("uploading to RAM")
		if e = store(p, 0, req); e != nil {
			return e
		}
		uploaded := time.Now()
		res.Upload = uploaded.Sub(t)
		phase("Pi computing and returning output")
		readLimit += time.Duration(m*k*n) * 150 * time.Nanosecond
		reply, e = retryProduct(p, words(17, 0, uint32(len(req)), 1, 0))
		res.Command = time.Since(uploaded)
		res.Returned = 4 * m * n
	}
	if e != nil {
		return e
	}
	res.Elapsed = time.Since(t)
	res.UTC = t.UTC().Format(time.RFC3339Nano)
	if len(reply) != 16+4*m*n || word(reply, 1) != 1 {
		return fmt.Errorf("unexpected result length or repetition count")
	}
	res.DeviceUS, res.Version = word(reply, 0), word(reply, 3)
	if *validate {
		phase("checking %d results against FP64 on the Mac", m*n)
		check, err := verifyAll(reply, x.a, x.b, m, k, n)
		if err != nil {
			return err
		}
		if err := check.checkRounding(res.Mode); err != nil {
			return err
		}
		res.Verified, res.Worst, res.Different = m*n, &check.worst, &check.different
		if !*jsonOutput {
			fmt.Printf("max normalized error %.4g\nverified=%d different_from_rounded_fp64=%d\n", check.worst, m*n, check.different)
		}
	}
	phase("writing FP32 output to %s", *resultFile)
	file, e := os.OpenFile(*resultFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = file.Write(reply[16:])
	closeErr := file.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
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
	if *jsonOutput {
		return json.NewEncoder(os.Stdout).Encode(res)
	}
	fmt.Printf("format=%s mode=%d input=%d bytes encoded=%d bytes prepare=%s Pi=%d us transfer+compute=%s\n", res.Format, res.Mode, res.Input, res.Encoded, prep, res.DeviceUS, res.Elapsed)
	fmt.Printf("output=%d bytes returned=%d bytes packed_chunks=%d checksum=%s app=%d\n", res.Output, res.Returned, res.PackedChunks, res.Checksum, res.Version)
	return nil
}
