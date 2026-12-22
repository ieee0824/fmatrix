"""Reproduce a rejected counter-overflow trial. Never report a speed ratio."""
from contextlib import redirect_stdout,redirect_stderr
import io
from wm_trial import EXPERIMENTS
from audit import need


def rejected():
    trial=EXPERIMENTS["six"]
    try:
        with redirect_stdout(io.StringIO()),redirect_stderr(io.StringIO()):
            trial.audit()
    except ValueError as exc:
        need(str(exc)=="invalid CPU, PMU overflow or drift","unrelated failure")
    else:
        raise AssertionError("overflow must fail the normal audit")
    # Enumerate all bad readings. A wrapped counter cannot be used in the
    # frequency gate. Do not unwrap it or use the run in any comparison.
    timed=[r for r in trial.records("samples") if int(r["round"])>=0]
    bad=[r for r in timed if r["overflow"]!="0"]
    need(len(timed)==48 and [r["round"] for r in bad]==list(map(str,range(6))),"bad row count")
    for r in timed:
        if r["overflow"]=="0":
            trial.pmu(r)
        else:
            need(r["profile"]=="w6-16/linear" and r["overflow"]=="1024" and
                 int(r["device_us"])*693>2**32, "different reason for rejection")
    print("REJECTED wm-six: all six w6-16/linear intervals exceed one 32-bit cycle count.")
    print("No ratios. Replacements are wm-six32 (all profiles) and wm-six64 (direct only).")


if __name__=="__main__":
    rejected()
