# 初代Zeroで判定を途中で打ち切る価値はあるか

[1列の先行実測](../results/zero-ram/onecol/)では8行の標本で全件が全行判定と一致した。[最悪例](../docs/TRIT_SAMPLE.md)は違う。[打ち切りの条件](../docs/TRIT_GUARD_ONE.md)をARMv6に実装し、同じ左を選ぶ方法同士の準備費と、見落とした場合の積を比べる。内積長128、左が三値、右が符号付き8ビット。1単位は右ベクトルを独立に1本ずつ渡す4回の積である。

## 左と順序

従来の56件を `source` として再利用する。入力バイト列、期待出力、解法6種の予測が元と一致することを確認する。次の4対を509行と4,096行で作り、計16件を `stress` とする。各対では右・左行の多重集合が同じで、行順だけが違う。ホスト側で結果の全要素を計算し直す。

- `marked / shifted` は8個の標本位置にのみ非零の行を配置し、後者だけ1行ずらす。6行は全て+1、残り2行は先頭の54・67個を+1。4,096行では[理論上の最悪比](../docs/TRIT_SAMPLE.md)に達する。
- `holes / moved` は標本位置だけが全零で、ほかは全て+1。後者は空行を1行ずらす。
- `front / back` は `floor((156m−2)/173)+1` 行が全て+1で、残りが全零。先頭を全て+1としたものと逆に並べたもの。全行を数える前に固定幅の読取りに確定できるかが変わる。
- `stall / late` は全て+1の行を直前の対からもう1行減らす。`stall` では価格の差がほとんど消えた直後に空行を並べる。打ち切り規則の弱点として、短い集計呼出しが何回も続く。

## 比較

`pick` は既存の全行判定、`census` は全行をARMv6の並列集計で数える。`guard` は同じ並列集計を用い、残りがすべて空でも結果が変わらなくなればそこで判定を終える。3方式は同価格の細則まで同じ。`sample` は8行だけで決める。左の実際の符号化時にはどの方式でも全行を読み、不正な入力を拒否する。

主な指標は `guard/pick` の準備時間。`guard/census` は停止の有無、`census/pick` は数え方そのものの差を分ける。`guard/pick` と `guard/census` の積は同じコードと同じデータを使う負の対照になる。`dense raw one fewopt` は[前の比較](2026-12-28-zero-onecol.md)と同じ4方式。積に右からの表作成と出力書込みを含める。USB転送とホストでの配置変更は除く。

- 準備と積で比べる組は `one/dense raw/dense fewopt/dense pick/dense sample/dense guard/dense guard/pick guard/census census/pick sample/pick guard/sample guard/one guard/raw guard/fewopt sample/one`。
- 左1回と積1〜128回の合計は `pick/dense sample/dense guard/dense guard/pick guard/census census/pick sample/pick guard/sample guard/one guard/raw guard/fewopt`。さらに `guard/dense sample/dense pick/dense` の3組では、INT8だけ準備済みの条件も加える。

全72件を両順でQEMU再生し、命令数と読書き量を検査。実機用RAM版も測定前に全件をQEMUで検査して固定する。初代Zeroの4巡×正逆2対×独立2系列。既存と同様、事前の時計異常の条件を満たす時だけ2系列を足し、両時計・各巡・各順序で一致する5%幅を用いる。事前の予測命令数と実時間は区別する。
