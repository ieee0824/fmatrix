// arborplan reads a stream of little-endian uint32 (rows, columns)
// followed by the raw binary matrix. Each response is four fixed-width
// recipes by default. With -sized, write a uint32 hint followed by
// just the centered recipe. No B or reference output enters this protocol.
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"os"

	"fmatrix/internal/arbor"
)

func run(r io.Reader, w io.Writer, sized bool) error {
	for {
		var shape [2]uint32
		if err := binary.Read(r, binary.LittleEndian, &shape); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		m, k := int(shape[0]), int(shape[1])
		if m < 1 || m > 65536 || k < 1 || k > arbor.MaxK {
			return fmt.Errorf("unsupported size %dx%d", m, k)
		}
		a := make([]int8, m*k)
		if e := binary.Read(r, binary.LittleEndian, a); e != nil {
			return e
		}
		if sized {
			rec, n, e := arbor.DesignSized(a, m, k)
			if e != nil {
				return e
			}
			if !rec.Valid(k, arbor.Center) || n < 0 || n > m*k/2 {
				return fmt.Errorf("invalid centered count %d", n)
			}
			if e = binary.Write(w, binary.LittleEndian, uint32(n)); e != nil {
				return e
			}
			if m, e := w.Write(rec[:]); e != nil {
				return e
			} else if m != len(rec) {
				return io.ErrShortWrite
			}
			continue
		}
		recipes, e := arbor.Design(a, m, k)
		if e != nil {
			return e
		}
		for i, rec := range recipes {
			if !rec.Valid(k, i) {
				return fmt.Errorf("invalid recipe %d", i)
			}
			if n, e := w.Write(rec[:]); e != nil {
				return e
			} else if n < len(rec) {
				return io.ErrShortWrite
			}
		}
	}
}
func main() {
	sized := flag.Bool("sized", false, "emit a term count and a centered recipe only")
	flag.Parse()
	if err := run(os.Stdin, os.Stdout, *sized); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
