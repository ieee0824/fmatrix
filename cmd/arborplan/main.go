// arborplan reads a stream of little-endian uint32 (rows, columns)
// followed by the raw binary matrix. Each response is four fixed-width
// recipes. There is no B or reference output in the protocol.
package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"

	"fmatrix/internal/arbor"
)

func run(r io.Reader, w io.Writer) error {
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
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
