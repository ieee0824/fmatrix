# 交代1回あたりの計算を揃えて比べる

`8848aa2` の同一ビルドで [以前の68入力](../armprobe/README.md) を再生成。1起動あたり519通り、87,599,818要素。実行順を反転し仮想時計の刻みを変えた2起動で全要素と計数が一致。実機の時間を測ったものではない。

```
python3 -B tools/armprobe/run.py --timeout 3600 --methods word,word-add,word-run,position,overlap,point,unit,dense,one-left,one-right pilot controls limits structure islands points more-points gaps big-tree big-waves big-islands >build/runs-unified.csv
cmp build/runs-unified.csv results/runs/unified.csv
python3 -B tools/armprobe/report.py --dir results/runs --check
```

`word` は Go の積差の式、`word-add` は符号を先に変えて2回の積和にした式、`word-run` は同じリストの連続部分をARMで計算する。3方式の準備・保持・復元は同じ。全方式の詳細は [計測環境](../../tools/armprobe/README.md) を参照。前回との間でコードの配置と制御分岐が変わるので、新旧ビルドの数値を割って比較しない。
