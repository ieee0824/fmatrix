# 交差と交代の計数

`1ac6b70` のゲストで [前回の68入力](../armprobe/README.md) を再生成して測定。手順、コンパイラ、コールドモデルは [armprobe](../../tools/armprobe/README.md) と同じ。各入力の読込後に計数の実行順を反転し、2起動で606区間ずつ全計数が一致。積の計算、出力配列の読書きはない。

```
python3 -B tools/armprobe/visits.py --timeout 2400 pilot controls limits structure islands points more-points gaps big-tree big-waves big-islands >build/visits-unified.csv
cmp build/visits-unified.csv results/visits/unified.csv
```

- `incidence` は両側の変化点から直接、交差数 $P$ と方向別のマッチング $H_1,H_2$ を求める。時間順の並べ替えを含む。
- `walk` は64ビットのリストを実際に巡回し、積は計算しない。`tree` は同じ準備から、累積度数で構造上の交代 $U$ と訪問 $V$ を求める。`word-tree` は32ビットの計画から訪問 $V_w$ を求める。適用外の $V_w$ は −1。
- `prepare` と `count` は独立した測定区間。各方式で同じ位置から一時メモリを使い直す。`arena_B` は各区間の切り上げを含む割り当て合計。入力を含める場合は左右の `input` を一度ずつ加える。元の積の表は別ビルドのため、ここでは同一ビルド内の計数パスを比較する。
