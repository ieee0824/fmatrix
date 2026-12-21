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
	"time"
)

var tileCols = flag.Int("tile-cols", 0, "split file products into this many output columns per USB request")

type tileProduct struct {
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
	PeakInput  int           `json:"max_request_bytes"`
	PeakOutput int           `json:"max_product_bytes"`
	PeakData   int           `json:"max_request_plus_product_bytes"`
	Returned   int           `json:"returned_bytes,omitempty"`
	Verified   int           `json:"verified_elements,omitempty"`
	DeviceUS   uint64        `json:"device_us,omitempty"`
	Prepare    time.Duration `json:"prepare_ns"`
	Elapsed    time.Duration `json:"transfer_compute_ns,omitempty"`
	SHA256     string        `json:"output_sha256,omitempty"`
	Tiles      []tileProduct `json:"tiles"`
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
				return nil, fmt.Errorf("right matrix[%d]: use finite normal floats or zero", i*n+start+j)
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
func tileEncoder(a []float32, m, k int, format string, version uint32) func(problem) ([]byte, string, bool) {
	var d *fm.Dictionary
	switch format {
	case "patch16", "patch16-combined":
		d = fm.Patch(a, m, k, *span)
	case "row16-combined", "combined":
		d = fm.Compress(a, m, k, *width)
	}
	return func(x problem) ([]byte, string, bool) {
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
		default:
			req, _, ok = d.AppendPiPatch16(req, x.b, x.n, format == "patch16-combined")
		}
		return req, format, ok
	}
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

func tiledProduct(p io.ReadWriter) error {
	m, k, n, size := *rows, *depth, *cols, *tileCols
	if min(m, k, n, size, *span, *width) < 1 || max(m, k, n, size, *span, *width) > 8192 {
		return fmt.Errorf("check dimensions, -tile-cols, -width and -span (1..8192)")
	}
	size = min(size, n)
	if m*k*size > 1<<36 || m*size > 1<<24 {
		return fmt.Errorf("a tile exceeds device limits, use -tile-cols %d or smaller", min((1<<36)/(m*k), (1<<24)/m))
	}
	a, err := readMatrix(*leftFile, m*k)
	if err != nil {
		return err
	}
	r, err := os.Open(*rightFile)
	if err != nil {
		return err
	}
	defer r.Close()
	stat, err := r.Stat()
	if err != nil {
		return err
	}
	if !stat.Mode().IsRegular() || stat.Size() != int64(4*k*n) {
		return fmt.Errorf("right input must be a regular file of %d bytes", 4*k*n)
	}
	version, err := appVersion(p, *format)
	if err != nil {
		return err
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
	t := time.Now()
	encode := tileEncoder(a, m, k, *format, version)
	result.Prepare = time.Since(t)
	for start := 0; start < n; start += size {
		w := min(size, n-start)
		phase("columns %d..%d of %d", start+1, start+w, n)
		b, err := readColumns(r, k, n, start, w)
		if err != nil {
			return err
		}
		x := problem{a, b, m, k, w, *span, *width}
		t = time.Now()
		req, choice, ok := encode(x)
		if !ok {
			return fmt.Errorf("cannot encode columns %d..%d as %s", start+1, start+w, *format)
		}
		plan := x.describe(req, choice)
		if !plan.Fits {
			return fmt.Errorf("columns %d..%d exceed 129 MiB, reduce -tile-cols or choose a smaller format", start+1, start+w)
		}
		tile := tileProduct{Start: start, productResult: productResult{productPlan: plan, Prepare: time.Since(t)}}
		if p != nil {
			job := calculation{x, req, choice, tile.Prepare}
			data, err := job.execute(p, &tile.productResult)
			if err != nil {
				return fmt.Errorf("columns %d..%d: %w", start+1, start+w, err)
			}
			if start > 0 && tile.Version != result.Tiles[0].Version {
				return fmt.Errorf("application changed during product")
			}
			if err := putColumns(out, data, m, n, start, w); err != nil {
				return err
			}
			result.Verified += tile.Verified
			result.Returned += tile.Returned
			result.Elapsed += tile.Elapsed
			result.DeviceUS += uint64(tile.DeviceUS)
		}
		result.Tiles = append(result.Tiles, tile)
		result.PeakInput = max(result.PeakInput, len(req))
		result.PeakOutput = max(result.PeakOutput, plan.Output)
		result.PeakData = max(result.PeakData, len(req)+plan.Output)
		result.Encoded += int64(plan.Encoded)
		result.Prepare += tile.Prepare
	}
	end, err := r.Stat()
	if err != nil {
		return err
	}
	if end.Size() != stat.Size() || !end.ModTime().Equal(stat.ModTime()) {
		return fmt.Errorf("right input changed during product")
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
	fmt.Printf("tiles=%d input=%d bytes sent_payload=%d bytes output=%d bytes largest_request_plus_product=%d bytes\n", len(result.Tiles), result.Input, result.Encoded, result.Output, result.PeakData)
	if p != nil {
		fmt.Printf("Pi=%d us transfer+compute=%s verified=%d sha256=%s\n", result.DeviceUS, result.Elapsed, result.Verified, result.SHA256)
	}
	return nil
}
