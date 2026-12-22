"""Compare Go-generated exact products in an isolated QEMU raspi0."""
import csv
from pathlib import Path
import select
import struct
import subprocess
import sys
import time
import zlib


def main():
    out = Path(sys.argv[1])
    raw = (out / "data.bin").read_bytes()
    magic, size, count = struct.unpack_from("<3I", raw)
    segmented = magic == 0x31534d51
    corners = magic == 0x31434d51
    if not (corners or segmented or magic == 0x31524d51) or size != len(raw):
        raise ValueError("bad fixture file")
    args = ["qemu-system-arm", "-M", "raspi0", "-accel", "tcg,thread=single",
            "-icount", "shift=3,align=off,sleep=off", "-display", "none",
            "-serial", "stdio", "-monitor", "none", "-nic", "none",
            "-bios", str(out/"check.img"), "-device",
            f"loader,file={out/'data.bin'},addr=0x02000000,force-raw=on"]
    rows = []
    elements = fast = 0
    with subprocess.Popen(args, stdin=subprocess.DEVNULL,
                          stdout=subprocess.PIPE, bufsize=0) as proc:
        try:
            deadline = time.monotonic() + 90

            def words(n):
                data = bytearray()
                while len(data) < n*4:
                    left = max(0, deadline-time.monotonic())
                    if not select.select([proc.stdout], [], [], left)[0]:
                        raise TimeoutError(f"guest stopped at case {len(rows)+1}")
                    more = proc.stdout.read(n*4-len(data))
                    if not more:
                        raise EOFError("guest exited before sending results")
                    data.extend(more)
                return struct.unpack(f"<{n}I", data)

            if words(2) != (magic, count):
                raise ValueError("wrong guest header")
            pos = 12
            for i in range(count):
                length, output = struct.unpack_from("<2I", raw, pos)
                if corners:
                    record = raw[pos+8:pos+8+length]
                    signature,m,k,n,za,zb = struct.unpack_from("<6I", record)
                    crc, = struct.unpack_from("<I", record, length-4)
                    if (signature != 0x31434d46 or crc != zlib.crc32(record[:-4])
                            or length != 28+16*(za+zb) or output != m*n*8):
                        raise ValueError(f"invalid corner case {i+1}")
                    result = words(7)
                    if result != (i+1,m,k,n,za,zb,0):
                        raise AssertionError(f"case {i+1} failed: {result}")
                    rows.append((i+1,m,k,n,za,zb,length,16*n,m*n))
                    elements += m*n
                    pos += 8+length+output
                    continue
                if segmented:
                    record = raw[pos+8:pos+8+length]
                    signature,m,k,b = struct.unpack_from("<4I", record)
                    crc, = struct.unpack_from("<I", record, length-4)
                    if (signature != 0x31534d46 or crc != zlib.crc32(record[:-4])
                            or length != 20 + ((m+7)//8)*4*((k+15)&~15) + 32*b):
                        raise ValueError(f"invalid FMS1 at case {i+1}")
                    result = words(6)
                    if result != (i+1,m,k,b,output,0):
                        raise AssertionError(f"case {i+1} failed: {result}")
                    rows.append((i+1,m,k,b,output,length,m*output))
                    elements += m*output
                    pos += 8+length+output*(((k+3)&~3)+4*m)
                    continue
                tag,m,k,n,za,zb,order = struct.unpack_from("<7I", raw, pos+8)
                result = words(9)
                if tag != 0x31524d46 or result[:5] != (i+1,m,k,n,order):
                    raise ValueError(f"record {i+1} header mismatch: {result}")
                _,_,_,_,_,runs,plain_us,runs_us,bad = result
                if bad:
                    raise AssertionError(f"case {i+1} failed at output {bad-1}")
                elements += m*n
                fast += runs
                rows.append((i+1,m,k,n,order,za,zb,length,runs,plain_us,runs_us))
                pos += 8+length+output
            if words(1) != (0x314b4f51,) or pos != len(raw):
                raise ValueError("incomplete validation")
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
    outcsv = csv.writer(sys.stdout, lineterminator="\n")
    if corners:
        print(f"{count} corner products verified, {elements} outputs", file=sys.stderr)
        outcsv.writerow(("case","m","k","n","left_count","right_count",
                         "file_bytes","work_bytes","checked"))
        outcsv.writerows(rows)
        return
    if segmented:
        print(f"{count} FMS1 matrices verified, {elements} outputs", file=sys.stderr)
        outcsv.writerow(("case","m","k","segments","vectors","file_bytes","checked"))
        outcsv.writerows(rows)
        return
    print(f"{count} simple and {fast} run products verified, {elements} primary outputs", file=sys.stderr)
    outcsv.writerow(("case","m","k","n","order_flags","left_nnz","right_nnz",
                     "file_bytes","runs_checked","simple_virtual_us","runs_virtual_us"))
    outcsv.writerows(rows)


if __name__ == "__main__":
    main()
