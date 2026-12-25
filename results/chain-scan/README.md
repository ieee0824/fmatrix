# 全ての切れ目を試す初回測定

[事前計画](../../experiments/2026-12-25-chains.md)・[探索式](../../docs/ROW_CHAINS.md)・[生データ](unified.csv)・[方式ごと](summary.csv)・[差分](comparison.csv)・[再使用時の最小値](reuse.csv)・[群ごと](groups.csv)

測定版は `277ddb5`。Go 1.27.5、GOARM=6、QEMU 11.1.2、raspi0、1 vCPU。72入力×25方式の1,800積、278,100個の出力。方式順を逆にし、仮想時計も変えた2回で全カウンタが一致した。各方式で準備の後に右行列を受け取ってから書き戻すまでを数える。時間の測定ではない。

元の列順の `local-chain` と従来の `local-two`。主評価12入力で左保持量は中央値34.91%減り、準備済みの積の命令数は16.33%、仮想L1の補充は25.16%減った。左準備は270.93%増えた。従来21方式の最少命令数を厳密に下回るには246〜915回の使用が必要。列を混ぜた対照12入力では保持量5.53%、積2.38%減にとどまり、左を準備済みでも21方式の最小を下回れた例はない。

全72入力で積の命令数は52件減、17件同じ、3件増。悪化は `edgechain-08193`、`edgechain-08211`、`edgechain-16401`。右表が1区画を超えると、区間ごとに別に呼び出す経路に入った。4方式×68入力で全行走査の命令数、読み書きの差を正確に予測できた。

入力は [chain_inputs.py](../../tools/armprobe/chain_inputs.py)。[参考解](../../tools/armprobe/chain_cases.py)は後ろから1セルか8組を敷き、隣接する密ブロックだけを結合する。実装と独立に実際の固定費を加える。`extra` は追加の区間数、`second` は2本以上の区画数。差が3本目以降の総数になる。`loop_insns` には旧指標を残し、命令差は各行の固定費に戻して照合した。

測定と集計の版は分けている。測定版で最初のコマンド、集計版 `a044df9` 以降で残りを実行する。

```sh
mkdir -p build/chain-scan
python3 -B tools/armprobe/product.py --chain >build/chain-scan/unified.csv
cmp build/chain-scan/unified.csv results/chain-scan/unified.csv
python3 -B tools/armprobe/chain_report.py --dir results/chain-scan --verify-inputs --check
```
