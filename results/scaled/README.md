# 2のべき乗を取り出してから半語で掛ける

[比較計画と入力の定義](../../experiments/2026-12-24-grid.md) · [QEMU の条件](../../tools/armprobe/README.md)

`1af0e00` の同一の ARMv6 ゲストで55入力、446通り、1起動あたり9,385,796要素。2起動で方法の実行順と仮想時計の刻みを変え、答え、符号化、計数が一致した。各行に記録した `factor` は2の指数、`shear` は共通の補正値、`bits` は復元時に必要な剰余のビット数、`packed` は自動版での1語化の有無、`updates` は集約後の状態数である。他の方法の行にも同じ入力の属性を記録した。`unpacked` だけは、可能な場合にも2語のまま計算する。

```
python3 -B tools/armprobe/run.py --timeout 3600 --methods scaled,scaled-go,unpacked,word-run,word,position,overlap,switch,dense scale-edges grid pilot controls limits structure islands >build/scaled-unified.csv
cmp build/scaled-unified.csv results/scaled/unified.csv
python3 -B tools/armprobe/report.py --dir results/scaled --check
```

空行列と範囲外で `bits` が0になる。前者は積が0のため計画が空で、後者は方式が比較対象から外れる。範囲条件は十分条件に限る。全表の `first_insns` は各方式に必要な入力と準備と積の合計。個別の命令数、メモリ、コールドモデルを実機の時間に換算しない。
