"""The committed iOS shortcut is signed, current with its source and far from certificate expiry."""
import plistlib
import struct
import subprocess
import unittest

import ios_shortcut

RENEWAL_SECONDS = 60 * 24 * 60 * 60


class IOSShortcutTests(unittest.TestCase):
    def test_signed_file_matches_its_source(self):
        self.assertEqual(ios_shortcut.CHECKSUMS.read_text(), ios_shortcut.checksums(), "run `make ios-shortcut` on macOS")

    def test_import_asks_for_the_empty_address_and_key(self):
        workflow = plistlib.loads(ios_shortcut.source())
        questions = workflow["WFWorkflowImportQuestions"]
        self.assertEqual(len(questions), 2)
        for question in questions:
            target = workflow["WFWorkflowActions"][question["ActionIndex"]]["WFWorkflowActionParameters"]
            self.assertEqual(target[question["ParameterKey"]], "")

    def test_signing_certificate_is_not_about_to_expire(self):
        data = ios_shortcut.SIGNED.read_bytes()
        self.assertEqual(data[:4], b"AEA1")
        length, = struct.unpack("<I", data[8:12])
        certificate = plistlib.loads(data[12:12 + length])["SigningCertificateChain"][0]
        check = subprocess.run(["openssl", "x509", "-inform", "DER", "-noout", "-checkend", str(RENEWAL_SECONDS)],
                               input=certificate, capture_output=True)
        self.assertEqual(check.returncode, 0, "run `make ios-shortcut` on macOS to renew the signature")


if __name__ == "__main__":
    unittest.main()
