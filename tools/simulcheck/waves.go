package main

// All variants retain the same compressed bytes and count the
// support of each row on demand. This needs no array of row sums.
type wavesPlan struct {
	roomPlan
	board waveBoard
}

func (r *rowData) wavesPlan() *wavesPlan {
	if r.k < 1 || r.k > 3072 || r.m <= 0 || r.m > 1<<15 || r.n < 5 || r.n > 1<<15 || r.n%5 != 0 {
		panic("wave shape")
	}
	h := r.n / 5
	v := waveBoard{r.m, 2 * h, r.m * r.n}
	if v.depth() == 0 {
		panic("wave capacity")
	}
	p := &wavesPlan{board: v, roomPlan: roomPlan{
		roomLayout: roomLayout{r.m, r.k, r.n, 2 * h},
		rule:       &ladderPlan{v: ladderChoice(r.k, 2, false), h: h, good: make([]int32, h)},
		left:       storePlain(r.a), rescue: roomRepairTable(r.k),
	}}
	p.prepareRoomTables()
	for j, b := range r.b {
		p.right[j] = fifthCodes(b, r.k, r.n)
	}
	return p
}

func waveWeight(src []byte, at, n int) int {
	sum := 0
	for n > 0 && at%5 != 0 {
		if tritTable[src[at/5]][at%5] != 0 {
			sum++
		}
		n--
		at++
	}
	for _, code := range src[at/5:][:n/5] {
		sum += powersWeight[code]
	}
	at += 5 * (n / 5)
	for j := 0; j < n%5; j++ {
		if tritTable[src[at/5]][j] != 0 {
			sum++
		}
	}
	return sum
}

// The m by k logical layout stays in its original order. Each
// interval reads every trit of its two submatrices exactly once.
func (p *wavesPlan) panels(a, b []float32, j, at, d int) {
	if d == p.k {
		readPlain(a, p.left)
	} else {
		for i := range p.m {
			readRoomPanel(a[i*d:][:d], p.left, i*p.k+at)
		}
	}
	h := p.n / 5
	for row := range d {
		x, y := b[row*p.l:][:h], b[row*p.l+h:][:h]
		for col, c := range p.right[j][(at+row)*h:][:h] {
			z := p.values[c]
			x[col], y[col] = z[0], z[1]
		}
	}
}

// Protocol for timing controls. Resident keeps the full right panel,
// and only moves it outside if not even one final left row fits.
type wavesMode int

const (
	wavesBalanced wavesMode = iota
	wavesAligned
	wavesSmall
	wavesOutside
	wavesSingle
	wavesResident
)

func (p *wavesPlan) capacity(mode wavesMode) (int, bool) {
	d := p.board.depth()
	switch mode {
	case wavesSmall:
		return min(256, d), true
	case wavesAligned:
		if d >= 5 {
			d = d / 5 * 5
		}
		return d, false
	case wavesSingle:
		return p.k, false
	case wavesResident:
		panic("resident uses row panels")
	}
	return d, true
}

func (p *wavesPlan) extra(mode wavesMode) int {
	switch mode {
	case wavesOutside, wavesSingle:
		cap, balanced := p.capacity(mode)
		return waveChunk(p.k, cap, balanced) * (p.m + p.l)
	case wavesResident:
		if !p.fits() {
			if p.m*(p.n-p.l) < p.k {
				return p.k * (p.l + 1)
			}
			return p.k * p.l
		}
	}
	return 0
}

// Every resident step writes raw rows from the bottom. After the
// full right transform is moved out the same rule has k*l more space.
func (p *wavesPlan) residentRows(rem int) int {
	spare := p.m * (p.n - p.l)
	if spare < p.k {
		return 1
	}
	if p.fits() {
		spare -= p.k * p.l
	}
	return min(rem, (spare+rem*p.l)/(p.k+p.l))
}

type wavesStats struct {
	roomStats
	support int
}
