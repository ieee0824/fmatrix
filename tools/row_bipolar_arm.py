"""Recheck every full-support matrix in original and reversed input order."""
from functools import partial

from row_narrow_arm import jobs_for as roster, verify as audit, read, output, run, measure, shape
from row_narrow_plan import BIPOLAR as ROOT, SIGNS as NAMES

jobs_for = partial(roster,family="bipolar")
verify = partial(audit,family="bipolar")


if __name__=="__main__":
    run("bipolar",__doc__)
