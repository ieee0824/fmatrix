# 出力位置を変えた再測定

[初回の4系列](2026-12-28-ternary-fold.md)では22,272区間中3,793件に注意が付き、第4系列は5,568件中2,023件だった。2,040行、内積長384で左と一時出力を固定し最終出力を16,320 Bずらした差は全方式で判定不足だった。

同じ実行ファイル、同じ入力と配置で全28件を4系列各24正逆対で測る。注意印の条件は変えず、結果は新旧別々に集計する。初回で不足した比較の再測定はその旨を示す。

```sh
shasum -a 256 build/tern-fold
export GOMAXPROCS=1
set -C
build/tern-fold -set fold -phase mul -series 5 -pairs 24 -target 4ms -probe 700us > build/tern-fold-5.csv
build/tern-fold -set fold -phase mul -series 6 -pairs 24 -target 4ms -probe 700us > build/tern-fold-6.csv
build/tern-fold -set fold -phase mul -series 7 -pairs 24 -target 4ms -probe 700us > build/tern-fold-7.csv
build/tern-fold -set fold -phase mul -series 8 -pairs 24 -target 4ms -probe 700us > build/tern-fold-8.csv
python3 -B - <<'PY'
from pathlib import Path
import gzip
d=Path("results/row-order/ternary/fold/repeat")
d.mkdir(exist_ok=True)
for i in range(5,9):
 data=Path(f"build/tern-fold-{i}.csv").read_bytes()
 with (d / f'mul{i}.csv.gz').open("xb") as f:f.write(gzip.compress(data,mtime=0))
PY
python3 -B tools/tern_fold.py --repeat
python3 -B tools/tern_fold.py --repeat --check
```
