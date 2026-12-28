// arborplan reads a stream of little-endian uint32 (rows, columns)
// followed by the raw binary matrix. Each response is four fixed-width
// recipes by default. With -sized, write a uint32 hint followed by
// just the centered recipe. With -extend, write two uint32 counts,
// a uint16 number of extra pairs, the centered recipe and those pairs.
// With -reclaim and width 128, append a uint32 remaining-term count,
// a uint16 number of overwrites and that many 1-based (x,y,z) triples
// to the -extend response. No B or reference output enters this protocol.
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"os"

	"fmatrix/internal/arbor"
)

func writeBytes(w io.Writer, p []byte) error {
	n, e := w.Write(p)
	if e != nil {
		return e
	}
	if n != len(p) {
		return io.ErrShortWrite
	}
	return nil
}

func run(r io.Reader, w io.Writer, sized, extended, reclaim bool) error {
	if sized && (extended || reclaim) || extended && reclaim {
		return fmt.Errorf("-sized, -extend and -reclaim are exclusive")
	}
	extended = extended || reclaim
	for {
		var shape [2]uint32
		if err := binary.Read(r, binary.LittleEndian, &shape); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		m, k := int(shape[0]), int(shape[1])
		if m < 1 || m > 65536 || k < 1 || k > arbor.MaxK || reclaim && k != arbor.MaxK {
			return fmt.Errorf("unsupported size %dx%d", m, k)
		}
		a := make([]int8, m*k)
		if e := binary.Read(r, binary.LittleEndian, a); e != nil {
			return e
		}
		if sized || extended {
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
			var pairs []byte
			if extended {
				var after int
				pairs, after, e = arbor.ExtendSized(a, m, k, &rec, n)
				if e != nil {
					return e
				}
				if len(pairs) > 512 || len(pairs)%2 != 0 || after < 0 || after > n {
					return fmt.Errorf("extension limits")
				}
				if e = binary.Write(w, binary.LittleEndian, uint32(after)); e != nil {
					return e
				}
				if e = binary.Write(w, binary.LittleEndian, uint16(len(pairs)/2)); e != nil {
					return e
				}
			}
			if e = writeBytes(w, rec[:]); e != nil {
				return e
			}
			if len(pairs) > 0 {
				if e = writeBytes(w, pairs); e != nil {
					return e
				}
			}
			if reclaim {
				program, before, after, ok := arbor.ReclaimPrefix(a, m, &rec, pairs)
				if !ok || before != n || after > n || len(program) > 254*3 || len(program)%3 != 0 || len(program) > 0 && rec.Count() != 127 {
					return fmt.Errorf("invalid overwrite plan")
				}
				var head [6]byte
				binary.LittleEndian.PutUint32(head[:], uint32(after))
				binary.LittleEndian.PutUint16(head[4:], uint16(len(program)/3))
				if e = writeBytes(w, head[:]); e != nil {
					return e
				}
				if len(program) > 0 {
					if e = writeBytes(w, program); e != nil {
						return e
					}
				}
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
			if e = writeBytes(w, rec[:]); e != nil {
				return e
			}
		}
	}
}
func main() {
	sized := flag.Bool("sized", false, "emit a term count and a centered recipe only")
	extend := flag.Bool("extend", false, "add a second count and up to 256 pairs of old IDs")
	reclaim := flag.Bool("reclaim", false, "include the safe overwrite prefix for a 128-column operand")
	flag.Parse()
	if err := run(os.Stdin, os.Stdout, *sized, *extend, *reclaim); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
