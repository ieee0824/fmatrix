package depthplan

import "testing"

func turnCalls(a []Turn) (n int) {
	for _, b := range a {
		n += len(b.Depths)
	}
	return
}

// Independent shortest path over every row endpoint. Enumerate every
// composition of k, allocating or freeing right rows at each call.
func exhaustiveOnce(s Shape) (int, int) {
	m, k, w := s.Rows, s.Inner, s.Cols
	type cost struct{ calls, bands int }
	distance := make([]cost, m+1)
	for stop := 1; stop <= m; stop++ {
		best := cost{m*k + 1, m + 1}
		for start := 0; start < stop; start++ {
			if distance[start].calls >= best.calls {
				continue
			}
			for cut := 0; cut < 1<<(k-1); cut++ {
				current := stop * w
				if start > 0 {
					current += k * w
				}
				total := distance[start]
				total.bands++
				at := 0
				for pos := 1; pos <= k; pos++ {
					if pos < k && cut&(1<<(pos-1)) == 0 {
						continue
					}
					d := pos - at
					if start == 0 {
						current += d * w
					}
					if current+(stop-start)*d > int(s.Words) {
						break
					}
					if stop == m {
						current -= d * w
					}
					total.calls++
					at = pos
				}
				if at == k && (total.calls < best.calls || total.calls == best.calls && total.bands < best.bands) {
					best = total
				}
			}
		}
		distance[stop] = best
	}
	if distance[m].calls > m*k {
		return 0, 0
	}
	return distance[m].calls, distance[m].bands
}

func TestOnceAllCuts(t *testing.T) {
	tested := 0
	for m := 1; m <= 9; m++ {
		for w := 1; w <= 4; w++ {
			for k := 1; k <= 6; k++ {
				for free := 0; free <= (m+w)*k; free++ {
					s := Shape{Rows: m, Cols: w, Inner: k, Words: int64(m*w + free)}
					calls, bands := exhaustiveOnce(s)
					a := s.Once(m*k + 1)
					if turnCalls(a) != calls || len(a) != bands {
						t.Fatal(s, a, calls, bands)
					}
					if calls > 0 {
						if s.Once(calls-1) != nil {
							t.Fatal("budget", s, a)
						}
						if checkCarry(t, s, a, 1) != (bands-1)*k {
							t.Fatal("reloaded", s, a)
						}
					}
					tested++
				}
			}
		}
	}
	t.Log("exact height and depth schedules", tested)
}

func TestOnceSelected(t *testing.T) {
	for _, v := range [][5]int{
		{12, 1, 7, 30, 6}, {64, 1, 36, 160, 27}, {8192, 64, 3072, 1310720, 31},
		{5120, 96, 1536, 1228800, 10}, {5120, 96, 1792, 1228800, 12},
		{5120, 96, 1920, 1228800, 13}, {5120, 96, 2048, 1228800, 14},
	} {
		s := Shape{Rows: v[0], Cols: v[1], Inner: v[2], Words: int64(v[3])}
		a := s.Once(v[4] + 1)
		if turnCalls(a) != v[4] || checkCarry(t, s, a, 1) != (len(a)-1)*s.Inner {
			t.Fatal(s, a)
		}
		t.Log(s, a)
	}
}
