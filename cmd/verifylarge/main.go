// Command verifylarge independently multiplies the input of each recorded
// on-board sweep. Only the resulting checksum, not a copy of C, came over USB.
package main

import (
	"encoding/csv"
	input "fmatrix/internal/fixture"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
)

type fixture struct {
	n, vocab, width int
	seed            uint32
}

// The largest absolute accumulator is 4096*128*8, below 2^23.
// All half-integer outputs are therefore exactly representable by FP32.
// A row of C is enough. O(n^3) scalar integer operations, no low-rank shortcut.
func (f fixture) checksum() uint32 {
	a, b := input.Blocks(f.n, f.n, f.n, f.vocab, f.width, f.seed)
	n := f.n
	row := make([]int32, n)
	var sum uint32
	for i := range n {
		clear(row)
		for l, v := range a[i*n : (i+1)*n] {
			for j, w := range b[l*n : (l+1)*n] {
				row[j] += int32(v) * int32(w)
			}
		}
		for _, v := range row {
			sum = sum*16777619 ^ math.Float32bits(float32(v)*.5)
		}
	}
	return sum
}

type record struct {
	expected uint32
	samples  int
}

func collect(data map[fixture]record, r io.Reader) error {
	c := csv.NewReader(r)
	title, err := c.Read()
	if err != nil || (len(title) != 15 && (len(title) != 23 || title[22] != "pmu_segments")) || !slices.Equal(title[1:5], []string{"n", "vocab", "span", "seed"}) || title[13] != "checksum" {
		return fmt.Errorf("expected a large-mode CSV header")
	}
	for line := 2; ; line++ {
		row, err := c.Read()
		if err == io.EOF {
			if line == 2 {
				return fmt.Errorf("empty CSV")
			}
			return nil
		}
		if err != nil {
			return err
		}
		var q [4]uint64
		for i := range q {
			q[i], err = strconv.ParseUint(row[1+i], 10, 32)
			if err != nil {
				return fmt.Errorf("line %d: %w", line, err)
			}
		}
		f := fixture{int(q[0]), int(q[1]), int(q[2]), uint32(q[3])}
		if f.n < 4 || f.n > 4096 || f.vocab < 1 || f.vocab > 16 || f.vocab&(f.vocab-1) != 0 || f.width < 1 || f.width > 128 || f.seed == 0 {
			return fmt.Errorf("line %d: invalid dimensions or seed", line)
		}
		h, err := strconv.ParseUint(row[13], 16, 32)
		if err != nil {
			return fmt.Errorf("line %d: %w", line, err)
		}
		previous := data[f]
		if previous.samples > 0 && previous.expected != uint32(h) {
			return fmt.Errorf("line %d: device runs disagree for %+v", line, f)
		}
		data[f] = record{uint32(h), previous.samples + 1}
	}
}
func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("pass one or more large-mode CSV files")
	}
	data := map[fixture]record{}
	for _, name := range args {
		input, err := os.Open(name)
		if err != nil {
			return err
		}
		err = collect(data, input)
		input.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	var keys []fixture
	for f := range data {
		keys = append(keys, f)
	}
	slices.SortFunc(keys, func(a, b fixture) int {
		if a.n != b.n {
			return a.n - b.n
		}
		if a.vocab != b.vocab {
			return a.vocab - b.vocab
		}
		if a.width != b.width {
			return a.width - b.width
		}
		return int(a.seed) - int(b.seed)
	})
	fmt.Println("n,vocab,span,seed,device_samples,device_checksum,host_integer_checksum")
	for _, f := range keys {
		r := data[f]
		h := f.checksum()
		if h != r.expected {
			return fmt.Errorf("checksum mismatch for %+v: host %08x device %08x", f, h, r.expected)
		}
		fmt.Printf("%d,%d,%d,%d,%d,%08x,%08x\n", f.n, f.vocab, f.width, f.seed, r.samples, r.expected, h)
	}
	return nil
}
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
