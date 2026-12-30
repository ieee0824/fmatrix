# 5個の三値を束ねた1バイトの検査だけを測る

[前の順序試験](2026-12-29-ternary-routing.md)には、左を圧縮する時間と、圧縮した列を使ってどの積の計算が可能かを判定する時間が含まれる。検査だけで見える差が、圧縮も一緒に行ったときにどれだけ残るかを調べる。

[入力と形状](../results/row-order/ternary/routing/profile.csv)の N=1 の全132件を使う。N=2は検査の対象となる左が同じなので重複させない。入力ダイジェスト、左の全バイト数、各検査の読出し量をこの表と照合する。積の実行を計時から外し、全方式で積の要素を照合する。Macの Apple M2、Goの実行枠は一つ、CPUコアは固定しない。

## 比べる処理

- `scalar` は [37個の例外](../docs/TRIT_LINEAR28.md) に当たるかを圧縮された1バイトずつで検査する。
- `scan` はバイトの上位5ビットを32バイトのビット集合の添字、下位3ビットをビット番号として使う。レジスタ上の2回の表引きで検査する。
- `nibble` は [9倍した値の上位、下位4ビット](../docs/TRIT_NIBBLE28.md) をそれぞれ16バイトの表に引き、結果の論理積が非零なら例外。`copynibble` は同じ処理の複製で差が出るかを調べる。

上の4方式は圧縮済みの同じバッファを使う。SIMDの2方式は同じ64バイトごとに途中終了できる。結果は10行ごとの判定を保持する同じ書式で、全て通るか全て失敗なら追加のビット列を持たない。`pack` は元の三値から本体を作るだけ。これに検査を加える `packscalar`、`packscan`、`packnibble` も同じ正逆対で比較する。出力が違う `pack` 基準の比較は検査による追加負担の目安である。

## 判定を先に固定する

主比較は `nibble/scan` と `packnibble/packscan`。入力の読出し量は同じだが、9倍の命令が増える一方で表のレジスタが一つ少ない。`scan/scalar`、`nibble/scalar` と左の圧縮を含む比較、複製との比較も残す。全条件と、64バイト検査で本体を最後まで読む74件、早く終わる58件を分ける。単一バイト検査は73件と59件。各入力種、独立で疎な36件、K≤512かどうかも分ける。実効帯域を左の本体の全量だけから計算しない。

3系列×12正逆対、目標3 ms、前後に同じ確認計算450 µsを目標に入れる。[順序試験](2026-12-29-ternary-routing.md)で使った3時計、全対と系列内での負荷除外、正逆対内だけでの負荷除外の規則を引き継ぐ。主判定では各系列の有効対が2未満なら不足とする。全系列の実時間・スレッド時間・プロセス時間が全対、除外後の両方で基準÷候補が1.05超なら速い、1/1.05未満なら遅い。他は保留。都合の良い系列を抽出しない。

```sh
go build -o build/tern-classify ./cmd/ternmulbench
mkdir -p build/tern-r50/classify
build/tern-classify -set classify -phase verify
export GOMAXPROCS=1
build/tern-classify -set classify -phase pack -series 1 -pairs 12 -target 3ms -probe 450us > build/tern-r50/classify/pack1.csv
build/tern-classify -set classify -phase pack -series 2 -pairs 12 -target 3ms -probe 450us > build/tern-r50/classify/pack2.csv
build/tern-classify -set classify -phase pack -series 3 -pairs 12 -target 3ms -probe 450us > build/tern-r50/classify/pack3.csv
```

計測用Goコードは `e3738af3`、バイナリの SHA-256 は `6baa1c26c4791930b40632ef86c723ffdb096a342a097c1b73e4c12347320f5d`。
