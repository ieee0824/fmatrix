package depthplan

import (
	"math"
	"testing"
)

func checkPlan(t *testing.T, s Shape, p []Band) {
	t.Helper()
	rows := 0
	for _, b := range p {
		rows += b.Rows
		if b.Rows <= 0 || b.Calls <= 0 || b.Calls > s.Inner || b.Depth != 1+(s.Inner-1)/b.Calls ||
			int64(rows)*int64(s.Cols)+int64(b.Depth)*(int64(b.Rows)+int64(s.Cols)) > s.Words {
			t.Fatal("capacity", s, p, b, rows)
		}
	}
	if rows != s.Rows {
		t.Fatal("missing rows", s, p)
	}
}

func TestGridAgainstCuts(t *testing.T) {
	for blocks := 1; blocks <= 8; blocks++ {
		for _, rows := range []int{1, 3, 8} {
			for _, terms := range []int{2, 5, 16} {
				for _, cols := range []int{3, 17} {
					for _, extra := range []int{0, 17, 79, 600} {
						m, k := rows*blocks, 13*terms
						s := Shape{m, cols, k, int64(m*cols + (rows+cols)*terms + extra)}
						best, few := math.MaxInt, 0
						for mask := range 1 << (blocks - 1) {
							n, prev, bands := 0, 0, 0
							for i := 1; i <= blocks; i++ {
								if i != blocks && mask&(1<<(i-1)) == 0 {
									continue
								}
								d := int((s.Words-int64(i*rows*cols))/int64((i-prev)*rows+cols)) / terms * terms
								if d == 0 {
									n = math.MaxInt
									break
								}
								n += 1 + (k-1)/d
								prev, bands = i, bands+1
							}
							if n < best || n == best && bands < few {
								best, few = n, bands
							}
						}
						first := s.ShortestOn(rows, terms)
						p := s.FewestOn(best, rows, terms)
						if Calls(first) != best || len(p) != few || Calls(p) != best || s.FewestOn(best-1, rows, terms) != nil {
							t.Fatal(s, best, few, first, p)
						}
						for _, a := range [][]Band{first, p} {
							done := 0
							for _, b := range a {
								done += b.Rows
								if b.Rows%rows != 0 || b.Depth%terms != 0 || b.Calls*b.Depth < k ||
									int64(done*cols+(b.Rows+cols)*b.Depth) > s.Words {
									t.Fatal(s, b)
								}
							}
							if done != m {
								t.Fatal(s, a)
							}
						}
					}
				}
			}
		}
	}
	s := Shape{8192, 64, 3072, 1310720}
	for _, x := range [][3]int{{8, 27, 5}, {16, 27, 5}, {32, 27, 6}, {64, 28, 3}, {128, 28, 3}} {
		u := x[0]
		n := Calls(s.ShortestOn(u, u))
		p := s.FewestOn(n, u, u)
		if n != x[1] || len(p) != x[2] {
			t.Fatal(x, n, p)
		}
	}
	if s.ShortestOn(3, 4) != nil || s.FewestOn(42, 2, 7) != nil || s.ShortestOn(0, 3) != nil {
		t.Fatal("partial units")
	}
}

// Every cut set of the row axis. No inverse reach formula is used.
func cutSet(s Shape, mask int) (n, bands int) {
	before := 0
	for i := 1; i <= s.Rows; i++ {
		if i < s.Rows && mask&(1<<(i-1)) == 0 {
			continue
		}
		d := (s.Words - int64(s.Cols*i)) / int64(i-before+s.Cols)
		if d < 1 {
			return math.MaxInt, 0
		}
		n += 1 + int(int64(s.Inner-1)/d)
		bands++
		before = i
	}
	return
}

func TestFullWidthAgainstCuts(t *testing.T) {
	for m := 1; m <= 8; m++ {
		for l := 1; l <= 6; l++ {
			for f := m*l + l; f <= 3*m*l+2; f++ {
				for _, k := range []int{1, 2, 5, 7, 12, 23} {
					s := Shape{m, l, k, int64(f)}
					best := math.MaxInt
					for mask := range 1 << (m - 1) {
						n, _ := cutSet(s, mask)
						best = min(best, n)
					}
					plan := s.Shortest()
					if best == math.MaxInt {
						if plan != nil || s.FewestBands(1) != nil {
							t.Fatal("infeasible", s)
						}
						continue
					}
					checkPlan(t, s, plan)
					if Calls(plan) != best {
						t.Fatal("wrong first reach", s, plan, best)
					}
					for _, limit := range []int{best - 1, best, best + 1, best + 4} {
						few := m + 1
						for mask := range 1 << (m - 1) {
							n, b := cutSet(s, mask)
							if n <= limit {
								few = min(few, b)
							}
						}
						got := s.FewestBands(limit)
						if few > m {
							if got != nil {
								t.Fatal("unreachable", s, limit, got)
							}
							continue
						}
						checkPlan(t, s, got)
						if len(got) != few || Calls(got) > limit {
							t.Fatal("band limit", s, limit, few, got)
						}
					}
				}
			}
		}
	}
}

// Use all ordered sequences of areas able to cover a fixed depth, even
// those which cannot tile the actual rectangle. The minimum is at most
// that of every real schedule. This is stronger than testing stripes.
func relaxedAreas(m, l, f int) float64 {
	cost := make([]float64, m*l+1)
	for i := 1; i <= m*l; i++ {
		cost[i] = math.Inf(1)
		for a := 1; a <= m; a++ {
			for b := 1; b <= l && a*b <= i; b++ {
				v := cost[i-a*b] + float64(a+b)/float64(f-i)
				cost[i] = min(cost[i], v)
			}
		}
	}
	return cost[m*l]
}

func TestPotentialAgainstEveryAreaSequence(t *testing.T) {
	for m := 1; m <= 18; m++ {
		for l := 1; l <= min(9, m); l++ {
			for _, f := range []int{2 * m * l, 2*m*l + 1, 5 * m * l / 2, 3 * m * l, 7 * m * l} {
				s := Shape{m, l, 1, int64(f)}
				b := s.Bound()
				if b == nil {
					if s.possible() {
						t.Fatal(s)
					}
					continue
				}
				got, _ := b.Float64()
				if best := relaxedAreas(m, l, f); got > best+1e-14 {
					t.Fatal(s, got, best)
				}
			}
		}
	}
}

func TestTallCertificates(t *testing.T) {
	for _, z := range [][5]int{
		{8192, 64, 1024, 9, 11}, {8192, 64, 1536, 14, 17},
		{8192, 64, 2048, 18, 22}, {8192, 64, 3072, 27, 33},
		{16384, 32, 3072, 52, 66}, {4096, 32, 3072, 54, 66},
	} {
		m, l, k := z[0], z[1], z[2]
		s := Shape{m, l, k, int64(5 * m * l / 2)}
		p := s.Shortest()
		checkPlan(t, s, p)
		n := Calls(p)
		q := s.FewestBands(n)
		checkPlan(t, s, q)
		if n != z[3] || Calls(q) != n || len(q) > len(p) || !s.Certified(n) || s.Certified(n+1) {
			t.Fatal(s, p, q, s.Bound().FloatString(9))
		}
		if a := s.FewestBands(z[4]); len(a) != 1 || Calls(a) != z[4] {
			t.Fatal("whole", s, a)
		}
		t.Logf("%dx%d k=%d bound=%s schedule=%v", m, l, k, s.Bound().FloatString(6), q)
	}
}

func TestDepthPlanDomain(t *testing.T) {
	for _, s := range []Shape{{}, {3, 2, 1, 8}, {3, 0, 10, 55}, {1, 2, 3, -1}, {1, 2, 0, 100}} {
		if s.Shortest() != nil || s.FewestBands(1) != nil || s.Bound() != nil {
			t.Fatal(s)
		}
	}
	for _, s := range []Shape{{2, 3, 11, 25}, {7, 2, 11, 22}} {
		if s.Bound() != nil || s.Shortest() == nil {
			t.Fatal("bound outside scope", s)
		}
	}
	s := Shape{math.MaxInt32, math.MaxInt32, 1, math.MaxInt64}
	checkPlan(t, s, s.Shortest())
	if !s.Certified(1) || s.Certified(2) {
		t.Fatal("large shape")
	}
	big := Shape{math.MaxInt32, 2, 110, math.MaxInt64}
	checkPlan(t, big, big.Shortest())
	if !big.Certified(1) || big.Certified(2) {
		t.Fatal("large capacity")
	}
}
