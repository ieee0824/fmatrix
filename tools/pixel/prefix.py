"""Write prefix commitments only after verifying the full reference dump."""
import argparse
import csv
from hashlib import sha256
from pathlib import Path
import sys

from audit import need


def prefixes(manifest, directory, lengths):
    with manifest.open() as f:
        rows = list(csv.DictReader(f))
    writer = csv.DictWriter(sys.stdout, list(rows[0]), lineterminator="\n")
    writer.writeheader()
    for r in rows:
        payload = (directory / (r["recipe"]+"-%02d.logits"%int(r["doc"]))).read_bytes()
        need(len(payload) == int(r["steps"])*4352*4, "wrong oracle length")
        need(sha256(payload).hexdigest() == r["logits_sha256"], "changed oracle")
        for n in lengths:
            need(0 < n < int(r["steps"]), "prefix length")
            writer.writerow(dict(r, steps=n, logits_sha256=sha256(payload[:n*4352*4]).hexdigest()))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("manifest", type=Path)
    parser.add_argument("directory", type=Path)
    parser.add_argument("lengths", nargs="+", type=int)
    args = parser.parse_args()
    prefixes(args.manifest, args.directory, args.lengths)
