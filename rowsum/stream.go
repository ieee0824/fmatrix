package rowsum

import (
	"math"
	"unsafe"
)

// Stream stores one variable-arity sum for each reusable value and each
// output. It has the same arithmetic as Matrix but writes no single-use
// sums to temporary storage. A common arity needs no per-sum header.
type Stream struct {
	data       Matrix
	defs, rows int
	refs       int
}

// Shared reports the number of intermediate values with two or more
// direct uses. A reference from an output counts as one use.
func (s *Stream) Shared() int { return s.data.body }

// References is the number of input IDs across all recorded sums.
// Headers, column indices and coefficients are not IDs in this count.
func (s *Stream) References() int { return s.refs }

// PayloadBytes counts the actual program and input maps.
func (s *Stream) PayloadBytes() uint64 { return s.data.PayloadBytes() }

// RetainedBytes also counts slice capacities and the Stream descriptor,
// excluding allocator rounding, the workspace, inputs and result.
func (s *Stream) RetainedBytes() uint64 {
	return s.data.RetainedBytes() + uint64(unsafe.Sizeof(*s)-unsafe.Sizeof(s.data))
}

// WorkLen is in int64s. WorkLen(1) is sufficient for any RHS width.
func (s *Stream) WorkLen(n int) int {
	if s == nil {
		return -1
	}
	return s.data.WorkLen(n)
}

// CompileStream accepts the same left factors and planner options as
// Compile. It discards the binary planning graph after inlining all
// single-use gates. The stored program never refers to the input slice.
func CompileStream[T Integer](a []T, m, k int, opt Options) (*Stream, Stats, error) {
	p, stats, c, err := prepareGraph(a, m, k, opt)
	if err != nil {
		return nil, Stats{}, err
	}
	s := &Stream{data: *p}
	if stats.Nonzeros == 0 {
		return s, stats, nil
	}
	if err := s.pack(c, stats.ActiveRows); err != nil {
		return nil, Stats{}, err
	}
	return s, stats, nil
}

// Positive for a fixed arity, -1 for a length-prefixed stream. The
// caller knows whether the sequence is empty.
func arity(current, n int) int {
	if (current == 0 || current == n) && n > 0 {
		return n
	}
	return -1
}

func (s *Stream) pack(c circuit, active int) error {
	p := &s.data
	p.inputs = c.inputs
	// Count direct uses only. An unshared node below a shared root
	// expands once, even when it occurs in many different output trees.
	n := 1 + c.inputs + len(c.sums)
	uses := make([]int, n)
	for _, e := range c.sums {
		uses[e.a]++
		uses[e.b]++
	}
	for _, x := range c.out {
		uses[x]++
	}
	size := make([]int, n)
	for i := 1; i <= c.inputs; i++ {
		size[i] = 1
	}
	for j, e := range c.sums {
		x := 1 + c.inputs + j
		size[x] = size[e.a] + size[e.b]
		if uses[x] > 1 {
			p.body++
			s.defs = arity(s.defs, size[x])
			size[x] = 1
		}
	}
	for _, x := range c.out {
		s.rows = arity(s.rows, size[x])
	}
	// Every sum contributes arity-1 additions, including a copy with
	// zero additions. Empty rows contribute no references or additions.
	s.refs = len(c.sums) + p.body + active
	words := uint64(s.refs)
	if s.defs < 0 {
		words += uint64(p.body)
	}
	if s.rows < 0 {
		words += uint64(p.rows)
	}
	w := width(p.inputs + p.body)
	if words > uint64(math.MaxInt)/uint64(w) {
		return ErrShape
	}
	switch w {
	case 1:
		p.code8 = streamCode[uint8](s, c, uses, size, int(words))
	case 2:
		p.code16 = streamCode[uint16](s, c, uses, size, int(words))
	case 4:
		p.code32 = streamCode[uint32](s, c, uses, size, int(words))
	}
	return nil
}

// Expand operands by walking the unshared part once. Its binary tree
// may be as deep as the number of columns; avoid recursion or repeated
// concatenation of partial lists.
func streamCode[T word](s *Stream, c circuit, uses, size []int, words int) []T {
	code := make([]T, 0, words)
	ref := make([]T, len(uses))
	for x := 1; x <= c.inputs; x++ {
		ref[x] = T(x)
	}
	var stack []id
	emit := func(x id) {
		if x == 0 {
			return
		}
		stack = append(stack, x)
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if ref[v] != 0 {
				code = append(code, ref[v])
				continue
			}
			e := c.sums[int(v)-1-c.inputs]
			stack = append(stack, e.b, e.a)
		}
	}
	next := c.inputs
	for i, e := range c.sums {
		x := 1 + c.inputs + i
		if uses[x] < 2 {
			continue
		}
		if s.defs < 0 {
			code = append(code, T(size[e.a]+size[e.b]))
		}
		emit(e.a)
		emit(e.b)
		next++
		ref[x] = T(next)
	}
	for _, x := range c.out {
		if s.rows < 0 {
			code = append(code, T(size[x]))
		}
		emit(x)
	}
	if len(code) != words {
		panic("rowsum: inconsistent stream length")
	}
	return code
}
