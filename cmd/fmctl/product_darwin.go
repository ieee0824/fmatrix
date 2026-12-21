package main

import (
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
	format     = flag.String("format", "auto", "auto, memory, dense, stripe, dict, fused, combined, patch, compact, wide, adaptive, packed, dsp, scaled8, dsp-slab or scaled8-slab")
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
	x := problem{a, b, m, k, n, *span}
	req, choice, ok := x.choose(*format)
	if !ok {
		return fmt.Errorf("unknown format, invalid span or unsuitable input for %q; try -format auto or -format dense", *format)
	}
	prep := time.Since(t)
	// STATUS was defined before app versions were added. Check a tiny
	// product only for the new format, before transmitting either matrix.
	if choice == "scaled8" || choice == "scaled8-slab" || choice == "dsp-slab" {
		v, err := call(p, 2, words(0, 1, 1, 1, 1, 0, 0x3f800000, 0x3f800000))
		if err != nil {
			return err
		}
		if len(v) != 20 || word(v, 4) != 0x3f800000 {
			return fmt.Errorf("invalid app probe")
		}
		if choice != "scaled8" && word(v, 3) < 16 {
			return fmt.Errorf("%s requires application v16 or later", choice)
		}
		if word(v, 3) < 15 {
			if *format == "scaled8" {
				return fmt.Errorf("scaled8 requires application v15 or later")
			}
			t = time.Now()
			req, choice, ok = x.chooseFor(*format, false)
			if !ok {
				return fmt.Errorf("cannot select compatible format")
			}
			prep += time.Since(t)
		}
	}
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
	fmt.Printf("format=%s mode=%d input=%d bytes encoded=%d bytes prepare=%s Pi=%d us transfer+compute=%s\n", choice, word(req, 0), 4*(len(a)+len(b)), len(req)-24, prep, word(reply, 0), elapsed)
	return closeErr
}
