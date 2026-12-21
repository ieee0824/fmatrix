package main

import (
	"flag"
	fm "fmatrix"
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
	format     = flag.String("format", "auto", "auto, dense, stripe, dict, fused, patch, compact, wide, adaptive, packed or dsp")
	validate   = flag.Bool("verify", false, "verify every result against float64 on the Mac")
)

func readMatrix(name string, count int) ([]float32, error) {
	st, e := os.Stat(name)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() != 4*int64(count) {
		return nil, fmt.Errorf("%s: expected %d bytes", name, 4*count)
	}
	raw, e := os.ReadFile(name)
	if e != nil {
		return nil, e
	}
	if len(raw) != 4*count {
		return nil, fmt.Errorf("file size changed")
	}
	a := make([]float32, count)
	for i := range a {
		x := word(raw, i)
		if x&0x7fffffff >= 0x7f800000 || x&0x7fffffff != 0 && x&0x7f800000 == 0 {
			return nil, fmt.Errorf("%s[%d]: use finite normal floats or zero", name, i)
		}
		a[i] = math.Float32frombits(x)
	}
	return a, nil
}
func product(p io.ReadWriter) error {
	m, k, n := *rows, *depth, *cols
	if min(m, k, n) <= 0 || max(m, k, n) > 8192 || m*k*n > 1<<36 || 4*m*n > 64<<20 || *resultFile == "" {
		return fmt.Errorf("check -m -k -n -a -b -out and device limits")
	}
	if _, e := os.Stat(*resultFile); !os.IsNotExist(e) {
		return fmt.Errorf("refusing to replace %s", *resultFile)
	}
	a, e := readMatrix(*leftFile, m*k)
	if e != nil {
		return e
	}
	b, e := readMatrix(*rightFile, k*n)
	if e != nil {
		return e
	}
	readLimit = 4*time.Second + time.Duration(m*k*n)*150*time.Nanosecond
	t := time.Now()
	req := words(5, uint32(m), uint32(k), uint32(n), 1, 0)
	switch *format {
	case "auto", "dense", "dict", "fused", "stripe", "packed":
		var dict []byte
		if *format == "packed" {
			le.PutUint32(req, 13)
		}
		if *format == "stripe" {
			le.PutUint32(req, 10)
		}
		if *format != "dense" && *format != "stripe" && *format != "packed" {
			d := fm.Compress(a, m, k, 32)
			packed, ok := d.AppendPi(nil)
			if ok && (*format != "auto" || len(packed) < 2*len(a)) {
				dict = packed
			}
			if !ok && *format != "auto" {
				return fmt.Errorf("not suitable for the 128-template dictionary, use compact or dense")
			}
		}
		req = floats(req, b)
		if dict != nil {
			le.PutUint32(req, 3)
			if *format == "fused" {
				le.PutUint32(req, 9)
			}
			req = append(req, dict...)
		} else {
			req = floats(req, a)
		}
	case "patch":
		if *span < 1 || *span > 8192 {
			return fmt.Errorf("invalid correction width")
		}
		le.PutUint32(req, 11)
		req = floats(req, b)
		var ok bool
		req, ok = fm.Patch(a, m, k, *span).AppendPiPatch(req)
		if !ok {
			return fmt.Errorf("not suitable for sparse corrections, try compact or dense")
		}
	case "dsp":
		le.PutUint32(req, 7)
		var ok bool
		req, ok = fm.AppendBytes(req, a, b, m, k, n)
		if !ok {
			return fmt.Errorf("dsp requires both inputs to be exact signed bytes")
		}
	case "compact", "wide", "adaptive":
		le.PutUint32(req, 6)
		packA, packB := fm.PackLeft, fm.PackRight
		if *format != "compact" {
			le.PutUint32(req, 12)
		}
		if *format == "adaptive" {
			packA, packB = fm.PackLeftAdaptive, fm.PackRightAdaptive
		}
		x, y := packA(a, m, k), packB(b, k, n)
		req = le.AppendUint32(req, uint32(x.Bytes()))
		req = x.AppendTo(req)
		req = y.AppendTo(req)
	default:
		return fmt.Errorf("unknown -format")
	}
	prep := time.Since(t)
	t = time.Now()
	var reply []byte
	if *stream || len(req) > 0x7ffff8 || m*k*n > 2000000000 || 16+4*m*n > 8<<20 {
		limit := 4*time.Second + time.Duration(m*k*n)*35*time.Nanosecond
		reply, e = bulkProduct(p, req, m*n, limit)
	} else {
		if e = store(p, 0, req); e != nil {
			return e
		}
		reply, e = retryProduct(p, words(17, 0, uint32(len(req)), 1, 0))
	}
	if e != nil {
		return e
	}
	elapsed := time.Since(t)
	if len(reply) != 16+4*m*n {
		return fmt.Errorf("unexpected result length")
	}
	if *validate {
		worst, err := verify(reply, a, b, m, k, n)
		if err != nil {
			return err
		}
		fmt.Printf("max normalized error %.4g\n", worst)
	}
	file, e := os.OpenFile(*resultFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = file.Write(reply[16:])
	closeErr := file.Close()
	if e != nil {
		return e
	}
	fmt.Printf("mode=%d input=%d bytes encoded=%d bytes prepare=%s Pi=%d us transfer+compute=%s\n", word(req, 0), 4*(len(a)+len(b)), len(req)-24, prep, word(reply, 0), elapsed)
	return closeErr
}
