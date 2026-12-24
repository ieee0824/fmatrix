# 左準備の途中段階で4組ずつ読み、条件付きストアで重みを格納する

計測は `a64764c`。[初版](../shared/README.md)と[4段階の比較](../shared-bounded/README.md)を参照。ここには[計測結果](unified.csv)と[集計](summary.csv)を保存した。

```sh
python3 -B tools/armprobe/band_report.py --shared --dir results/shared-emit --verify-inputs --check
```
