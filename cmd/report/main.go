// Command report validates paired Pi runs, writes a table and draws a size sweep.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

var (
	baseline  = flag.String("base", "vfp", "uncompressed large method name or best")
	control   = flag.String("control", "literal", "literal, literal-fused, literal-row16, fused or scaled")
	candidate = flag.String("candidate", "scaled", "scaled, fused or row16")
)
var labels = map[string]string{"best": "最速の非圧縮", "vfp": "VFP", "stripe": "32列VFP", "packed": "256列VFP", "scalar4": "4×4 VFP", "vector4": "4×4 短ベクトル", "vector4-w16": "4×4 短ベクトル16列", "vector4-w32": "4×4 短ベクトル32列", "vector4-w64": "4×4 短ベクトル64列", "vector4-w32h16": "4×4 短ベクトル32列16行", "vector4-w32h128": "4×4 短ベクトル32列128行", "scalar4-w32": "4×4 スカラ32列", "literal": "通常辞書", "scaled": "倍率共有", "fused": "一括合成", "literal-fused": "通常辞書一括", "row16": "16ビット倍率共有", "literal-row16": "16ビット通常辞書"}

type sample struct{ enc, us, size float64 }
type series struct {
	dense                                                                                 string
	n, rounds                                                                             int
	base, enc, warm, cold, literal, litCold, litRatio, ratio, warmRatio, bytes, low, high float64
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func number(s string) int { v, err := strconv.Atoi(s); must(err); return v }
func median(x []float64) float64 {
	if len(x) == 0 {
		panic("empty group")
	}
	y := slices.Clone(x)
	slices.Sort(y)
	return .5 * (y[(len(y)-1)/2] + y[len(y)/2])
}
func read(files []string) ([]series, string) {
	data := map[int]map[int]map[string]sample{}
	hashes := map[int]string{}
	var fixture string
	for _, file := range files {
		f, e := os.Open(file)
		must(e)
		x, e := csv.NewReader(f).ReadAll()
		must(e)
		must(f.Close())
		if len(x) < 2 || (len(x[0]) != 15 && (len(x[0]) != 23 || x[0][22] != "pmu_segments")) || x[0][10] != "multiply_us" {
			panic(file)
		}
		for _, row := range x[1:] {
			n, round, name := number(row[1]), number(row[5]), row[7]
			cfg := strings.Join(row[2:5], "/") + "/" + row[14]
			if fixture == "" {
				fixture = cfg
			}
			if cfg != fixture {
				panic("mixed data sources")
			}
			if data[n] == nil {
				data[n] = map[int]map[string]sample{}
				hashes[n] = row[13]
			}
			if hashes[n] != row[13] {
				panic("checksum mismatch")
			}
			if data[n][round] == nil {
				data[n][round] = map[string]sample{}
			}
			if _, ok := data[n][round][name]; ok {
				panic("duplicate measurement")
			}
			data[n][round][name] = sample{float64(number(row[9])), float64(number(row[10])), float64(number(row[12]))}
		}
	}
	var result []series
	for n, rounds := range data {
		var v, e, w, c, l, lc, rs, r, rw []float64
		var size float64
		base := *baseline
		if base == "best" {
			best := math.Inf(1)
			for _, name := range []string{"vfp", "stripe", "packed", "scalar4", "vector4", "vector4-w16", "vector4-w32", "vector4-w64", "vector4-w32h16", "vector4-w32h128", "scalar4-w32"} {
				if _, ok := rounds[0][name]; !ok {
					continue
				}
				var times []float64
				for _, pair := range rounds {
					times = append(times, pair[name].us)
				}
				if x := median(times); x < best {
					base, best = name, x
				}
			}
		}
		for i := 0; i < len(rounds); i++ {
			pair := rounds[i]
			b, d, a := pair[base], pair[*control], pair[*candidate]
			if len(pair) != len(rounds[0]) {
				panic("partial round")
			}
			for name := range rounds[0] {
				if pair[name].us <= 0 || labels[name] == "" {
					panic("missing or unknown method")
				}
			}
			if len(pair) < 3 || b.us <= 0 || d.us <= 0 || a.us <= 0 || b.size != float64(n*n*4) || (i > 0 && size != a.size) {
				panic(fmt.Sprintf("invalid n=%d round=%d", n, i))
			}
			v = append(v, b.us)
			e = append(e, a.enc)
			w = append(w, a.us)
			c = append(c, a.us+a.enc)
			l = append(l, d.us)
			lc = append(lc, d.us+d.enc)
			rs = append(rs, (d.us+d.enc)/(a.us+a.enc))
			r = append(r, b.us/(a.us+a.enc))
			rw = append(rw, b.us/a.us)
			size = a.size
		}
		result = append(result, series{base, n, len(rounds), median(v), median(e), median(w), median(c), median(l), median(lc), median(rs), median(r), median(rw), size, slices.Min(r), slices.Max(r)})
	}
	slices.SortFunc(result, func(a, b series) int { return a.n - b.n })
	return result, fixture
}
func main() {
	split := flag.String("crossover", "", "optional two-panel SVG output path")
	path := flag.String("svg", "", "optional SVG output path")
	flag.Parse()
	if flag.NArg() < 1 {
		panic("pass paths to the large-mode CSV files")
	}
	if !slices.Contains([]string{"vfp", "stripe", "packed", "scalar4", "vector4", "vector4-w16", "vector4-w32", "vector4-w64", "vector4-w32h16", "vector4-w32h128", "scalar4-w32", "best"}, *baseline) || !slices.Contains([]string{"scaled", "fused", "row16"}, *candidate) || !slices.Contains([]string{"literal", "literal-fused", "literal-row16", "scaled", "fused"}, *control) || *candidate == *control {
		panic("bad comparison")
	}
	rows, fixture := read(flag.Args())
	cfg := strings.Split(fixture, "/")
	title := fmt.Sprintf("%d 列ごとに最大 %d 種の代表行", number(cfg[1]), number(cfg[0]))
	base, ctrl, algorithm := labels[*baseline], labels[*control], labels[*candidate]
	fmt.Printf("# 初代 Pi Zero 実測　%s\n\n", title)
	fmt.Printf("入力シード %s、アプリ第%s版。時間はミリ秒、各列は中央値。初回は圧縮と積の合計。倍率は同じ回の比較対象の時間を%sの時間で割った値。左辺の格納量は元の FP32 に対する割合。入力生成・検査・USB 転送を除く。\n\n", cfg[2], cfg[3], algorithm)
	if *baseline == "best" {
		fmt.Print("非圧縮の候補のうち、各辺長で全回の時間の中央値が最小の方式を1つ選んだ。括弧内はその方式。")
		if number(cfg[3]) >= 25 {
			fmt.Println("stripe は32列、packed と4行4列の方式は256列ずつ右辺を詰め替える。w はその中で繰り返し読む列数、h はまとめて取り出す左辺の行数を表す。")
		} else {
			fmt.Println("32列または256列は右辺を一度に詰め替える幅を表す。")
		}
		fmt.Println()
	}
	fmt.Printf("| 辺長 | 回数 | %[1]s | %[2]sの積 | %[2]sの初回 | %[3]sの圧縮 | %[3]sの積 | %[3]sの初回 | 対%[1]s 初回 [最小–最大] | 対%[1]s 再利用 | 対%[2]s 初回 | 左辺の格納量 |\n", base, ctrl, algorithm)
	fmt.Println("|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|")
	for _, r := range rows {
		cell := fmt.Sprintf("%.4f", r.base/1e3)
		if *baseline == "best" {
			cell += " (" + r.dense + ")"
		}
		fmt.Printf("| %d | %d | %s | %.4f | %.4f | %.4f | %.4f | %.4f | %.2f× [%.2f–%.2f] | %.2f× | %.2f× | %.2f%% |\n", r.n, r.rounds, cell, r.literal/1e3, r.litCold/1e3, r.enc/1e3, r.warm/1e3, r.cold/1e3, r.ratio, r.low, r.high, r.warmRatio, r.litRatio, 100*r.bytes/(4*float64(r.n*r.n)))
	}
	if *split != "" {
		crossover(rows, *split, algorithm+" vs "+base+" ／ "+title)
	}
	if *path != "" {
		draw(rows, *path, algorithm+" vs "+base+" ／ "+title)
	}
}
func draw(data []series, path, title string) {
	f, err := os.Create(path)
	must(err)
	print := func(s string, v ...any) { _, e := fmt.Fprintf(f, s+"\n", v...); must(e) }
	print(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 960 482" width="960" height="482" role="img" aria-label="初代Pi Zero上の倍率共有辞書とVFPの比較">
 <rect width="960" height="482" rx="14" fill="#f6f8f9"/>
 <g font-family="system-ui,sans-serif" fill="#162d42">
 <text x="36" y="45" font-size="23" font-weight="700">行列が大きくなると、圧縮時間を回収できるか</text>
 <text x="36" y="73" font-size="14">初代 Raspberry Pi Zero 系 ／ %s</text>
 <g font-size="14" font-weight="600"><path d="M46 102h30" stroke="#146c80" stroke-width="4"/><text x="84" y="107">初回（圧縮込み）</text>
 <path d="M265 102h30" stroke="#ba5825" stroke-width="3" stroke-dasharray="6 3"/><text x="304" y="107">圧縮後の再利用</text></g>`, title)
	limit := 2.
	for _, r := range data {
		limit = max(limit, 2*math.Ceil(max(r.ratio, r.warmRatio)/2))
	}
	x := func(i int) float64 { return 79 + 829*float64(i)/float64(max(1, len(data)-1)) }
	y := func(r float64) float64 { return 389 - 251*r/limit }
	for i := 0; i <= int(limit); i += 2 {
		v := y(float64(i))
		print(`<path d="M70 %.2f H924" stroke="#d5dfe5"/><text x="58" y="%.2f" text-anchor="end" font-size="13">%d×</text>`, v, v+4, i)
	}
	print(`<path d="M70 %.2f H924" stroke="#8299a5" stroke-dasharray="3 4"/><text x="58" y="%.2f" text-anchor="end" font-size="12">1×</text>`, y(1), y(1)+4)
	for k, color := range []string{"#ba5825", "#146c80"} {
		var line strings.Builder
		for i, row := range data {
			v := row.warmRatio
			if k == 1 {
				v = row.ratio
			}
			fmt.Fprintf(&line, "%.2f,%.2f ", x(i), y(v))
			if k == 0 {
				print(`<text x="%.2f" y="413" text-anchor="middle" font-size="13">%d</text>`, x(i), row.n)
			}
			print(`<circle cx="%.2f" cy="%.2f" r="4" fill="%s"/>`, x(i), y(v), color)
		}
		dash := "none"
		if k == 0 {
			dash = "7 4"
		}
		print(`<polyline points="%s" stroke="%s" stroke-width="3" stroke-dasharray="%s" fill="none"/>`, line.String(), color, dash)
	}
	print(`<text x="493" y="438" font-size="13" text-anchor="middle">正方行列の辺長（要素数）</text>
 <text x="36" y="466" font-size="12" fill="#40586c">同じ回の時間比の中央値。入力生成・検証・USB 転送を除く。1× 未満では非圧縮が高速。一般のランダム行列には適用できない。</text></g></svg>`)
	must(f.Close())
}
