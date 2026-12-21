// Command patchcost reads a row-major little-endian FP32 A. It evaluates
// lossless dictionary layouts for several group widths, without needing
// B, any output matrix, or a USB device.
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"flag"
	fm "fmatrix"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

func read(r io.Reader, size int) ([]float32, string, error) {
	digest := sha256.New()
	in := io.TeeReader(r, digest)
	a := make([]float32, size)
	buf := make([]byte, 64<<10)
	for i := 0; i < size; {
		b := buf[:4*min(size-i, len(buf)/4)]
		if _, err := io.ReadFull(in, b); err != nil {
			return nil, "", err
		}
		for ; len(b) > 0; b = b[4:] {
			u := binary.LittleEndian.Uint32(b)
			magnitude := u & 0x7fffffff
			if magnitude >= 0x7f800000 || magnitude != 0 && magnitude < 1<<23 {
				return nil, "", fmt.Errorf("not a finite normal or zero at %d", i)
			}
			a[i] = math.Float32frombits(u)
			i++
		}
	}
	if n, err := io.ReadFull(in, buf[:1]); n != 0 || err != io.EOF {
		return nil, "", fmt.Errorf("expected EOF after %d values", size)
	}
	return a, fmt.Sprintf("%x", digest.Sum(nil)), nil
}

func cost(a []float32, m, k, n, width int) ([]string, error) {
	d := fm.Patch(a, m, k, width)
	basis, refs, corr := d.ProductsPerColumn()
	mac := func(terms int) string { return strconv.FormatInt(int64(terms)*int64(n), 10) }
	left := ""
	if d.Groups() > 0 {
		// The prefix is independent of the values and width of B.
		buf, count, ok := d.AppendPiPatch16(nil, make([]float32, k), 1, true)
		if ok {
			book := int(binary.LittleEndian.Uint32(buf))
			changes := int(binary.LittleEndian.Uint32(buf[4:]))
			if changes != corr || count != 8+book+8*changes {
				return nil, fmt.Errorf("patch descriptor and wire counts differ")
			}
			left = strconv.Itoa(count)
		}
	}
	num := strconv.Itoa
	return []string{num(m), num(k), num(n), num(width), num(d.Groups()), num(d.Rows()),
		num(corr), num(4 * len(a)), left, mac(m * k), mac(basis), mac(refs), mac(corr),
		mac(basis + refs + corr)}, nil
}

func run() error {
	file := flag.String("a", "", "row-major little-endian FP32 left operand")
	m := flag.Int("m", 0, "rows of A")
	k := flag.Int("k", 0, "columns of A")
	n := flag.Int("n", 0, "number of columns of B")
	widths := flag.String("spans", "32,64,128", "comma-separated widths")
	flag.Parse()
	if flag.NArg() != 0 || min(*m, *k, *n) < 1 || max(*m, *k, *n) > 8192 || *file == "" {
		return fmt.Errorf("specify -a and -m, -k, -n in 1..8192")
	}
	f, err := os.Open(*file)
	if err != nil {
		return err
	}
	defer f.Close()
	rows, depth := *m, *k
	a, digest, err := read(f, rows*depth)
	if err != nil {
		return err
	}
	output := csv.NewWriter(os.Stdout)
	if err := output.Write(strings.Split("m,k,n,span,groups,representatives,corrections,raw_left_bytes,patch16_left_bytes,dense_products,basis_products,reference_products,correction_products,total_products,left_sha256", ",")); err != nil {
		return err
	}
	for _, part := range strings.Split(*widths, ",") {
		g, err := strconv.Atoi(part)
		if err != nil || g < 1 || g > 8192 {
			return fmt.Errorf("invalid span %q", part)
		}
		row, err := cost(a, *m, *k, *n, g)
		if err != nil {
			return err
		}
		if err = output.Write(append(row, digest)); err != nil {
			return err
		}
	}
	output.Flush()
	return output.Error()
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
