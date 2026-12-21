"""Run fmctl against a private emulated Pi Zero. No USB or real SD access."""
from contextlib import contextmanager
import os
from pathlib import Path
import select
import subprocess
import sys
from tempfile import TemporaryDirectory
import tty

from emulate import makecard


@contextmanager
def board(image, bios="build/fmatrix.img", client="build/fmctl"):
    master, slave = os.openpty()
    try:
        tty.setraw(slave)
        args = ["qemu-system-arm", "-M", "raspi0", "-display", "none",
                "-serial", "stdio", "-monitor", "none", "-nic", "none",
                "-bios", bios, "-drive", f"file={image},if=sd,format=raw"]
        with subprocess.Popen(args, stdin=master, stdout=master, stderr=subprocess.PIPE) as p:
            try:
                line = b""
                while not line.endswith(b"READY\r\n"):
                    if len(line) > 1024 or not select.select([slave], [], [], 12)[0]:
                        raise RuntimeError(f"virtual board failed to boot: {line[-100:]!r}")
                    line += os.read(slave, 80)
                if b"APP OK" not in line:
                    raise RuntimeError(f"virtual SD slot not loaded: {line!r}")

                def run(*options, timeout=120):
                    if p.poll() is not None:
                        raise RuntimeError("virtual board stopped")
                    # Never allow a CLI option to select a different port.
                    for x in options:
                        if str(x).lstrip("-").split("=")[0] in {"port", "pmu"}:
                            raise ValueError("virtual board requires its own port and no PMU")
                    r = subprocess.run([client, "-port", os.ttyname(slave), *options],
                                       capture_output=True, timeout=timeout, text=True)
                    if r.returncode or "USB=0" not in r.stderr or "SD=1" not in r.stderr:
                        raise RuntimeError(f"fmctl {options}: {r.stderr[:800]}")
                    return r

                yield run
            finally:
                if p.poll() is None:
                    p.terminate()
                try:
                    _, log = p.communicate(timeout=5)
                except subprocess.TimeoutExpired:
                    p.kill()
                    _, log = p.communicate()
                if p.returncode not in (0, -15):
                    print(log.decode(errors="replace")[-500:], file=sys.stderr)
    finally:
        os.close(master)
        os.close(slave)


if __name__ == "__main__":
    options = sys.argv[1:] or ["check"]
    if options[-1] not in {"check", "status", "mul"}:
        sys.exit("usage: python3 tools/virtual.py [fmctl options] check | status | mul")
    print("QEMU raspi0, virtual SD + UART. Timing is not a hardware measurement.", file=sys.stderr)
    with TemporaryDirectory() as folder:
        img = Path(folder) / "test.img"
        makecard(img)
        with board(img) as run:
            result = run(*options)
            print(result.stderr, end="", file=sys.stderr)
            print(result.stdout, end="")
