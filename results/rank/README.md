# 出力を作らず交差長のランクの和を推定する

`588e8cd` の ARMv6 ゲストで [比較計画](../../experiments/2026-12-24-rank.md) の一様復元抽出を測った。89入力、1起動につき445区間。順逆で乱数のシードを固定し、同じ整数の結果と計数を要求した。積とその出力配列は作らない。通常の試験データに含まれる答えは参照せず、`implicit` では答えを転送もしない。

```
python3 -B tools/armprobe/rank.py --timeout 1800 pilot controls limits structure islands points more-points gaps big-tree big-waves big-islands grid implicit >build/rank-unified.csv
cmp build/rank-unified.csv results/rank/unified.csv
python3 -B tools/armprobe/diagnostics.py rank --check
```

- `requested` は予定した標本数、`draws` は抽出回数。交差がなければ抽出を行わない。`estimate_num / estimate_den` は推定値そのもの。整数計数をホスト上で分数にした。`relative_error` は符号付きの相対誤差で、正解も推定値も0なら0と記録する。
- `incidence_insns` と `sample_insns` は別の試行。後者では前者の統計の計算も行うので、2回分を足さない。`sample_B` は計数と抽出に必要なゲストのアリーナ増分、`input_and_sample_B` は左右の行列作成を含めた値。ゲスト空間全体や物理メモリのピークは測っていない。
- `implicit` の正解は [入力生成器](../../tools/armprobe/implicit.py) の整数消去と重複数から計算した。通常の入力では [全組の貪欲マッチング](../../tools/armprobe/input/rank.go) を使った。PCGのシードは 2847、20261224。
