"""Manual packages contain only the production allowlist, with the MV3 worker."""
import importlib.util
from html.parser import HTMLParser
import json
from pathlib import Path
import struct
import tempfile
import unittest
import zipfile

SPEC = importlib.util.spec_from_file_location("package_extension", Path(__file__).resolve().parents[1] / "extension/package.py")
PACKAGE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(PACKAGE)


class PopupAssets(HTMLParser):
    def __init__(self):
        super().__init__()
        self.names = set()

    def handle_starttag(self, tag, attributes):
        values = dict(attributes)
        if tag == "script" and values.get("src"):
            self.names.add(values["src"])
        if tag == "img" and values.get("src"):
            self.names.add(values["src"])
        if tag == "link" and values.get("rel") == "stylesheet":
            self.names.add(values["href"])


class ExtensionPackageTests(unittest.TestCase):
    def test_package_is_installable_and_excludes_tests(self):
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "extension.zip"
            PACKAGE.package(output)
            with zipfile.ZipFile(output) as archive:
                self.assertEqual(set(archive.namelist()), set(PACKAGE.FILES))
                manifest = json.loads(archive.read("manifest.json"))
                self.assertIn(manifest["background"]["service_worker"], archive.namelist())
                self.assertEqual(set(manifest["icons"]), {"16", "32", "48", "128"})
                self.assertEqual(set(manifest["action"]["default_icon"]), {"16", "24", "32", "48"})
                for size, path in (*manifest["icons"].items(), *manifest["action"]["default_icon"].items()):
                    icon = archive.read(path)
                    self.assertEqual(icon[:8], b"\x89PNG\r\n\x1a\n")
                    self.assertEqual(struct.unpack(">II", icon[16:24]), (int(size), int(size)))
                self.assertEqual(manifest["permissions"].count("debugger"), 1)
                self.assertIsNone(archive.testzip())
                assets = PopupAssets()
                assets.feed(archive.read("popup.html").decode())
                self.assertTrue(assets.names <= set(archive.namelist()), "popup references unpackaged assets")
            with self.assertRaises(FileExistsError):
                PACKAGE.package(output)
