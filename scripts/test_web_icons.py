"""The committed favicon.ico and apple-touch-icon.png are well-formed renders of the mark."""
from pathlib import Path
import struct
import unittest

STATIC = Path(__file__).resolve().parents[1] / "internal/webui/static"


def png_size(data):
    assert data[:8] == b"\x89PNG\r\n\x1a\n" and data[12:16] == b"IHDR"
    return struct.unpack(">II", data[16:24])


class WebIconTests(unittest.TestCase):
    def test_favicon_holds_png_entries_for_each_size(self):
        data = (STATIC / "favicon.ico").read_bytes()
        reserved, kind, count = struct.unpack("<HHH", data[:6])
        self.assertEqual((reserved, kind, count), (0, 1, 3))
        sizes = []
        for index in range(count):
            width, height, _, _, _, _, length, offset = struct.unpack("<BBBBHHII", data[6 + 16 * index:22 + 16 * index])
            self.assertEqual(png_size(data[offset:offset + length]), (width, height))
            sizes.append(width)
        self.assertEqual(sizes, [16, 32, 48])
        self.assertEqual(offset + length, len(data))

    def test_touch_icon_is_180px(self):
        self.assertEqual(png_size((STATIC / "apple-touch-icon.png").read_bytes()), (180, 180))


if __name__ == "__main__":
    unittest.main()
