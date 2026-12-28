# 左の変換費をそろえる追加対照

[元の計画](2026-12-28-zero-shifts.md)の11方式をQEMUで調べた時点での追記。実機にはまだ送っていない。最初のゲスト計数（`git show be76e391:results/row-order/shifts/arm/counts.csv`）では、正負の数を一つも変えない補集合12件でも `local` が `aligned` より準備で計17,229,252命令少なかった。古い `PackSignedWindow` は初期状態の選択を含む `windowMark` を2回の走査の両方で通り、今回の `PackShifts` は `turnMark` を直接呼んでいる。補集合12件は端数の改善が起きないので、ここで見た差を局所変更そのものの効果にはできない。

そこで既存11方式を維持し、同じ45入力の末尾に2方式を加えて計13方式を再計数する。追加は次の2方式。

- `bypass` は `PackShifts` の中で正負の数の書き換えを呼び出さない。左の全バイトが `aligned` と一致することを確かめる。
- `path` は同じ関数で既存の動的計画を使う。左の全バイトが `tuned` と一致することを確かめる。

元の12比較に加え、`bypass/aligned path/tuned single/bypass batch/bypass local/bypass local/path` を**追加対照**とする。左の変換時間、準備済みの積、準備1回と積1～128回の推計合計を別に示す。元の11方式と新しい共通経路の比較は区別し、追加した比較で初めの結果を置き換えない。
