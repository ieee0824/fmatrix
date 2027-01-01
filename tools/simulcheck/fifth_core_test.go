package main

import "testing"

func TestFifthTables(t *testing.T) {
	for k := 1; k <= 1152; k++ {
		v := fifthChoice(k)
		if v.b < 34 || v.b > 50 || v.b%2 != 0 || v.a != v.b*v.b || v.a/2-3 < k || v.a*v.a >= 1<<24 {
			t.Fatal(k, v)
		}
	}
	for _, k := range []int{1, 512, 768, 1024, 1152} {
		tab := makeFifthTables(k)
		for i := range 243 {
			var t5 [5]int
			v := i
			for j := range t5 {
				t5[j] = v%3 - 1
				v /= 3
			}
			for j, x := range tab.right[i] {
				if int(x*scaledBack) != t5[j]+tab.rule.b*t5[j+1] {
					t.Fatal(k, i, j, x)
				}
			}
			for j := range 243 {
				x := make([]float32, 5)
				tab.expandLeft(x, []byte{byte(i), byte(j)})
				truth := [5]float32{}
				for l := range 2 {
					truth[l] = tritTable[i][l] + float32(tab.rule.a)*tritTable[i][l+2]
					truth[l+3] = tritTable[j][l] + float32(tab.rule.a)*tritTable[j][l+2]
				}
				truth[2] = tritTable[i][4] + float32(tab.rule.a)*tritTable[j][4]
				for l := range x {
					if x[l] != truth[l] {
						t.Fatal(i, j, truth, x)
					}
				}
			}
		}
	}
}

// Test signed extremes after a completed SGEMM and every true
// combination of {-K,0,K} in a ten-element tile.
func TestFifthSigned(t *testing.T) {
	for _, k := range []int{1, 512, 768, 1024, 1152} {
		v := fifthChoice(k)
		finite, bad := 0, 0
		for mask := range 59049 {
			var r, s, x, y [5]float32
			var raw [4]float32
			data := mask
			for i := range x {
				r[i] = float32(k * (data%3 - 1))
				data /= 3
				s[i] = float32(k * (data%3 - 1))
				data /= 3
			}
			all := true
			for i := range raw {
				u := int(r[i]) + v.a*int(s[i])
				w := int(r[i+1]) + v.a*int(s[i+1])
				z := u + v.b*w
				raw[i] = float32(z) * scaledUnit
				if oddAbs(z) >= 1<<24 {
					all = false
				}
			}
			ok := v.scalar(k, 1, 0, x[:], y[:], raw[:])
			if ok != all || ok && (x != r || y != s) {
				t.Fatal(k, mask, ok, r, s, x, y)
			}
			if all {
				finite++
			} else {
				bad++
			}
		}
		if finite == 0 || k > 1 && bad == 0 {
			t.Fatal(k, finite, bad)
		}
	}
}
