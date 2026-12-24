# 同じゲストで一様抽出と層化抽出を比較

[導出と集計](../../docs/RANK_SAMPLING.md) · [従来の一様抽出](../rank/README.md)

`0afca68` で89入力を再生成。各起動623区間。実行順を入れ替えた2起動で全計数が一致した。母集団は以前の一様抽出と共通で、その結果を見てから設計した比較である。時刻の刻みとシードは [最初の測定](../rank/README.md) と同じ。

```
python3 -B tools/armprobe/rank.py --timeout 1800 pilot controls limits structure islands points more-points gaps big-tree big-waves big-islands grid implicit >build/strata-unified.csv
cmp build/strata-unified.csv results/strata/unified.csv
python3 -B tools/armprobe/diagnostics.py strata --check
```

`sample` は一様復元抽出、`strat` は等幅の層ごとに1標本。後者で母集団が予算以下なら各番号を1回ずつ数える。前者の256標本は同じ入力の4,096標本の部分集合になり、後者は層の幅が異なる。抽出の命令数に計数表の準備、乱数生成、該当するときの整列を含める。
