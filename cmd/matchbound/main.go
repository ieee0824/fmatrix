// Command matchbound certifies how often a set of 16 columns can fail
// to fit into the 27 overlapping dictionaries. No matching heuristic is
// used to decide whether a Hall obstruction exists.
package main

import (
	"bytes"
	"encoding/csv"
	"flag"
	"fmt"
	"math/big"
	"math/bits"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	columns = 128
	degree  = 16
	banks   = 3
	width   = 9
	slots   = banks * width
)

func choices(j int) uint32 {
	q, x := j/width, j%width
	a, h := q%width, q/width
	return 1<<x | 1<<(width+(x+a)%width) | 1<<(2*width+(x+2*a+h)%width)
}

type bucket struct {
	count [columns + 1]uint64
	core  [columns + 1][degree + 1]uint64
	max   int
	mask  uint32
}

type histogram [degree]bucket

type set struct{ lo, hi uint64 }

// An inclusion-minimal witness of positive deficiency has at least two
// incident columns at each of its slots: otherwise delete a column and
// its private slot. If only two trapped columns touch a slot, both are
// forced into any such witness. Return -1 if there is no possible witness.
func forced(mask uint32, trapped set, adjacent *[slots]set) int {
	var need set
	for ; mask != 0; mask &= mask - 1 {
		s := adjacent[bits.TrailingZeros32(mask)]
		lo, hi := trapped.lo&s.lo, trapped.hi&s.hi
		count := bits.OnesCount64(lo) + bits.OnesCount64(hi)
		if count < 2 {
			return -1
		}
		if count == 2 {
			need.lo |= lo
			need.hi |= hi
		}
	}
	return bits.OnesCount64(need.lo) + bits.OnesCount64(need.hi)
}

// Tabulate the columns admitted by each subset of each bank separately.
// Then the intersection of three 128-bit masks gives the trapped columns.
func enumerate(masks []uint32, w, limit int, rare *rareCases) histogram {
	n := 1 << w
	var adjacent [slots]set
	for j, mask := range masks {
		for ; mask != 0; mask &= mask - 1 {
			entry := &adjacent[bits.TrailingZeros32(mask)]
			if j < 64 {
				entry.lo |= 1 << j
			} else {
				entry.hi |= 1 << (j - 64)
			}
		}
	}
	var table [banks][1 << width]set
	var sizes [1 << width]int
	for b := 0; b < n; b++ {
		sizes[b] = bits.OnesCount(uint(b))
		for bank := 0; bank < banks; bank++ {
			entry := &table[bank][b]
			for j, mask := range masks {
				if int(mask>>(bank*w))&(n-1)&^b != 0 {
					continue
				}
				if j < 64 {
					entry.lo |= 1 << j
				} else {
					entry.hi |= 1 << (j - 64)
				}
			}
		}
	}
	var h histogram
	for x, first := range table[0][:n] {
		for y, second := range table[1][:n] {
			prefix := sizes[x] + sizes[y]
			if prefix > limit {
				continue
			}
			lo, hi := first.lo&second.lo, first.hi&second.hi
			for z, third := range table[2][:n] {
				b := prefix + sizes[z]
				if b > limit {
					continue
				}
				trapped := set{lo & third.lo, hi & third.hi}
				v := bits.OnesCount64(trapped.lo) + bits.OnesCount64(trapped.hi)
				entry := &h[b]
				entry.count[v]++
				mask := uint32(x | y<<w | z<<(2*w))
				if rare != nil && b >= 8 && b <= 11 && v > b {
					rare.collect(b, v, trapped)
				}
				if v > entry.max || entry.mask == 0 {
					entry.max = v
					entry.mask = mask
				}
				if v > b {
					f := forced(mask, trapped, &adjacent)
					if f >= 0 && f <= degree {
						entry.core[v][f]++
					}
				}
			}
		}
	}
	return h
}

func choose(n, k int) *big.Int {
	return new(big.Int).Binomial(int64(n), int64(k))
}

func mul(x, y *big.Int) *big.Int {
	return new(big.Int).Mul(x, y)
}

func number(n uint64) *big.Int {
	return new(big.Int).SetUint64(n)
}

// Count rows that trap at least b+gap columns in a fixed size-b subset.
func tail(n, b, gap, forced int) *big.Int {
	s := new(big.Int)
	for t := b + gap; t <= degree && t <= n; t++ {
		s.Add(s, mul(choose(n-forced, t-forced), choose(columns-n, degree-t)))
	}
	return s
}

// Number of size-t column sets with exactly b distinct neighbors, by
// inversion on subsets of slots. A support with j neighbors is counted
// C(slots-j,b-j) times among its size-b supersets.
func exactNeighbors(h *histogram, numSlots, b, t int) *big.Int {
	s := new(big.Int)
	for j := 0; j <= b; j++ {
		a := new(big.Int)
		for n, f := range h[j].count {
			if f > 0 && n >= t {
				a.Add(a, mul(number(f), choose(n, t)))
			}
		}
		term := mul(a, choose(numSlots-j, b-j))
		if (b-j)%2 == 0 {
			s.Add(s, term)
		} else {
			s.Sub(s, term)
		}
	}
	if s.Sign() < 0 {
		panic("negative neighbor count")
	}
	return s
}

func probability(n *big.Int) string {
	r := new(big.Rat).SetFrac(n, choose(columns, degree))
	v, _ := r.Float64()
	return fmt.Sprintf("%.10g", v)
}

type records [][]string

func (rows *records) add(values ...any) {
	fields := make([]string, len(values))
	for i, v := range values {
		fields[i] = fmt.Sprint(v)
	}
	*rows = append(*rows, fields)
}

func (rows records) save(dir, name string, check bool) {
	if dir == "" {
		return
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.WriteAll(rows); err != nil {
		panic(err)
	}
	path := filepath.Join(dir, name)
	if check {
		old, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(old, buf.Bytes()) {
			panic("cannot reproduce " + path)
		}
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		panic(err)
	}
}

func members(mask uint32, take int) string {
	var s []string
	for j := 0; j < columns && len(s) < take; j++ {
		if choices(j)&^mask == 0 {
			s = append(s, strconv.Itoa(j))
		}
	}
	return strings.Join(s, " ")
}

func main() {
	dir := flag.String("out", "", "directory for the reproducible CSV tables")
	check := flag.Bool("check", false, "compare tables to existing files instead of writing")
	flag.Parse()
	if *check && *dir == "" {
		panic("-check requires -out")
	}
	masks := make([]uint32, columns)
	for j := range masks {
		masks[j] = choices(j)
	}
	rare := rareCases{worst: make(map[set]bool)}
	h := enumerate(masks, width, degree-1, &rare)
	var counts, coreCounts, summary, bounds records
	counts.add("slots", "trapped_columns", "subsets")
	coreCounts.add("slots", "trapped_columns", "forced_columns", "subsets")
	summary.add("slots", "subsets", "max_trapped", "max_excess", "slot_mask_hex", "first_trapped_columns")
	bounds.add("gap", "slots", "hypergeometric_rows", "exact_neighbor_sets", "witness_rows", "forced_rows")
	var scans uint64
	var maxGap int
	for b, entry := range h {
		var total uint64
		for n, f := range entry.count {
			if f != 0 {
				counts.add(b, n, f)
				total += f
				for forced, freq := range entry.core[n] {
					if freq != 0 {
						coreCounts.add(b, n, forced, freq)
					}
				}
			}
		}
		if total != choose(slots, b).Uint64() {
			panic("subset count")
		}
		scans += total
		gap := max(0, min(degree, entry.max)-b)
		maxGap = max(maxGap, gap)
		summary.add(b, total, entry.max, gap, fmt.Sprintf("%07x", entry.mask), members(entry.mask, degree))
		fmt.Printf("b=%2d Nmax=%2d excess=%d mask=%07x [%s]\n", b, entry.max, gap, entry.mask, members(entry.mask, degree))
	}
	fmt.Printf("slot_subsets=%d row_sets=%s\n", scans, choose(columns, degree))
	if maxGap != 5 || h[9].max >= 14 || h[7].max > 7 {
		panic("revisit the restricted ranges in rareCases")
	}
	rare.report()
	for gap := 1; gap <= maxGap; gap++ {
		hyper, witness, core := new(big.Int), new(big.Int), new(big.Int)
		for b := 0; b+gap <= degree; b++ {
			hits, forced := new(big.Int), new(big.Int)
			for n, f := range h[b].count {
				if f > 0 && n >= b+gap {
					hits.Add(hits, mul(number(f), tail(n, b, gap, 0)))
					for g, freq := range h[b].core[n][:b+gap+1] {
						if freq > 0 {
							forced.Add(forced, mul(number(freq), tail(n, b, gap, g)))
						}
					}
				}
			}
			t := b + gap
			sets := exactNeighbors(&h, slots, b, t)
			rows := mul(sets, choose(columns-t, degree-t))
			hyper.Add(hyper, hits)
			witness.Add(witness, rows)
			core.Add(core, forced)
			bounds.add(gap, b, hits, sets, rows, forced)
		}
		fmt.Printf("gap>=%d hyper=%s (%s) witness=%s (%s) forced=%s (%s)\n", gap, hyper, probability(hyper), witness, probability(witness), core, probability(core))
	}
	counts.save(*dir, "histogram.csv", *check)
	coreCounts.save(*dir, "forced.csv", *check)
	summary.save(*dir, "extrema.csv", *check)
	bounds.save(*dir, "bounds.csv", *check)
}
