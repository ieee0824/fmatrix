# 256行の境目で何を残すか

[三値の16方式](2026-12-28-zero-trit.md)と同じ開発26入力で、[経路診断](../docs/TRIT_ROUTES.md)の予想を調べる。128列の三値左と4列の符号付き8ビット右から各行4成分の32ビット整数を得る。こちらは行の出力順だけを変える実験で、列の和差辞書はまだ使わない。入力順、初期値の符号、出力位置の異なる読み方を、同じ関数と同じ命令位置に通す。2 KiB版と4 KiB版を別の方式と数える。

## 仮説

同じ表の範囲では、前の答えをレジスタに残して次の区画を始めれば、先頭でゼロから作り直す場合の項数を超えない。完全に同じ行の2回目以降を最初の出力にまとめても、途中を飛ばすときの差の三角不等式により、項数は増えない。一方で、離れた場所に書くと出力の局所性を損なう可能性がある。2 KiB版の順序を4 KiB版の表で使ってよいと、倍値があるのに先に安い辺を使いすぎる例を避けられる。区画内の反転も許す。総命令数の静的な減少は26件の合計で0.5%以内と予想している。時間で5%を判定できる例があるかを調べる。

| 略号 | 区画内順序の候補 | 同一行を一度だけ計算する範囲 | 境界で前行を利用 |
|---|---|---|---|
| `path` | 指定した表で決めた順 | 区画内 | 不可 |
| `join` | 指定した表で決めた順 | 区画内 | 可 |
| `fold` | 指定した表で決めた順 | 全体 | 可 |
| `fwd` | 元順と両方の表からの3順 | 区画内 | 可 |
| `turn` | 上記と各々の逆順 | 区画内 | 可 |
| `flat` | 元順と両方の表からの3順 | 全体 | 可 |
| `mix` | 上記と各々の逆順 | 全体 | 可 |

3順または6順からは、境界の差も含めて動的計画法で選ぶ。全体で重複を除くときは、元順で最初に現れる行だけを残し、その行の計算時に同じ答えを他の位置にも書く。そもそも重複をまとめるだけの `unique` を含める。`straight` は元順に全行を計算、`step` はその順でのみ前行を参照可能。`dense` と `csr` は独立の8ビット整数計算。

## 比較

方式は順に `dense csr straight unique step2 step4 path2 path4 join2 join4 fold2 fold4 fwd2 fwd4 turn2 turn4 flat2 flat4 mix2 mix4`。矩形の出力全体を毎回書き、右の表は毎回作る。ホストが左だけから決めた2 B/行の位置ヒントと長さを機上で検算しつつ圧縮する区間が準備。ホスト探索や転送を加えない。QEMUの両順で出力、全命令数と読書き量を検算し、RAM用のバイナリでも全出力を検算する。[同じ実機判定](2026-12-27-zero-extensions.md)を使い、全体、差分14件、合成6種で集計する。三値の前の実験と共通する行列と符号列はバイト単位で照合する。

- 積と準備は `path2/step2 path4/step4 join2/path2 join4/path4 fold2/join2 fold4/join4 fwd2/join2 fwd4/join4 turn2/fwd2 turn4/fwd4 flat2/fwd2 flat4/fwd4 mix2/turn2 mix4/turn4 flat2/fold2 flat4/fold4 mix2/flat2 mix4/flat4 mix2/fold2 mix4/fold4 mix2/path2 mix4/path4 mix2/unique mix4/unique mix4/mix2 mix2/csr mix4/csr mix2/dense mix4/dense unique/straight`。
- 機上の準備と積1〜128回を合算するのは `join2/path2 join4/path4 fold2/join2 fold4/join4 fwd2/join2 fwd4/join4 turn2/fwd2 turn4/fwd4 flat2/fwd2 flat4/fwd4 mix2/turn2 mix4/turn4 mix2/flat2 mix4/flat4 mix2/path2 mix4/path4 mix2/unique mix4/unique mix4/mix2 mix2/csr mix4/csr unique/straight`。

主に `fold/join`、`turn/fwd`、`mix/path`、`mix/unique` を見る。候補間の僅差を後から勝敗として扱わない。
