"""Reproduce the deployed monitor and slot layout on a temporary virtual SD."""
from pathlib import Path
from tempfile import TemporaryDirectory
from zlib import crc32

from emulate import boot, first, makecard, spc, words


def slot_image(image, number, generation, payload, corrupted=False):
    # Cluster 2 holds the root directory. Slots start in clusters 3 and 67.
    offset = (first + (1 + number * 64) * spc) * 512
    metadata = words(0x31414D46, generation, len(payload), crc32(payload))
    with image.open("r+b") as f:
        f.seek(offset)
        assert f.read(8) == words(0x31534D46, number)
        f.seek(offset + 512)
        f.write(metadata + words(crc32(metadata)))
        f.seek(offset + 1024)
        f.write(payload)
        if corrupted:
            f.seek(offset + 1024 + 8)
            f.write(bytes([payload[8] ^ 1]))


if __name__ == "__main__":
    monitor = "build/fmatrix-sd-v1.img"
    previous = Path("build/app-v2.bin").read_bytes()
    current = Path("build/app-v14.bin").read_bytes()
    assert len(Path(monitor).read_bytes()) == 16832
    assert (len(previous), crc32(previous)) == (5456, 0xDFF3A4F9)
    assert (len(current), crc32(current)) == (23216, 0x7AAB9466)
    with TemporaryDirectory() as folder:
        image = Path(folder) / "test.img"
        makecard(image)
        slot_image(image, 0, 3, current)
        slot_image(image, 1, 2, previous)
        boot(image, 3, False, monitor, (0, current))
        slot_image(image, 0, 3, current, corrupted=True)
        boot(image, 2, False, monitor, (1, previous))
        print("PASS original monitor, gen 3 app v14, damaged slot fallback to gen 2 app v2")
