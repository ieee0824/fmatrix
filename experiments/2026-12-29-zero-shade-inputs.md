# 辞書の配置を試すための追加入力の選び方

従来の9表の公開例はMNISTの同じテスト画像の第2〜4区画だけだった。今回使う [Fashion-MNIST](https://github.com/zalandoresearch/fashion-mnist) と [Kuzushiji-MNIST](https://github.com/rois-codh/kmnist) は、同じ28×28の形式で内容が異なる。テスト画像の照合値を確認した段階で以下を定める。正解ラベルも訓練データも使わない。分類の実験ではない。

1. [従来の手順](../results/row-order/corpus128/README.md)を使う。先頭から画素を128個ずつ区切り、値が128以上で1。区画0〜6を全部調べ、最後の16列は右に112列の0を足す。
2. データごとに元の順の先頭10,000行、4,096行、2,048行、1,024行を調べる。`prefix16` で分け、`RelayProfit` がゼロを持つ表を外した後でちょうど9枚になったかを記録する。外せないときは元の枚数を使う。右側と実行時間を一切参照しない。
3. 同じデータの同じ区画で適合する最大行数を1件だけ採用する。該当なしの区画では補充をしない。56件の判定を残す。10,000行の適合率と、行数調整後の適合率を分ける。形状で選んだ入力の結果を無条件に全画素や全行列に広げない。
4. 入力原本や加工画像はコミットしない。サイズとSHA-256を [Fashion-MNIST](https://raw.githubusercontent.com/tensorflow/datasets/master/tensorflow_datasets/url_checksums/fashion_mnist.txt) と [KMNIST](https://raw.githubusercontent.com/tensorflow/datasets/master/tensorflow_datasets/url_checksums/kmnist.txt) の公開記録で検算する。同じデータの複数区画は独立したデータセットとは数えない。
