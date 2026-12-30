# DDC 列群と行全体の重複除去を比較する Go 実装

Sebastian Baunsgaard と Matthias Boehm の [AWARE（2023）](https://doi.org/10.1145/3588682) が扱う Dense Dictionary Coding と右からの行列積を参考に、比較用の Go コードを独立に実装した。[論文の §3.1](https://mboehm7.github.io/resources/sigmod2023a.pdf#page=4) にある列群ごとの辞書と行 ID、[同論文の右からの行列積](https://mboehm7.github.io/resources/sigmod2023a.pdf#page=10) にある辞書と右辺の部分行列の積を使う。原論文は圧縮したままの出力も扱う。ここでは各呼び出しで必ず通常の密行列へ復元して、出力とする。Apache SystemDS 本体と同一の性能を表すものではない。

## 使い方

標準ライブラリのみを使う。リポジトリの [Go 環境](../../../../go.mod)で、このディレクトリから次のテストを実行できる。

```sh
GOMAXPROCS=1 go test -p 1 -count=1 .
```

```go
p, err := ddc.Pack(a, m, k, width)
if err != nil { return err }
stats, err := p.Stats(n)
if err != nil { return err }
work := make([]int64, stats.WorkWords)
dst := make([]int64, m*n)
if err := p.Mul(dst, b, work, n); err != nil { return err }
```

- A は m 行 k 列の行優先 int8、B は k 行 n 列の行優先 int64、出力は m 行 n 列の行優先 int64。m、k、n、width は正の値を使う。m は最大 2³²−1 行、各要素数は int の範囲とする。積と和は 2⁶⁴ を法とする。符号付き int64 の上位ビットが切り捨てられる Go の演算で実装した。
- width は隣接列を何列ずつまとめるかを示す。1、4、8、16、32 など任意で、右端の余りも計算する。width ≥ k なら行全体が一つの辞書の対象になる。幅を複数試すときは k を超える重複候補を除く。
- PackBinary は 0/1 の int8 配列を受け取る。PackBits は各行をバイト境界に揃えたビット列、PackBitColumns は各列をバイト境界に揃えたビット列を受け取る。どちらも下位ビットから読み、末尾の余りビットは無視する。この 3 通りは同じ辞書と行 ID を作る。一般の Pack は 0/1 入力でも符号付き 1 バイトの辞書を使う。
- 一度 Pack したら元の A は不要。B を変えて同じ Plan で繰り返し呼び出せる。B、dst、work は相互に重ねない。dst と work の初期値は任意。B と dst は指定どおりの長さ、work は WorkLen(n) 語以上が必要。
- Pack は対象の A ごとに 1 回、Mul は B ごとに 1 回。Mul 内で全群の表を新しく作り、行 ID に従って書き込み、必要な行だけ加算する。どの群も使わないゼロ行がある場合、先に dst を消去する。表は群ごとに同じ work を上書きする。

## 数え方

群 g の辞書に入る非ゼロの異なる組の数を q_g、組 t の非ゼロ係数の個数を z_t、そのうち 1 以外の個数を u_t、行 r の非ゼロの群数を h_r とする。表の合計欄は n 列分である。

| Stats の項目 | 計算内容 |
|---|---|
| DictionaryAdds | n × Σ_t (z_t − 1) |
| OutputAdds | n × Σ_r max(0, h_r − 1) |
| Additions | DictionaryAdds + OutputAdds |
| Multiplications | n × Σ_t u_t |
| WorkWords | n × max_g q_g。全体がゼロなら 0 |
| WorkBytes | 8 × WorkWords |
| DictionaryBytes | Σ_g q_g × 群の幅。ビット辞書なら幅をバイト数に切り上げる |
| IDBytes | 有効な各群で m × ID 幅の和 |
| MaskBytes | 初回の代入と後続の加算が混在する群ごとに ceil(m / 8) |
| PayloadBytes | DictionaryBytes + IDBytes + MaskBytes |
| MetadataBytes | Go の Plan と列群の構造体配列。スライス記述子とパディングを含む |
| RetainedBytes | PayloadBytes + MetadataBytes |

ゼロの組は ID 0 とし、辞書と作業表に枠を取らない。全行がゼロの群は行 ID も持たない。その他は ID 1 から順番に割り当てる。q_g ≤ 255 で 1 バイト、q_g ≤ 65535 で 2 バイト、それ以上で 4 バイトを使う。辞書内の係数 0 は飛ばす。係数 1 はコピーし、−1 は乗算に数える。各辞書の組で最初の非ゼロ項を代入し、出力の各行でも最初の非ゼロ群を代入する。表と行の加算数に 0 への加算は含まない。

## 比較する際の注意

1. 幅の固定と隣接列による分割に限定した。AWARE のコスト推定、離れた列の同時符号化、SDC や FOR への切り替えは含まない。最速の幅を測定後に選ぶ場合、それは入力ごとに有利な幅を選んだ参考値になる。あらかじめ決めた幅の結果を併記する。
2. この実装は 0 係数と ID 0 を飛ばすが、一般の辞書は係数を順に走査する。非ゼロ列の位置表は持たない。各組の積は独立に作り、異なる組に同じ列と係数があっても積を共有しない。
3. 全行の重複除去も k 幅の同じ実装で測る。出力の代表行を直接作ってコピーする別実装に比べ、表を別に持つ分だけ作業域が増えうる。繰り返しがない場合の辞書は元の行列並みの大きさになる。
4. 保持量に Go のアロケータによる切り上げや GC 情報、Pack 中の一時マップ、B と dst は含まない。保持量を実装間で比べるなら双方とも構造体込み、または双方ともペイロードのみで比べる。作業域は別欄にする。必要なら初回の圧縮費用も別に報告する。
5. 算術回数は係数に基づく論理回数である。ID 読み出し、ビット走査、分岐、コピー、ゼロ埋め、アドレス計算は含めない。実行時間比はこの値から推定できない。
6. 符号付きと 0/1 の入力、ビットの格納方向、幅の余り、初期値の残るバッファ、剰余積、全ゼロ行、ID の切り替え、反復時の割り当てをテストした。速度の測定は行っていない。
