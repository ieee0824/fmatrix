# 2入力の組み合わせをその場で決める

[事前計画](../../experiments/2026-12-24-streams.md) · [Goの準備](../../corner/stream.go) · [併合](../../corner/stream_mul.go) · [測定環境](../../tools/armprobe/README.md) · [集計](summary.csv)

`fc81a81` の同一ビルドで19系列、152入力、952通りの積。1順あたり84,638,479要素。方法順と仮想時計の異なる2起動で全出力と計数が一致した。各組で両側を新たに準備する。この段階では同じ値の左を含む系列でも、前の積の配列は持ち越さない。[実際の左辺の再利用](../repeat/README.md) は別の対照である。

```sh
python3 -B tools/armprobe/run.py --timeout 5400 --methods stream,word-lift,scaled,position,overlap,one-left,one-right,dense series-rect series-noise series-burst series-tall series-wide pilot controls limits grid scale-edges lift-edges structure islands points more-points gaps big-waves big-tree big-islands >build/streams-unified.csv
cmp build/streams-unified.csv results/streams/unified.csv
python3 -B tools/armprobe/report.py --dir results/streams --check
```

`stream` の準備は `prepare-left`、`prepare-right`、`prepare` の合計。最後は2本の要約だけで幅を判定する処理で、組み合わせ時のアリーナ増分は全件0。`word-lift` は同じ幅判定をし、両方の変化を時刻順に集約してから積を取る。

|入力|stream 積|word-lift 積|stream 初回|word-lift 初回|stream 保持 B|word-lift 保持 B|
|---|---:|---:|---:|---:|---:|---:|
|tree-1024|90,598,571|87,819,572|471,689,602|474,735,999|2,162,688|221,184|
|apart-1024-32|25,263,802|23,035,444|149,597,200|197,191,508|2,193,376|834,816|
|woven-1024-32|1,373,064,677|1,371,200,820|1,596,397,156|1,604,069,927|2,129,920|1,597,440|
|series-burst-n4-1|610,814|114,806|8,637,957|8,919,354|399,248|6,264|

初回は必要な入力の読み込みと準備と積を含むゲスト命令数。比較できる144入力中、積だけでは全て `word-lift` の方が少なく、初回では空入力を除く143件で `stream` が少なかった。これは2方式間の比較である。ほかの対照が両方を下回る場合もある。同じ側の変化が長く続くと、事前にまとめた配列と保持量が大きく異なる。
