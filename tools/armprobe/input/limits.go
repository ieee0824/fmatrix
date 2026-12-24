package main

import (
	"math"

	"fmatrix/corner"
)

func limits() []pair {
	const k = math.MaxInt32
	return []pair{
		{name: "wide-output", m: 3, k: k, n: 3,
			e: []corner.Entry{{Row: 0, Col: 0, Value: 1}, {Row: 1, Col: 0, Value: 1}, {Row: 2, Col: 0, Value: 1}},
			f: []corner.Entry{{Row: 0, Col: 0, Value: 2}, {Row: 0, Col: 1, Value: 2}, {Row: 0, Col: 2, Value: 2}}},
		{name: "short-support", m: 1, k: k, n: 1,
			e: []corner.Entry{{Row: 0, Col: 2, Value: 131071}, {Row: 0, Col: 6, Value: -131071}},
			f: []corner.Entry{{Row: 0, Col: 0, Value: 7}, {Row: 4, Col: 0, Value: -16}}},
		{name: "at-width", m: 2, k: 1, n: 1,
			e: []corner.Entry{{Row: 0, Col: 0, Value: math.MaxInt32}, {Row: 1, Col: 0, Value: math.MinInt32}},
			f: []corner.Entry{{Row: 0, Col: 0, Value: 1}}},
		{name: "over-width", m: 2, k: 1, n: 1,
			e: []corner.Entry{{Row: 0, Col: 0, Value: 1 << 31}, {Row: 1, Col: 0, Value: math.MinInt32}},
			f: []corner.Entry{{Row: 0, Col: 0, Value: 1}}},
	}
}
