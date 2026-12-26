# 27ビットまたは31ビットを行境界の余白なしで読む

[計画](../../experiments/2026-12-27-bitstream.md) · [幅の根拠](../../docs/PIVOT_LIMITS.md) · [18対36入力](../row-order/groups/quota/union/inputs.csv) · [同じ順序での比較](paired.csv) · [左の変換](../row-order/groups/quota/bitstream/recovery.csv)

有効列が28列または32列、1行で選ぶのが16列なら、最後の列の選択ビットを省いても積を求められる。右は符号付き8ビットの128行4列。左1行につき右の部分和表を3、4、5件のいずれかだけ読み、4成分を32ビット整数で出力する。右表の準備から出力までを測る。

## 展開と圧縮を別に比べた

[従来の方法](../chain-row-pivot-native/README.md)にあたる `pivot` は1行ずつ32ビットで読む。`word` は同じ32ビットから8行を続けて処理する。`bits` は同じ8行を27 Bか31 Bから取り出す。[実装](../../internal/indexpanel/mask_stream_arm64.s)は最後の読出しをブロック内に寄せ、前後に余計なバイトを確保しない。最後の端数は個別に復号する。

Apple M2の1スレッド、同じ実行ファイル。[判定](../chain-row-rivals-native/README.md)は順序を合わせ、各入力で「比較対象÷候補」の中央値を取り、さらに36入力の中央値を取る。

| 候補 | 比較対象 | 1回目 | 2回目 | 速い | 遅い | 保留 |
|---|---|---:|---:|---:|---:|---:|
| bits3 | word3 | 0.993 | 0.996 | 0 | 1 | 35 |
| bits4 | word4 | 0.995 | 0.994 | 0 | 0 | 36 |
| bits5 | word5 | 0.994 | 0.993 | 0 | 0 | 36 |
| bits3 | pivot3 | 0.942 | 0.953 | 3 | 18 | 15 |
| word3 | pivot3 | 0.967 | 0.975 | 6 | 18 | 12 |
| bits3 | slimdense | 1.758 | 1.767 | 28 | 8 | 0 |
| bits3 | dense | 4.438 | 4.471 | 34 | 2 | 0 |

展開した2方式の間で遅いと判定された1件は `full32gap-8203` の `bits3`。保留には差が小さい場合や計測で判断できなかった場合があり、同じ速度だと証明したことにはならない。

[初回](timings.csv)の `full28-98317` では左が393,296 Bから331,848 Bになった。有効列の番号を含めて61,448 Bの節約。右はどれも12,288 B。`word3` は59.81 µs、`bits3` は59.06 µsだが、`pivot3` は51.29 µs。`full32-98317` だと左が393,300 Bから381,011 B、右が32,768 Bで、順に58.82、61.76、50.98 µsだった。

[QEMUでのARM1176向け計数](../row-order/groups/quota/bitstream/armv6.csv)では24入力で同じ群数の3方式が右作業領域で読む32 Bラインの順序を照合した。`full28-8203` は `pivot3` が213,811、`word3` が213,865、`bits3` が288,363命令である。ARMv6では8行の展開を行わず、32行ごとに語境界をそろえる。M2と同じ費用を仮定しない。

[変換費](../chain-row-bitstream-pack-native/timings.csv)を別に測った。`full28-98317` の `bits3` は `word3` より左の準備に72.05、60.66 µsを余分に要した。各回の積の時間差だけで割れば96、296回で元を取るが、両方とも速度判定は保留。`pivot3` に対しては積も準備も遅く、回収点がない。この例で圧縮を選ぶ確かな理由は左の容量になる。

負荷等の注意印は積で395、339組（各22,464組）、左の準備で75、122組（各19,008組）。すべて残した。元データから次の手順で再集計できる。

```sh
python3 -B tools/row_repeat.py --mode row-bitstream --dir results/chain-row-bitstream-native --check
python3 -B tools/row_repeat.py --mode row-bitstream-pack --dir results/chain-row-bitstream-pack-native --check
python3 -B tools/row_bitstream.py --check
python3 -B tools/row_cache_policy.py --bitstream --offline --check
```
