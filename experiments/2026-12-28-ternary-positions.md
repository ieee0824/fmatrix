# 同じ積の実装で時間が変わったとき、どの配列に追随するか

[前の150件の再検算](../docs/TRIT_REVIEW_25.md)で、2,040行・内積長384・右2列の積に、同じ関数を違う名前で用意した比較で0.836倍という差が出た。元の方式では2個の名前ごとに左を別に確保し、作業領域と出力先、計測ごとの反復回数も異なる。ここでは同じ左と右のデータを復元し、一つずつ組合せを変える。

このMacの `sysctl` ではページ16,384 B、キャッシュライン128 B、L1データは性能レベル別に131,072 Bまたは65,536 B。2,040行の出力は16,320 B。作業領域も同じ長さ。1ページに近いことから実験条件を選んだ。どの物理コアを使ったかや物理アドレスは取得していない。

## 位置と割当て

高さ2,032、2,040、2,048、2,056行で同じ手順。左はすべて内積長128のパネル3個からなるので `ternary.Vector` と初回のM2の `Auto` で使う読取りは同じ。各積で最初のパネルは出力先に書き、残り2枚は作業領域に書いてから加える。各積の出力は全要素を照合する。

- `swap` は同じ左を2個作って保持し、作業領域と出力先も2か所ずつ用意する。8通りの組合せを比較。偶数系列で呼び名を入れ替えて、確保の順番と呼び名の差を別々に比べる。`p` が左、`w` が作業、`d` が出力。解析の `opposite/first` は3個すべてを最初の確保と次の確保との間で入れ替える。`logical1/logical0` は名前を固定する。`left`、`work`、`output` は他2個の確保順を固定して1個だけ変更。末尾2桁は残りの順に0が先、1が後。
- `stride` は左を共有し、互いに交わらない作業領域と出力領域を一続きの配列に用意。両方の開始位置を16 KiBの境界にそろえた `aligned` に対し、一方だけを64、128、256、512、2,048、4,096、8,192、16,320 Bずらす。偶数系列では領域の順序を入れ替える。評価するのは仮想的な先頭位置の効果。物理キャッシュの組番号や因果の特定までは行わない。
- 両方の試験に、同じクロージャと全く同じ配列を使う `alias` を含める。負の対照は `swap` では `p0w0d0`、`stride` では `aligned` と比べる。

計時は[前の負荷検査](2026-12-28-ternary-load.md)と同じ3時計、正逆の対、5%の幅、系列内の参照計算20%点を主判定とする。1区間を4個の右×48周に固定する。系列ごとに12対、全4系列。`-target` は通常の共通引数を与えるが、反復回数の上限は上記の192積を1回である。各方式のリピート数は同じ。1スレッド、他のMacでの実験は休止し、別CPUのZeroのUSB制御は続ける。

```sh
go build -tags accelerate -o build/tern-place ./cmd/ternmulbench
export GOMAXPROCS=1
set -C
build/tern-place -set positions -phase mul -series 1 -pairs 12 -target 4ms -probe 700us > build/tern-place-1.csv
build/tern-place -set positions -phase mul -series 2 -pairs 12 -target 4ms -probe 700us > build/tern-place-2.csv
build/tern-place -set positions -phase mul -series 3 -pairs 12 -target 4ms -probe 700us > build/tern-place-3.csv
build/tern-place -set positions -phase mul -series 4 -pairs 12 -target 4ms -probe 700us > build/tern-place-4.csv
python3 -B tools/test_tern_position.py
python3 -B tools/tern_position.py --check
```

## この時点での実行範囲

実装は `c04a9c0dfabed18cf9d2b6fe7e9e67a5761e5329`。コミット前に同じソースでビルドした `build/tern-place` の SHA-256 は `977069b93a01fb6e79ec17e31a504d5f823ec9b73b568c0a1871a27abf39e9aa`。`-phase verify` で系列1と2の割当て順について各8件の出力を検査した。計時と結果の保存は未実施。上の `--check` は計時ログを `results/row-order/ternary/positions/mul1.csv.gz` から `mul4.csv.gz` に圧縮保存し、まず `python3 -B tools/tern_position.py` で集計してから実行する。

## 実施記録

前記と同一の SHA-256 を確認してから4系列を計時した。[実測と結果の範囲](../results/row-order/ternary/positions/README.md)を参照。
