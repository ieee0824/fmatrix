package main

import (
	"fmt"
	"math"
	"os"
	"strings"
)

// Two ordinate scales make the crossover visible alongside the large gains.
func crossover(data []series, path, title string) {
	var small, large []series
	high := 2.5
	limit := 5.
	for _, r := range data {
		if r.n <= 64 {
			small = append(small, r)
			high = max(high, math.Ceil(2*r.ratio)/2)
		}
		if r.n >= 64 && r.n&(r.n-1) == 0 {
			large = append(large, r)
			limit = max(limit, 5*math.Ceil(max(r.ratio, r.warmRatio)/5))
		}
	}
	if len(small) < 2 || len(large) < 2 {
		panic("crossover requires small and large sizes")
	}
	f, e := os.Create(path)
	must(e)
	p := func(s string, args ...any) { _, err := fmt.Fprintf(f, s+"\n", args...); must(err) }
	p(`<svg xmlns="http://www.w3.org/2000/svg" width="1120" height="506" viewBox="0 0 1120 506" role="img" aria-label="初代Zeroの小行列の損益分岐と大行列の速度比">
 <rect width="1120" height="506" rx="14" fill="#f6f8f9"/>
 <g font-family="system-ui,sans-serif" fill="#162d42">
 <text x="36" y="46" font-size="24" font-weight="700">初代 Raspberry Pi Zero　圧縮の費用を回収できるサイズ</text>
 <text x="36" y="74" font-size="15">%s</text>
 <path d="M563 99 V430" stroke="#ccd8de"/>
 <text x="36" y="115" font-size="17" font-weight="650">小さい行列 ｜ 圧縮を含めた初回</text>
 <text x="596" y="115" font-size="17" font-weight="650">大きい行列 ｜ 初回と再利用</text>
 <g font-size="13"><rect x="38" y="134" width="13" height="13" fill="#146c80"/><text x="60" y="146">非圧縮より高速</text>
 <rect x="208" y="134" width="13" height="13" fill="#bc5538"/><text x="230" y="146">非圧縮より低速</text>
 <path d="M599 140h29" stroke="#146c80" stroke-width="4"/><text x="637" y="145">初回</text>
 <path d="M731 140h29" stroke="#ad6a16" stroke-width="3" stroke-dasharray="6 4"/><text x="770" y="145">再利用（積だけ）</text></g>`, title)
	sy := func(v float64) float64 { return 390 - v*206/high }
	for i := 0.; i <= high; i += .5 {
		stroke := "#d2dfe5"
		if i == 1 {
			stroke = "#476780"
		}
		p(`<path d="M73 %.1fH538" stroke="%s"/><text x="64" y="%.1f" font-size="12" text-anchor="end">%.1f×</text>`, sy(i), stroke, sy(i)+4, i)
	}
	for i, r := range small {
		x := 74 + float64(2*i+1)*230/float64(len(small))
		y := sy(r.ratio)
		col := "#146c80"
		if r.ratio < 1 {
			col = "#bc5538"
		}
		p(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="%s"/><text x="%.1f" y="%.1f" text-anchor="middle" font-size="12" font-weight="600">%.2f</text><text x="%.1f" y="410" font-size="12" text-anchor="middle">%d</text>`, x-135/float64(len(small)), y, 270/float64(len(small)), 390-y, col, x, y-7, r.ratio, x, r.n)
	}
	ly := func(v float64) float64 { return 390 - v*206/limit }
	for i := 0.; i <= limit; i += 5 {
		p(`<path d="M633 %.1fH1080" stroke="#d2dfe5"/><text x="624" y="%.1f" font-size="12" text-anchor="end">%.0f×</text>`, ly(i), ly(i)+4, i)
	}
	for k, col := range []string{"#ad6a16", "#146c80"} {
		var line strings.Builder
		for i, r := range large {
			x := 653 + 402*float64(i)/float64(len(large)-1)
			v := r.warmRatio
			if k == 1 {
				v = r.ratio
			}
			y := ly(v)
			fmt.Fprintf(&line, "%.1f,%.1f ", x, y)
			p(`<circle cx="%.1f" cy="%.1f" r="4" fill="%s"/>`, x, y, col)
			if k == 1 {
				p(`<text x="%.1f" y="%.1f" text-anchor="middle" font-size="12" font-weight="600">%.2f</text><text x="%.1f" y="410" text-anchor="middle" font-size="12">%d</text>`, x, y+16, r.ratio, x, r.n)
			}
		}
		dash := "none"
		if k == 0 {
			dash = "7 4"
		}
		p(`<polyline points="%s" stroke="%s" fill="none" stroke-dasharray="%s" stroke-width="3"/>`, line.String(), col, dash)
	}
	p(`<g font-size="13" text-anchor="middle"><text x="301" y="436">正方行列の辺長（測定点を等間隔に表示）</text><text x="856" y="436">正方行列の辺長（2倍刻み）</text></g>
 <text x="36" y="478" font-size="13" fill="#40586c">速度比は同じ回の非圧縮時間を圧縮方式の時間で割った値の中央値。入力生成・照合・USB転送を除く。左右で縦軸の目盛りが異なる。</text>
 </g></svg>`)
	must(f.Close())
}
