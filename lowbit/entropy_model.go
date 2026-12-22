package lowbit

import (
	"container/heap"
	"math"
)

const (
	ansBits     = 12
	ansSlots    = 1 << ansBits
	ansMask     = ansSlots - 1
	ansBase     = 1 << 16
	ansMaxLanes = 16
)

type frequencies [256]uint32
type ansTable [ansSlots]uint32
type ansState [ansMaxLanes]uint32

// Adding the next slot to symbol i reduces the ideal bit cost by
// count[i]*log2(1+1/freq[i]). Each symbol offers decreasing gains.
// Only the maximum can change in this fixed-size heap.
type gain struct {
	id    int
	value float64
}

type gains []gain

func (a gains) Len() int { return len(a) }
func (a gains) Less(i, j int) bool {
	if a[i].value == a[j].value {
		return a[i].id < a[j].id
	}
	return a[i].value > a[j].value
}
func (a gains) Swap(i, j int) { a[i], a[j] = a[j], a[i] }
func (a *gains) Push(x any)   { *a = append(*a, x.(gain)) }
func (a *gains) Pop() any {
	n := len(*a) - 1
	x := (*a)[n]
	*a = (*a)[:n]
	return x
}

// slots is at least the (nonzero) number of observed symbols.
func normalize(count *frequencies, slots int) (freq frequencies) {
	q := make(gains, 0, len(count))
	for i, n := range count {
		if n != 0 {
			freq[i] = 1
			q = append(q, gain{i, float64(n) * math.Ln2})
		}
	}
	heap.Init(&q)
	for used := len(q); used < slots; used++ {
		i := q[0].id
		freq[i]++
		q[0].value = float64(count[i]) * math.Log1p(1/float64(freq[i]))
		heap.Fix(&q, 0)
	}
	return freq
}

type ansRange struct{ start, freq uint32 }
type ansEncoder [256]ansRange

func (table *ansTable) build(freq *frequencies) (enc ansEncoder) {
	var start uint32
	for i, n := range freq {
		if n == 0 {
			continue
		}
		enc[i] = ansRange{start, n}
		// The degenerate distribution n=4096 also fits in 12 bits as n-1.
		for j := uint32(0); j < n; j++ {
			table[start+j] = uint32(i)<<24 | (n-1)<<12 | j
		}
		start += n
	}
	return enc
}

// Symbols and emitted words are both reversed. Starting the decoder
// does not require any stream directory or per-strip state snapshots.
// With out==nil this pass only counts the words for an exact allocation.
func (enc *ansEncoder) encode(src []int8, out []uint16, state []uint32) int {
	for i := range state {
		state[i] = ansBase
	}
	count := 0
	for i := len(src) - 1; i >= 0; i-- {
		c := enc[uint8(src[i])]
		lane := i & (len(state) - 1)
		x := state[lane]
		// Compare before multiplying. The top threshold would be 2^32.
		if x>>(32-ansBits) >= c.freq {
			count++
			if out != nil {
				out[len(out)-count] = uint16(x)
			}
			x >>= 16
		}
		state[lane] = (x/c.freq)<<ansBits + x%c.freq + c.start
	}
	return count
}
