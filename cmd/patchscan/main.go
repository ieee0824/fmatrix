// Command patchscan encodes a little-endian FP32 file without reading
// the whole matrix into memory. It then hashes the file and the restored
// rows independently. There is no USB access.
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"flag"
	fm "fmatrix"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
)

type measuredReader struct {
	io.ReaderAt
	reads, bytes, max int
}

func (r *measuredReader) ReadAt(p []byte, off int64) (int, error) {
	n, e := r.ReaderAt.ReadAt(p, off)
	r.bytes += n
	r.reads++
	r.max = max(r.max, n)
	return n, e
}

type report struct {
	M             int            `json:"m"`
	K             int            `json:"k"`
	Width         int            `json:"width"`
	RequestedBits int            `json:"requested_bits"`
	ReferenceBits int            `json:"reference_bits"`
	RawBytes      int            `json:"raw_bytes"`
	PackedBytes   int            `json:"packed_bytes"`
	Layout        fm.PatchLayout `json:"layout"`
	Reads         int            `json:"reads"`
	BytesRead     int            `json:"bytes_read"`
	LargestRead   int            `json:"largest_read"`
	Staged        int            `json:"input_buffer_bytes"`
	TotalAlloc    uint64         `json:"go_allocated_during_encoding"`
	Digest        string         `json:"input_sha256"`
	Restored      string         `json:"restored_sha256"`
	Payload       string         `json:"packed_sha256"`
}

func scan(src *os.File, m, k, width, bits int) (report, error) {
	if min(m, k, width) < 1 || max(m, k, width) > 8192 {
		return report{}, fmt.Errorf("expected dimensions in 1..8192")
	}
	st, err := src.Stat()
	if err != nil {
		return report{}, err
	}
	if !st.Mode().IsRegular() || st.Size() != int64(m*k*4) {
		return report{}, fmt.Errorf("wrong file size")
	}
	r := &measuredReader{ReaderAt: src}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	left, err := fm.ReadPatchConsensus(r, m, k, width, bits)
	runtime.ReadMemStats(&after)
	if err != nil {
		return report{}, err
	}
	if r.bytes != m*k*4 || r.reads != m*((k+width-1)/width) || r.max != min(k, width)*4 {
		return report{}, fmt.Errorf("unexpected reader access")
	}
	digest := sha256.New()
	if _, err = io.Copy(digest, io.NewSectionReader(src, 0, st.Size())); err != nil {
		return report{}, err
	}
	restored := sha256.New()
	// Limit the independent reconstruction to 256 KiB of FP32 plus one
	// 256 KiB serialization buffer, even when A contains 67M entries.
	band := min(m, (64<<10)/k)
	rows := make([]float32, band*k)
	wire := make([]byte, 4*len(rows))
	for first := 0; first < m; first += band {
		x := rows[:min(band, m-first)*k]
		left.UnpackRows(x, first)
		for j, v := range x {
			binary.LittleEndian.PutUint32(wire[4*j:], math.Float32bits(v))
		}
		restored.Write(wire[:4*len(x)])
	}
	raw, rev := fmt.Sprintf("%x", digest.Sum(nil)), fmt.Sprintf("%x", restored.Sum(nil))
	if raw != rev {
		return report{}, fmt.Errorf("restored bytes differ")
	}
	packed, ok := left.AppendPi(make([]byte, 0, left.Bytes()+4*k), make([]float32, k), 1, false)
	if !ok || len(packed) != left.Bytes()+4*k {
		return report{}, fmt.Errorf("prefix framing")
	}
	prefix := sha256.Sum256(packed[:left.Bytes()])
	return report{m, k, width, bits, left.ReferenceBits(), 4 * m * k, left.Bytes(), left.Layout(),
		r.reads, r.bytes, r.max, (m + 1) * r.max, after.TotalAlloc - before.TotalAlloc,
		raw, rev, fmt.Sprintf("%x", prefix)}, nil
}

func run() error {
	file := flag.String("a", "", "FP32 file in little-endian row-major order")
	m := flag.Int("m", 0, "left rows")
	k := flag.Int("k", 0, "left columns")
	span := flag.Int("span", 64, "columns in each group")
	bits := flag.Int("bits", 0, "reference width (0 for automatic)")
	flag.Parse()
	f, err := os.Open(*file)
	if err != nil {
		return err
	}
	defer f.Close()
	r, err := scan(f, *m, *k, *span, *bits)
	if err != nil {
		return err
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	return out.Encode(r)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
