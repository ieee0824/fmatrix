package main

// Four independent 64-bit accumulators are updated by the same five
// trits. A 256-entry table ensures byte indices need no bounds check.
// Only indices 0 through 242 occur for a complete group.
type quadVector [4]uint64
type quadTable [256]quadVector

type quadAux struct {
	n, k, words, steps int
	out                []quadVector
	input              []quadVector
	prepared           []quadTable
	scratch            quadTable
}

func newQuadAux(k, n, words int) *quadAux {
	if min(k, n, words) < 1 {
		panic("bad auxiliary shape")
	}
	blocks := (words + 3) / 4
	return &quadAux{n: n, k: k, words: words, steps: (k + 4) / 5,
		out: make([]quadVector, blocks*n), input: make([]quadVector, blocks*k)}
}

// A code is the offset of the balanced ternary index from the
// smallest value of the group. The last group need not be padded.
func quadCodes(src []int8, k, n int) []byte {
	dst := make([]byte, (k+4)/5*n)
	fillQuadCodes(dst, src, k, n)
	return dst
}

func fillQuadCodes(dst []byte, src []int8, k, n int) {
	for l := 0; l < k; l += 5 {
		for col := range n {
			v := 0
			for i := min(l+5, k) - 1; i >= l; i-- {
				v = 3*v + int(src[i*n+col]) + 1
			}
			dst[(l/5)*n+col] = byte(v)
		}
	}
}

func (t *quadTable) fill(x []quadVector) {
	// Add the highest trit at each step. The middle third already
	// contains the contribution of the zero trit.
	size := 1
	for range x {
		size *= 3
	}
	mid := size / 2
	t[mid] = quadVector{}
	radius := 0
	for _, v := range x {
		step := 2*radius + 1
		for j := mid - radius; j <= mid+radius; j++ {
			src := &t[j]
			l, r := &t[j-step], &t[j+step]
			for i := range v {
				l[i], r[i] = src[i]-v[i], src[i]+v[i]
			}
		}
		radius += step
	}
}

func (a *quadAux) set(w, l int, x uint64) { a.input[(w/4)*a.k+l][w%4] += x }

func (a *quadAux) build(block, step int, t *quadTable) {
	x := a.input[block*a.k:][:a.k]
	t.fill(x[step*5 : min(step*5+5, a.k)])
}

// Store all the left tables, or reconstruct one at a time inside Mul.
// Both variants use exactly the same codes and the same data layout.
func (a *quadAux) prepare() {
	a.prepared = make([]quadTable, (a.words+3)/4*a.steps)
	for i := range a.prepared {
		a.build(i/a.steps, i%a.steps, &a.prepared[i])
	}
}

func quadAccumulate(dst []quadVector, t *quadTable, codes []byte) {
	d := dst[:len(codes)]
	for i, c := range codes {
		v, s := &d[i], &t[c]
		v[0] += s[0]
		v[1] += s[1]
		v[2] += s[2]
		v[3] += s[3]
	}
}

func (a *quadAux) mul(codes []byte, usePrepared bool) {
	for block := 0; block < (a.words+3)/4; block++ {
		dst := a.out[block*a.n:][:a.n]
		clear(dst)
		for i := range a.steps {
			t := &a.scratch
			if usePrepared {
				t = &a.prepared[block*a.steps+i]
			} else {
				a.build(block, i, t)
			}
			quadAccumulate(dst, t, codes[i*a.n:][:a.n])
		}
	}
}

func (a *quadAux) get(w, col int) uint64 { return a.out[(w/4)*a.n+col][w%4] }

// Include partly occupied vectors and the short last table.
func (a *quadAux) charges() (copies, additions, lookups int64) {
	width := int64((a.words + 3) / 4 * 4)
	for i := range a.steps {
		n := min(a.k-5*i, 5)
		rows := 1
		for range n {
			rows *= 3
		}
		additions += width * int64(rows-1)
	}
	return int64(a.k) * width, additions, int64(a.steps) * int64(a.n) * width
}
