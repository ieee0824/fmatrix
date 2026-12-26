//go:build !armprobe

// Columngroups checks the hidden-column cases in a stream of little-endian
// PMM1 problem frames. The planners receive only A and its dimensions.
package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"flag"
	"io"
	"log"
	"os"
	"slices"

	"fmatrix/internal/indexpanel"
)

type report struct {
	Rank, Classes, Largest, Balanced, Applied int
	Panels, Slots, GroupPanels, GroupSlots    int
	PlainB, GroupB, MinimumB                  int
	*indexpanel.Completion
}

func yes(t bool) int {
	if t {
		return 1
	}
	return 0
}

func bytes(p indexpanel.Product) int { return p.Bytes() + 4*p.WorkLen4() }

func read(r io.Reader, x any) {
	if err := binary.Read(r, binary.LittleEndian, x); err != nil {
		log.Fatal(err)
	}
}

func main() {
	color := flag.Bool("color", false, "complete unresolved classes by bounded coloring")
	positions := flag.Bool("positions", false, "check compact conversion from sorted positions in both row orders")
	spread := flag.Bool("spread", false, "sample across the full row range")
	heap := flag.Bool("heap", false, "also measure cumulative allocations for the forward conversion")
	flag.Parse()
	r := bufio.NewReader(os.Stdin)
	w := json.NewEncoder(os.Stdout)
	for {
		var h [8]uint32
		err := binary.Read(r, binary.LittleEndian, &h)
		if err == io.EOF {
			return
		}
		if err != nil {
			log.Fatal(err)
		}
		m, k := int(h[1]), int(h[2])
		if m < 1 || m > 1<<17 || k < 1 || k > 256 || h[3] != 4 || h[4]|h[5]|h[6]|h[7] != 0 {
			log.Fatal("invalid frame")
		}
		pad := func(n int) int { return (n + 31) &^ 31 }
		if int(h[0]) != 32+pad(m*k)+pad(4*k)+pad(16*m) {
			log.Fatal("wrong frame size")
		}
		a := make([]int8, pad(m*k))
		read(r, a)
		b := make([]int8, pad(4*k))
		want := make([]int32, pad(16*m)/4)
		if *positions {
			read(r, b)
			read(r, want)
			if err := w.Encode(inspect(a[:m*k], b[:4*k], want[:4*m], m, k, *heap, *spread)); err != nil {
				log.Fatal(err)
			}
			continue
		}
		var z indexpanel.Alternatives
		var extra *indexpanel.Completion
		if *color {
			extra = new(indexpanel.Completion)
			z, *extra, err = indexpanel.CompareColored(a[:m*k], m, k, indexpanel.DefaultBudget)
		} else {
			z, err = indexpanel.CompareColumns(a[:m*k], m, k)
		}
		if err != nil {
			log.Fatal(err)
		}
		stats := report{Rank: z.Rank, Classes: z.Classes, Largest: z.Largest, Balanced: yes(z.Balanced), Applied: yes(z.Changed),
			Panels: z.Plain4.Panels(), Slots: z.Plain4.Slots(), PlainB: bytes(z.Plain4), GroupB: bytes(z.Group4), MinimumB: bytes(z.Smaller)}
		stats.GroupPanels = (z.Group4.WorkLen4() - stats.Applied*k) / 16
		stats.Completion = extra
		stats.GroupSlots = (z.Group4.Bytes() - 2*stats.GroupPanels - stats.Applied*k) / (16 * ((m + 31) / 32))
		read(r, b)
		read(r, want)
		dst := make([]int32, m*4)
		for i, p := range []indexpanel.Product{z.Plain4, z.Plain8, z.Group4, z.Group8, z.Direct, z.Smaller} {
			for j := range dst {
				dst[j] = ^want[j]
			}
			if err := p.Mul4(dst, b[:4*k], make([]uint32, p.WorkLen4())); err != nil || !slices.Equal(dst, want[:4*m]) {
				log.Fatalf("wrong plan %d on %d by %d", i, m, k)
			}
		}
		if err := w.Encode(stats); err != nil {
			log.Fatal(err)
		}
	}
}
