"""Simulate upgrading the deployed recovery monitor and exact prior binaries.

The build artifacts are local and excluded from Git. Uses only a temporary
card image. The actual SD and USB port are never opened.
"""
from pathlib import Path
from tempfile import TemporaryDirectory
from zlib import crc32
from struct import unpack_from
import sys

from replay import slot_image
from virtual import board, makecard
from emulate import first, spc


def read_slot(image, number, generation, data):
    off = (first + (1 + number * 64) * spc) * 512
    with image.open("rb") as f:
        f.seek(off+512)
        header = f.read(512)
        assert unpack_from("<5I", header) == (0x31414D46, generation, len(data),
                                             crc32(data), crc32(header[:16]))
        assert f.read(len(data)) == data


def replay(version):
    monitor = "build/fmrecov.img"
    before = Path("build/app-v14.bin").read_bytes()
    old = Path("build/app-v2.bin").read_bytes()
    proposed = Path(f"build/app-v{version}.bin")
    target = proposed.read_bytes()
    assert Path(monitor).stat().st_size == 37751
    assert (len(before), crc32(before)) == (23216, 0x7AAB9466)
    assert (len(old), crc32(old)) == (5456, 0xDFF3A4F9)
    state = f"slot=1 generation=4 app={len(target)} CRC={crc32(target):08x} sd_error=00000000"
    prior = "slot=0 generation=3 app=23216 CRC=7aab9466 sd_error=00000000"
    client = f"build/fmctl-v{version}"

    def verify(run, status, v):
        result = run("check")
        assert status in result.stderr and result.stdout.count(f"app={v} ") == 4
        print(f"verified v{v}, {status}, 4 products matched", flush=True)

    with TemporaryDirectory() as folder:
        image = Path(folder) / "test.img"
        makecard(image)
        slot_image(image, 0, 3, before)
        if version in (28, 29, 30, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44):
            # A private clone of the current generation 5/4 layout. The
            # recovery monitor itself stays on the original v14 release.
            stable = Path("build/app-v27.bin").read_bytes()
            backup = Path("build/app-v25.bin").read_bytes()
            assert (len(stable), crc32(stable)) == (52152, 0x04413BC8)
            assert (len(backup), crc32(backup)) == (48915, 0xD91973DB)
            slot_image(image, 0, 5, stable)
            slot_image(image, 1, 4, backup)
            saved = "slot=0 generation=5 app=52152 CRC=04413bc8 sd_error=00000000"
            temporary = state.replace("slot=1 generation=4","slot=0 generation=5")
            committed = state.replace("slot=1 generation=4","slot=1 generation=6")
            with board(image, monitor, client) as run:
                verify(run, saved, 27)
                run("-image", proposed, "ram")
                verify(run, temporary, version)
                run("-image", "build/app-v27.bin", "ram")
                verify(run, saved, 27)
            read_slot(image, 0, 5, stable)
            read_slot(image, 1, 4, backup)
            with board(image, monitor, client) as run:
                verify(run, saved, 27)
                run("-image", proposed, "install")
                verify(run, committed, version)
            read_slot(image, 0, 5, stable)
            read_slot(image, 1, 6, target)
            with board(image, monitor, client) as run:
                verify(run, committed, version)
            slot_image(image, 1, 6, target, corrupted=True)
            with board(image, monitor, client) as run:
                verify(run, saved, 27)
            read_slot(image, 0, 5, stable)
            print("PASS QEMU RAM-only rollback, alternate slot commit, generation 6 cold boot and v27 fallback")
            return
        if version > 30:
            raise ValueError("add the current deployed slot layout before replaying a later update")
        if version >= 26:
            # This is the layout of the physical card after the v25 install.
            # Run the candidate from RAM, then reload v25 without touching
            # either slot. Also boot the unchanged virtual card afresh.
            stable = Path("build/app-v25.bin").read_bytes()
            assert (len(stable), crc32(stable)) == (48915, 0xD91973DB)
            slot_image(image, 1, 4, stable)
            saved = "slot=1 generation=4 app=48915 CRC=d91973db sd_error=00000000"
            with board(image, monitor, client) as run:
                verify(run, saved, 25)
                run("-image", proposed, "ram")
                verify(run, state, version)
                run("-image", "build/app-v25.bin", "ram")
                verify(run, saved, 25)
            read_slot(image, 0, 3, before)
            read_slot(image, 1, 4, stable)
            with board(image, monitor, client) as run:
                verify(run, saved, 25)
            print("PASS QEMU recovery monitor, v25 on SD, candidate in RAM, v25 restored and cold booted")
            if version >= 27:
                # The monitor must select the new signed-off candidate
                # from the other application file after a virtual boot.
                committed = state.replace("slot=1 generation=4", "slot=0 generation=5")
                with board(image, monitor, client) as run:
                    verify(run, saved, 25)
                    run("-image", proposed, "install")
                    verify(run, committed, version)
                read_slot(image, 0, 5, target)
                read_slot(image, 1, 4, stable)
                with board(image, monitor, client) as run:
                    verify(run, committed, version)
                slot_image(image, 0, 5, target, corrupted=True)
                with board(image, monitor, client) as run:
                    verify(run, saved, 25)
                read_slot(image, 1, 4, stable)
                print("PASS QEMU alternate slot commit, generation 5 cold boot and v25 fallback")
            return
        slot_image(image, 1, 2, old)
        with board(image, monitor, client) as run:
            verify(run, prior, 14)
            run("-image", proposed, "ram")
            verify(run, state.replace("slot=1 generation=4", "slot=0 generation=3"), version)
        read_slot(image, 0, 3, before)
        read_slot(image, 1, 2, old)
        with board(image, monitor, client) as run:
            verify(run, prior, 14)
            run("-image", proposed, "install")
            verify(run, state, version)
        read_slot(image, 0, 3, before)
        read_slot(image, 1, 4, target)
        with board(image, monitor, client) as run:
            verify(run, state, version)
        slot_image(image, 1, 4, target, corrupted=True)
        with board(image, monitor, client) as run:
            verify(run, prior, 14)
        print("PASS QEMU recovery monitor, RAM-only rollback, SD commit, cold boot, damaged SD slot fallback")


if __name__ == "__main__":
    replay(int(sys.argv[1]))
