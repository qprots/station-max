#!/usr/bin/env python3
"""Build patched ServicesIosdk.apk for Charlotte (station-ledd) display mode.

Stock APK is not modified. The only binary change is in
lib/arm64-v8a/libquasar_daemons.so (stored uncompressed in the APK):

  file/VA 0x458c900 inside FramebufferLedController::initFramebuffer:
    mov w4, #1     (flags = MAP_SHARED)
    -> mov w4, #0x22 (flags = MAP_PRIVATE | MAP_ANONYMOUS)

The Android process still opens /dev/graphics/fb4 and fb5 (so yandexstation_2
plugin attaches, including VolumeCapability and device state reporting), but
its LED mmap is private anonymous RAM, so stock Alice cannot draw over
station-ledd's real LED framebuffers. The zip entry CRC32 is updated so the
APK remains a valid zip; the old APK signature block is not used at runtime
for this system app (mounted over the stock path after boot).

Usage: ./patch-servicesiosdk.py /tmp/ServicesIosdk.apk /data/adb/ServicesIosdk.patched.apk
"""
import struct
import sys
import zipfile
import zlib

ENTRY = "lib/arm64-v8a/libquasar_daemons.so"
PATCH_VA = 0x458C900
OLD_INSN = 0x52800024  # mov w4, #1
NEW_INSN = 0x52800444  # mov w4, #0x22


def main() -> int:
    if len(sys.argv) != 3:
        print(f"usage: {sys.argv[0]} STOCK_APK PATCHED_APK", file=sys.stderr)
        return 2
    src, dst = sys.argv[1], sys.argv[2]
    with zipfile.ZipFile(src) as z:
        info = z.getinfo(ENTRY)
        if info.compress_type != zipfile.ZIP_STORED:
            raise SystemExit("entry is not stored uncompressed; adapt patcher")
        data = open(src, "rb").read()
        ho = info.header_offset
        if data[ho : ho + 4] != b"PK\x03\x04":
            raise SystemExit("bad local header")
        fnlen, extralen = struct.unpack_from("<HH", data, ho + 26)
        data_off = ho + 30 + fnlen + extralen
        if data[data_off : data_off + 4] != b"\x7fELF":
            raise SystemExit("unexpected entry payload")
        off = data_off + PATCH_VA
        cur = struct.unpack_from("<I", data, off)[0]
        if cur != OLD_INSN:
            raise SystemExit(f"unexpected instruction at {PATCH_VA:#x}: {cur:#x}")
        out = bytearray(data)
        struct.pack_into("<I", out, off, NEW_INSN)
        lib_size = info.file_size
        newcrc = zlib.crc32(bytes(out[data_off : data_off + lib_size])) & 0xFFFFFFFF
        struct.pack_into("<I", out, ho + 14, newcrc)
        # central directory entry
        pos = z.start_dir
        central = None
        while pos < len(out) and out[pos : pos + 4] == b"PK\x01\x02":
            nlen, elen, clen = struct.unpack_from("<HHH", out, pos + 28)
            if out[pos + 46 : pos + 46 + nlen] == ENTRY.encode():
                central = pos
                break
            pos += 46 + nlen + elen + clen
        if central is None:
            raise SystemExit("central directory entry not found")
        struct.pack_into("<I", out, central + 16, newcrc)
        with open(dst, "wb") as f:
            f.write(out)
    print(f"wrote {dst} ({len(out)} bytes), lib crc={newcrc:#x}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
