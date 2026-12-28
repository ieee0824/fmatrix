#!/usr/bin/env python3
"""Reproduce the post-hoc cycle and setup comparisons in overlap/README.md."""
import csv
from pathlib import Path
from statistics import median


ROOT = Path(__file__).resolve().parents[2] / 'results'


def read(path):
    with path.open(newline='') as f:
        return list(csv.DictReader(f))


def groups(c, table):
    name = c['case']
    m, size = int(c['m']), int(c['signed'])
    scan = int(c['scan_window'])
    # 14m + 20Q + 8R with size = 4Q + R over all rows.
    n, rem = divmod(14*m + 8*size - scan, 12)
    if rem or n < 0 or not 0 <= size - 4*n <= 3*m:
        raise ValueError(f'{name}: inconsistent group counts')
    for method, fixed in [('window', 2336), ('stagger', 2339)]:
        t = table[name, method]
        if (int(t['insns']), int(t['left_B']), int(t['work_B'])) != (scan + fixed, m + size, 4096):
            raise ValueError(f'{name} {method}: instruction or byte mismatch')
    if (int(table[name, 'aligned']['insns']) - int(table[name, 'tuned']['insns'])
            != 9*int(c['better'])):
        raise ValueError(f'{name}: four-term saving')
    return n


def report(cases, table, series):
    n = {c['case']: groups(c, table) for c in cases}
    print('series', series, 'groups', sum(n.values()), 'nonempty cases', sum(bool(x) for x in n.values()))

    def value(name, method, field):
        return float(table[name, method][field + str(series)])

    for field in ('cycles', 'dep', 'miss'):
        delta = {k: value(k, 'window', field) - value(k, 'stagger', field) for k in n}
        per = [v/n[k] for k, v in delta.items() if n[k]]
        print(field, 'sum', round(sum(delta.values()), 3), 'per group (min, median, max)',
              *(round(x, 6) for x in (min(per), median(per), max(per))),
              'zero-group controls', {k: round(v, 3) for k, v in delta.items() if not n[k]})
    for band in ('all', 'public'):
        for method in ('signed', 'aligned', 'tuned', 'window', 'stagger', 'index', 'word4', 'direct-or-csr'):
            names = [c['case'] for c in cases if band == 'all' or c['band'] == band]
            print(band, method, 'sum ms (setup, multiply)',
                  *(round(sum(value(k, method, field) for k in names)/units, 6)
                    for field, units in [('setup_us', 1000), ('ns', 1_000_000)]))


if __name__ == '__main__':
    cases = read(ROOT / 'row-order/overlap/cases.csv')
    rows = read(ROOT / 'zero-ram/overlap/timings.csv')
    table = {(r['case'], r['method']): r for r in rows}
    if len({c['case'] for c in cases}) != 45 or len(table) != len(rows) or len(rows) != 675:
        raise ValueError('expected 45 inputs, 15 methods')
    for series in (1, 2):
        report(cases, table, series)
