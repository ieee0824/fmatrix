package lowbit

import "errors"

// ErrWorkspace indicates that even one complete strip of eight rows
// cannot be decoded into the supplied temporary slice.
var ErrWorkspace = errors.New("lowbit: insufficient strip workspace")

// EntropyLeft applies lossless rANS coding to packed bytes. It retains
// neither the original matrix nor its fixed-width representation.
// The table and starting states are read-only, so concurrent products
// are allowed with separate workspaces and outputs.
type EntropyLeft struct {
	m, k, width, pitch int
	sum                []int32
	table              ansTable
	state              []uint32
	words              []uint16
}

// Compress learns one static distribution on the actual packed stream,
// including any padding. A high-entropy or short input can grow. Compare
// Bytes with the original and allow an extra WorkBytes for each caller.
func (l *Left) Compress() (*EntropyLeft, error) {
	return l.compress(4)
}

func (l *Left) compress(lanes int) (*EntropyLeft, error) {
	if l.m == 0 {
		return nil, ErrShape
	}
	var count frequencies
	for _, v := range l.data {
		count[uint8(v)]++
	}
	freq := normalize(&count, ansSlots)
	e := &EntropyLeft{m: l.m, k: l.k, width: l.width, pitch: l.pitch, sum: make([]int32, l.m)}
	copy(e.sum, l.sum)
	enc := e.table.build(&freq)
	e.state = make([]uint32, lanes)
	n := enc.encode(l.data, nil, e.state)
	e.words = make([]uint16, n+1)
	enc.encode(l.data, e.words[:n], e.state)
	return e, nil
}

// Dims returns the row count, column count and original digit width.
func (e *EntropyLeft) Dims() (int, int, int) { return e.m, e.k, e.width }

// Bytes includes the full inverse table, lane states, streamed words,
// a guard word and the row sums. As for Left, headers are excluded.
func (e *EntropyLeft) Bytes() int64 {
	return 4*int64(ansSlots+len(e.state)) + 2*int64(len(e.words)) + 4*int64(len(e.sum))
}

// WorkBytes returns the minimum scratch space in bytes for Mul or MulVec.
func (e *EntropyLeft) WorkBytes() int { return e.pitch * e.width }

// Mul computes the exact product in row-major order. The decoder
// fills as many whole strips as fit, calls the packed kernel, then
// reuses the same work slice. An error leaves c unchanged.
func (e *EntropyLeft) Mul(c []int32, b *Right, work []int8) error {
	return e.multiply(c, b, work, false)
}

func (e *EntropyLeft) multiply(c []int32, b *Right, work []int8, scalar bool) error {
	l := Left{m: e.m, k: e.k, width: e.width, pitch: e.pitch}
	if err := l.validate(c, b); err != nil {
		return err
	}
	stride := e.WorkBytes()
	strips := min((e.m+7)/8, len(work)/stride)
	if strips == 0 {
		return ErrWorkspace
	}
	d := e.cursor()
	for i := 0; i < e.m; i += l.m {
		l.m = min(e.m-i, strips*8)
		l.sum = e.sum[i : i+l.m]
		l.data = work[:((l.m+7)/8)*stride]
		if scalar {
			d.decodeGo(l.data, &e.table)
		} else {
			d.decode(l.data, &e.table)
		}
		if err := l.Mul(c[i*b.n:(i+l.m)*b.n], b); err != nil {
			return err
		}
	}
	return nil
}

// MulVec accepts a new signed byte vector without padding or a stored
// sum. The work slice must not overlap x. No memory is allocated.
func (e *EntropyLeft) MulVec(c []int32, x, work []int8) error {
	if e.m == 0 || len(x) != e.k || len(c) != e.m {
		return ErrShape
	}
	var sum [1]int32
	if e.width != 8 {
		sum[0] = vectorSum(x)
	}
	b := Right{k: e.k, n: 1, width: 8, pitch: e.k, data: x, sum: sum[:]}
	return e.Mul(c, &b, work)
}
