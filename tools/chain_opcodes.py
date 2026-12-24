"""Audit the actual ARM64 guest-independent register scheduling experiment."""
import argparse
from collections import Counter
import hashlib
import subprocess


def audit(program):
    runs = {}
    for name in ("Stream", "Renamed", "Staged", "Paired", "Ahead"):
        output = subprocess.check_output(
            ["go", "tool", "objdump", "-s", "blockdot.dot"+name+"4.abi0", str(program)], text=True)
        body = [line.split() for line in output.splitlines()[1:] if line.strip()]
        if not body or int(body[0][1], 16) % 64:
            raise ValueError("missing or unaligned function "+name)
        start = next(i+1 for i, ins in enumerate(body) if ins[3] == "BLT")
        end = next(i for i, ins in enumerate(body) if ins[3] == "ADDS")
        if int(body[start][1], 16) % 64 != 36:
            raise ValueError("loop alignment "+name)
        runs[name] = [x[2] for x in body[start:end]]
    _, renamed, staged, paired, ahead = runs.values()
    if [len(x) for x in runs.values()] != [38, 38, 38, 36, 72]:
        raise ValueError("unexpected group sizes")
    if Counter(renamed) != Counter(staged) or renamed == staged:
        raise ValueError("schedule is not a pure permutation")
    if paired[2:-1] != staged[4:-1]:
        raise ValueError("the paired variant changed more than the loads and branch distance")
    # In Ahead the first four instructions load/check the first group,
    # the final 32 drain it. Together they replace one ordinary iteration.
    # The prologue exits on LT and the inner loop repeats on GE.
    if (ahead[:3] != paired[:2]+paired[34:35] or ahead[40:] != paired[2:34]
            or Counter(ahead[4:40]) != Counter(paired)):
        raise ValueError("lookahead changed the payload")
    for name, ops in runs.items():
        digest = hashlib.sha256(bytes.fromhex("".join(sorted(ops)))).hexdigest()
        print(f"{name:8}  {len(ops):2} words  sorted_opcodes_sha256={digest}")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("program")
    audit(p.parse_args().program)
