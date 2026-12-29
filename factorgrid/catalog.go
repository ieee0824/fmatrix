package factorgrid

import (
	"encoding/binary"
	"slices"
)

// For a fixed axis, all rows of each table are primitive and its
// cross ratios are the same in every context. Comparing one row is
// therefore sufficient. The row for output digit zero is particularly
// simple: it is the primitive version of a line of prefix GCDs.
type catalog struct {
	keys                  []uint64
	order, tmp, id, first []int
}

func newCatalog(n int) catalog { return catalogWithKeys(n, n) }

func catalogWithKeys(n, words int) catalog {
	return catalog{
		keys: make([]uint64, words), order: make([]int, n), tmp: make([]int, n),
		id: make([]int, n), first: make([]int, n),
	}
}

// Classify vectors with b entries at stride step. Record one
// representative per class and the class of every vector. All
// scratch is reused, including in the subset planner.
func (d *catalog) classify(v []uint64, b, step int) int {
	count := len(v) / b
	key := d.keys[:len(v)]
	same := true
	for i := range count {
		pos := i/step*(b*step) + i%step
		g := v[pos]
		for j := 1; j < b && g != 1; j++ {
			g = gcd(g, v[pos+j*step])
		}
		for j := range b {
			z := v[pos+j*step] / g
			key[i*b+j] = z
			if z != key[j] {
				same = false
			}
		}
	}
	return d.group(key, b, same)
}

// Group fixed-length unsigned keys exactly, without hashing.
func (d *catalog) group(key []uint64, b int, same bool) int {
	count := len(key) / b
	if same {
		clear(d.id[:count])
		d.first[0] = 0
		return 1
	}
	for i := range count {
		d.order[i] = i
	}
	src, dst := d.order[:count], d.tmp[:count]
	for j := range b {
		x := key[j]
		var mask uint64
		for i := range count {
			mask |= x ^ key[i*b+j]
		}
		for shift := 0; mask != 0; shift += 8 {
			z := byte(mask)
			mask >>= 8
			if z == 0 {
				continue
			}
			var off [256]int
			for i := range count {
				off[byte(key[i*b+j]>>shift)]++
			}
			next := 0
			for k, c := range off {
				off[k], next = next, next+c
			}
			for _, i := range src {
				c := byte(key[i*b+j] >> shift)
				dst[off[c]] = i
				off[c]++
			}
			src, dst = dst, src
		}
	}
	total := 0
	var prev []uint64
	for _, i := range src {
		cur := key[i*b : (i+1)*b]
		if !slices.Equal(prev, cur) {
			d.first[total] = i
			total++
			prev = cur
		}
		d.id[i] = total - 1
	}
	return total
}

// size is the payload only. mode=0 denotes the original dense
// sequence, -1 one shared table, and 1/2/4/8 the bytes per index.
func layoutCost(tile, count, unique int) (mode int, size uint64) {
	raw := uint64(tile) * uint64(count) * 8
	if count == 1 || unique == count {
		return 0, raw
	}
	if unique == 1 {
		return -1, 8 * uint64(tile)
	}
	mode = 1
	for uint64(unique-1)>>(8*mode) != 0 {
		mode *= 2
	}
	size = uint64(tile)*uint64(unique)*8 + uint64(count)*uint64(mode)
	if size >= raw {
		return 0, raw
	}
	return mode, size
}

type address struct {
	mode  int
	codes []byte
}

func (a address) index(i int) int {
	switch a.mode {
	case -1:
		return 0
	case 0:
		return i
	case 1:
		return int(a.codes[i])
	case 2:
		return int(binary.LittleEndian.Uint16(a.codes[2*i:]))
	case 4:
		return int(binary.LittleEndian.Uint32(a.codes[4*i:]))
	default:
		return int(binary.LittleEndian.Uint64(a.codes[8*i:]))
	}
}

func addressBook(mode int, ids []int) address {
	a := address{mode: mode}
	if mode <= 0 {
		return a
	}
	a.codes = make([]byte, len(ids)*mode)
	for i, k := range ids {
		for j := range mode {
			a.codes[i*mode+j] = byte(k >> (8 * j))
		}
	}
	return a
}
