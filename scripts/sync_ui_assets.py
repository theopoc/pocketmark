"""Sync extension assets with the embedded UI. Rendering updated PNGs requires rsvg-convert."""
import argparse
import hashlib
from pathlib import Path
import struct
import subprocess

ROOT = Path(__file__).resolve().parents[1]
FILES = ("name-limit.js", "theme-switch.js", "icon.svg")
ICON_SIZES = (16, 24, 32, 48, 128)
FAVICON_SIZES = (16, 32, 48)
TOUCH_ICON_SIZE = 180


def render_png(svg, size):
    try:
        return subprocess.run(["rsvg-convert", "--width", str(size), "--height", str(size)],
                              input=svg, capture_output=True, check=True).stdout
    except FileNotFoundError:
        raise SystemExit("Install librsvg (rsvg-convert) to regenerate PNG icons.") from None
    except subprocess.CalledProcessError as error:
        raise SystemExit(f"rsvg-convert failed: {error.stderr.decode(errors='replace').strip()}") from None


def ico(images):
    """Pack PNG images into one ICO file; every current browser reads PNG entries."""
    header = struct.pack("<HHH", 0, 1, len(images))
    offset = len(header) + 16 * len(images)
    entries = b""
    for size, png in images:
        entries += struct.pack("<BBBBHHII", size % 256, size % 256, 0, 0, 1, 32, len(png), offset)
        offset += len(png)
    return header + entries + b"".join(png for _, png in images)


def sync_chrome_icons(write):
    source = ROOT / "internal/webui/static/icon.svg"
    extension = ROOT / "extension"
    icons = [extension / f"icon-{size}.png" for size in ICON_SIZES]
    checksums = extension / "icons.sha256"

    def hashes():
        return "".join(f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n"
                       for path in [source, *icons])

    if all(path.is_file() for path in icons) and checksums.is_file() and checksums.read_text() == hashes():
        return True
    if not write:
        return False
    svg = source.read_bytes()
    for size, icon in zip(ICON_SIZES, icons):
        icon.write_bytes(render_png(svg, size))
    checksums.write_text(hashes())
    return True


def sync_web_icons(write):
    """Render /favicon.ico for clients that ignore SVG icons, and the iOS home-screen icon."""
    static = ROOT / "internal/webui/static"
    source = static / "icon.svg"
    favicon = static / "favicon.ico"
    touch = static / "apple-touch-icon.png"
    checksums = ROOT / "internal/webui/icons.sha256"

    def hashes():
        return "".join(f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n"
                       for path in [source, favicon, touch])

    if favicon.is_file() and touch.is_file() and checksums.is_file() and checksums.read_text() == hashes():
        return True
    if not write:
        return False
    svg = source.read_bytes()
    favicon.write_bytes(ico([(size, render_png(svg, size)) for size in FAVICON_SIZES]))
    # iOS rounds the corners itself and fills transparency with black, so draw a full square.
    square = svg.replace(b' rx="42"', b"", 1)
    if square == svg:
        raise SystemExit("icon.svg no longer has the expected rx=\"42\" corner radius; update sync_web_icons.")
    touch.write_bytes(render_png(square, TOUCH_ICON_SIZE))
    checksums.write_text(hashes())
    return True


def sync(write=False):
    stale = []
    for name in FILES:
        source = (ROOT / "internal/webui/static" / name).read_bytes()
        target = ROOT / "extension" / name
        if not target.exists() or target.read_bytes() != source:
            if write:
                target.write_bytes(source)
            else:
                stale.append(name)
    if not sync_chrome_icons(write):
        stale.append("Chrome PNG icons")
    if not sync_web_icons(write):
        stale.append("favicon.ico and apple-touch-icon.png")
    if stale:
        raise SystemExit("Shared UI assets differ: " + ", ".join(stale) + "; run python3 scripts/sync_ui_assets.py --write")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--write", action="store_true")
    sync(parser.parse_args().write)
