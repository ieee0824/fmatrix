package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	fm "fmatrix"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"
)

var tileCols = flag.Int("tile-cols", 0, "split file products into this many output columns per USB request")
var tileRows = flag.Int("tile-rows", 0, "split file products into this many output rows per USB request")

func tiled() bool {
	return *tileCols != 0 || *tileRows != 0 || *tileMiB != 0 || *fitEncoded || *reuseLeft
}

type tileProduct struct {
	Row   int `json:"first_row,omitempty"`
	Start int `json:"first_column"`
	productResult
}

type tiledResult struct {
	M          int           `json:"m"`
	K          int           `json:"k"`
	N          int           `json:"n"`
	Input      int           `json:"input_bytes"`
	Output     int           `json:"output_bytes"`
	Encoded    int64         `json:"encoded_bytes"`
	Sent       int64         `json:"sent_payload_bytes,omitempty"`
	Reused     int64         `json:"reused_bytes,omitempty"`
	PeakInput  int           `json:"max_request_bytes"`
	PeakOutput int           `json:"max_product_bytes"`
	PeakData   int           `json:"max_request_plus_product_bytes"`
	Budget     int           `json:"budget_bytes,omitempty"`
	GridCost   int64         `json:"dense_requests_bytes,omitempty"`
	Layout     time.Duration `json:"layout_ns,omitempty"`
	Returned   int           `json:"returned_bytes,omitempty"`
	Verified   int           `json:"verified_elements,omitempty"`
	DeviceUS   uint64        `json:"device_us,omitempty"`
	Prepare    time.Duration `json:"prepare_ns"`
	Elapsed    time.Duration `json:"transfer_compute_ns,omitempty"`
	SHA256     string        `json:"output_sha256,omitempty"`
	Tiles      []tileProduct `json:"tiles"`
	count      int
	version    uint32
}

// Read just the requested columns. B remains in its original row-major
// file on the host, while the device sees an ordinary K by width operand.
func readColumns(r io.ReaderAt, k, n, start, width int) ([]float32, error) {
	if min(k, n, width) < 1 || start < 0 || start > n-width || max(k, n) > 8192 {
		return nil, fmt.Errorf("invalid column interval")
	}
	buf := make([]byte, 4*width)
	b := make([]float32, k*width)
	for i := range k {
		if _, err := r.ReadAt(buf, int64(4*(i*n+start))); err != nil {
			return nil, err
		}
		for j := range width {
			u := word(buf, j)
			if u&0x7fffffff >= 0x7f800000 || u&0x7fffffff != 0 && u&0x7f800000 == 0 {
				return nil, fmt.Errorf("input window[%d]: use finite normal floats or zero", i*n+start+j)
			}
			b[i*width+j] = math.Float32frombits(u)
		}
	}
	return b, nil
}

func putColumns(w io.WriterAt, data []byte, m, n, start, width int) error {
	if min(m, n, width) < 1 || start < 0 || start > n-width || max(m, n) > 8192 || len(data) != 4*m*width {
		return fmt.Errorf("invalid output tile")
	}
	for i := range m {
		count, err := w.WriteAt(data[4*i*width:4*(i+1)*width], int64(4*(i*n+start)))
		if err != nil {
			return err
		}
		if count != 4*width {
			return io.ErrShortWrite
		}
	}
	return nil
}

// The right operand changes between requests. Reuse a dictionary when
// its encoding depends only on A. General auto and memory choices may
// vary per tile and so go through the usual two-input planner.
type bandCodec struct {
	dict    *fm.Dictionary
	patch   *fm.PatchLeft
	compact *fm.Compact
	quad    *fm.Panel4Left
	encode  func(problem) ([]byte, string, bool)
}

func tileEncoder(a []float32, m, k int, format string, version uint32) bandCodec {
	var d *fm.Dictionary
	var patch *fm.PatchLeft
	var left *fm.Compact
	var quad *fm.Panel4Left
	switch format {
	case "patch16", "patch16-combined", "patch8", "patch8-combined", "patch16-vector", "patch16-pipe", "patch8-scalar", "patch8-vector":
		bits := 16
		if format == "patch8" || format == "patch8-combined" || format == "patch8-vector" || format == "patch8-scalar" {
			bits = 8
		}
		patch, _ = fm.Patch(a, m, k, *span).PackPatchLeft(bits)
		if patch == nil {
			return bandCodec{encode: func(problem) ([]byte, string, bool) { return nil, format, false }}
		}
	case "panel4", "panel4-24":
		quad, _ = fm.PackPiPanel4Left(a, m, k, format == "panel4-24")
	case "row16-combined", "combined":
		d = fm.Compress(a, m, k, *width)
	default:
		if leftFirst(modes[format]) {
			left = fm.PackLeftAdaptive(a, m, k)
		}
	}
	encode := func(x problem) ([]byte, string, bool) {
		if patch != nil {
			req := words(modes[format], uint32(m), uint32(k), uint32(x.n), 1, 0)
			req, ok := patch.AppendPi(req, x.b, x.n, format != "patch8" && format != "patch16")
			return req, format, ok
		}
		if quad != nil {
			req := words(modes[format], uint32(m), uint32(k), uint32(x.n), 1, 0)
			req, ok := quad.AppendPi(req, x.b, x.n)
			return req, format, ok
		}
		if left != nil {
			b := fm.PackRightAdaptive(x.b, k, x.n)
			req := words(modes[format], uint32(m), uint32(k), uint32(x.n), 1, 0, uint32(left.Bytes()))
			req = slices.Grow(req, left.Bytes()+b.Bytes())
			return b.AppendTo(left.AppendTo(req)), format, true
		}
		if d == nil {
			return x.chooseFor(format, version)
		}
		req := words(modes[format], uint32(m), uint32(k), uint32(x.n), 1, 0)
		var ok bool
		switch format {
		case "row16-combined":
			req, _, ok = d.AppendPiRow16Combined(req, x.b, x.n)
		case "combined":
			req, _, ok = d.AppendPiCombined(req, x.b, x.n)
		}
		return req, format, ok
	}
	return bandCodec{dict: d, patch: patch, compact: left, quad: quad, encode: encode}
}

// Publish a complete file without ever replacing a pre-existing path.
// A concurrent creator wins. The temporary file is always in the same
// directory as the final name so linking can be atomic.
func publishTiles(f *os.File, name string, size int) (string, error) {
	if err := f.Sync(); err != nil {
		return "", err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", err
	}
	if n != int64(size) {
		return "", fmt.Errorf("incomplete output file")
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if err := os.Link(f.Name(), name); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

type inputFile struct {
	*os.File
	before os.FileInfo
}

func openInput(name string, count int) (inputFile, error) {
	f, err := os.Open(name)
	if err != nil {
		return inputFile{}, err
	}
	info, err := f.Stat()
	if err == nil && (!info.Mode().IsRegular() || info.Size() != 4*int64(count)) {
		err = fmt.Errorf("%s: expected regular file of %d bytes", name, 4*count)
	}
	if err != nil {
		f.Close()
		return inputFile{}, err
	}
	return inputFile{f, info}, nil
}

func (f inputFile) unchanged() error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() != f.before.Size() || !info.ModTime().Equal(f.before.ModTime()) {
		return fmt.Errorf("%s changed during product", f.Name())
	}
	return nil
}

func tileShape(m, k, n, h, w int) (int, int, error) {
	if min(m, k, n) < 1 || min(h, w) < 0 || max(m, k, n, h, w) > 8192 {
		return 0, 0, fmt.Errorf("check dimensions (1..8192) and tile sizes (0..8192)")
	}
	if h == 0 || h > m {
		h = m
	}
	if w == 0 || w > n {
		w = n
	}
	if *fitEncoded {
		if *tileMiB < 1 || *tileMiB > 193 {
			return 0, 0, fmt.Errorf("-tile-packed requires -tile-mib 1..193")
		}
		return h, w, nil
	}
	if *tileMiB != 0 {
		if *tileMiB < 1 || *tileMiB > 193 {
			return 0, 0, fmt.Errorf("-tile-mib must be in 1..193 or 0 to disable")
		}
		if *format == "panel4" {
			return fitPanelGrid(m, k, n, h, w, *tileMiB<<20, *reuseLeft)
		}
		return fitGrid(m, k, n, h, w, *tileMiB<<20)
	}
	if h*k*w > 1<<36 || h*w > 1<<24 {
		return 0, 0, fmt.Errorf("a tile exceeds device limits, reduce -tile-rows or use -tile-cols %d or smaller", min((1<<36)/(h*k), (1<<24)/h))
	}
	return h, w, nil
}

// Keep the whole inner dimension in every request. Each result is
// produced once, with no host accumulation of FP32 partial sums.
func tiledProduct(p io.ReadWriter) error {
	m, k, n := *rows, *depth, *cols
	height, size, err := tileShape(m, k, n, *tileRows, *tileCols)
	if err != nil {
		return err
	}
	if min(*span, *width) < 1 || max(*span, *width) > 8192 {
		return fmt.Errorf("check -width and -span (1..8192)")
	}
	left, err := openInput(*leftFile, m*k)
	if err != nil {
		return err
	}
	defer left.Close()
	right, err := openInput(*rightFile, k*n)
	if err != nil {
		return err
	}
	defer right.Close()
	probe := *format
	if *reuseLeft {
		if !leftFirst(modes[*format]) {
			return fmt.Errorf("-tile-reuse requires a fixed format with A first, such as patch16-combined")
		}
		// Some eligible formats predate mandatory version queries.
		probe = "auto"
	}
	version, err := appVersion(p, probe)
	if err != nil {
		return err
	}
	if required := minimumVersion(*format); version < required {
		return fmt.Errorf("%s requires application v%d or later", *format, required)
	}
	if *reuseLeft && (*format == "panel4" || *format == "panel4-24") && version < 29 {
		return fmt.Errorf("-tile-reuse with panel4 requires application v29 or later")
	}
	if *reuseLeft && version < 28 {
		return fmt.Errorf("-tile-reuse requires application v28 or later")
	}
	var out *os.File
	if p != nil {
		out, err = os.CreateTemp(filepath.Dir(*resultFile), ".fmtiles-*")
		if err != nil {
			return err
		}
		defer os.Remove(out.Name())
		defer out.Close()
	}
	result := tiledResult{M: m, K: k, N: n, Input: 4 * k * (m + n), Output: 4 * m * n}
	if *tileMiB > 0 {
		result.Budget = *tileMiB << 20
		phase("up to %d rows x %d columns per request, budget %d MiB, use encoded costs=%t", height, size, *tileMiB, *fitEncoded)
	}
	for row := 0; row < m; row += height {
		h := min(height, m-row)
		window := io.NewSectionReader(left, int64(4*row*k), int64(4*h*k))
		a, err := readColumns(window, h, k, 0, k)
		if err != nil {
			return fmt.Errorf("left rows %d..%d: %w", row+1, row+h, err)
		}
		var dst io.WriterAt
		if out != nil {
			dst = io.NewOffsetWriter(out, int64(4*row*n))
		}
		if err := result.band(p, dst, right, a, row, h, size, version); err != nil {
			return fmt.Errorf("rows %d..%d: %w", row+1, row+h, err)
		}
	}
	for _, file := range []inputFile{left, right} {
		if err := file.unchanged(); err != nil {
			return err
		}
	}
	if out != nil {
		result.SHA256, err = publishTiles(out, *resultFile, result.Output)
		if err != nil {
			return err
		}
	}
	if *jsonOutput {
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	fmt.Printf("tiles=%d input=%d bytes sent_payload=%d bytes output=%d bytes largest_request_plus_product=%d bytes\n", result.count, result.Input, result.Encoded-result.Reused, result.Output, result.PeakData)
	if *reuseLeft {
		fmt.Printf("encoded=%d bytes reused=%d bytes\n", result.Encoded, result.Reused)
	}
	if p != nil {
		fmt.Printf("Pi=%d us transfer+compute=%s verified=%d sha256=%s\n", result.DeviceUS, result.Elapsed, result.Verified, result.SHA256)
	}
	return nil
}

func (result *tiledResult) band(p io.ReadWriter, out io.WriterAt, r io.ReaderAt, a []float32, row, m, size int, version uint32) error {
	k, n := result.K, result.N
	t := time.Now()
	codec := tileEncoder(a, m, k, *format, version)
	result.Prepare += time.Since(t)
	t = time.Now()
	bands, err := codec.columns(r, a, m, k, n, size, result.Budget)
	if err != nil {
		return err
	}
	if *fitEncoded {
		result.Layout += time.Since(t)
	}
	var prior *retainedLeft
	if *reuseLeft {
		prior = new(retainedLeft)
	}
	for _, band := range bands {
		start, w := band.first, band.width
		phase("rows %d..%d of %d, columns %d..%d of %d", row+1, row+m, result.M, start+1, start+w, n)
		b, err := readColumns(r, k, n, start, w)
		if err != nil {
			return fmt.Errorf("right input: %w", err)
		}
		x := problem{a, b, m, k, w, *span, *width}
		t = time.Now()
		req, choice, ok := codec.encode(x)
		if !ok {
			return fmt.Errorf("cannot encode columns %d..%d as %s", start+1, start+w, *format)
		}
		plan := x.describe(req, choice)
		if band.request != 0 && band.request != len(req) {
			return fmt.Errorf("columns %d..%d: actual size %d differs from the plan %d", start+1, start+w, len(req), band.request)
		}
		if result.Budget > 0 {
			result.GridCost += int64(requestHeader + plan.Input)
		}
		if !plan.Fits {
			return fmt.Errorf("columns %d..%d exceed 129 MiB, reduce -tile-rows or -tile-cols or choose a smaller format", start+1, start+w)
		}
		if result.Budget > 0 && len(req)+plan.Output > result.Budget {
			return fmt.Errorf("columns %d..%d: %s exceeds the FP32 budget after encoding, use -format memory or reduce tile dimensions", start+1, start+w, choice)
		}
		tile := tileProduct{Row: row, Start: start, productResult: productResult{productPlan: plan, Prepare: time.Since(t)}}
		if p != nil {
			job := calculation{x, req, choice, tile.Prepare}
			data, err := job.executeWith(p, &tile.productResult, prior)
			if err != nil {
				return fmt.Errorf("columns %d..%d: %w", start+1, start+w, err)
			}
			if result.count > 0 && tile.Version != result.version {
				return fmt.Errorf("application changed during product")
			}
			result.version = tile.Version
			if err := putColumns(out, data, m, n, start, w); err != nil {
				return err
			}
			result.Verified += tile.Verified
			result.Returned += tile.Returned
			result.Elapsed += tile.Elapsed
			result.DeviceUS += uint64(tile.DeviceUS)
		} else if prior != nil {
			next, err := leftOf(req, 0)
			if err != nil {
				return err
			}
			offset, err := prior.resume(nil, req, next)
			if err != nil {
				return err
			}
			tile.Reused = max(0, offset-requestHeader)
			*prior = next
		}
		result.count++
		if *jsonOutput {
			result.Tiles = append(result.Tiles, tile)
		}
		result.PeakInput = max(result.PeakInput, len(req))
		result.PeakOutput = max(result.PeakOutput, plan.Output)
		result.PeakData = max(result.PeakData, len(req)+plan.Output)
		result.Encoded += int64(plan.Encoded)
		if prior != nil {
			result.Reused += int64(tile.Reused)
			result.Sent = result.Encoded - result.Reused
		}
		result.Prepare += tile.Prepare
	}
	return nil
}
