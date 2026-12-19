"""scripts/dev_env.sh hands out port slots: busy blocks are skipped, registered worktrees are capped."""
from pathlib import Path
import os
import socket
import subprocess
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parent / "dev_env.sh"


class DevEnvSlotTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.other = Path(self.tmp.name).resolve()
        self.repo = self.other / "repo"
        # Under a git hook GIT_DIR would point the script at the real checkout and its registry.
        self.environ = {key: value for key, value in os.environ.items() if not key.startswith("GIT_")}
        subprocess.run(["git", "init", "-q", str(self.repo)], check=True, env=self.environ)
        self.registry = self.repo / ".git/pocketmark-dev-slots"
        # A listener the test owns stands in for launchd's 8021: slot 0 starts on its block.
        while True:
            self.listener = socket.socket()
            self.addCleanup(self.listener.close)
            self.listener.bind(("127.0.0.1", 0))
            if self.listener.getsockname()[1] < 65000:  # leave room for later slots
                break
        self.listener.listen()
        self.base = self.listener.getsockname()[1] // 10 * 10

    def init(self, slots):
        environ = {**self.environ, "POCKETMARK_DEV_PORT_BASE": str(self.base), "POCKETMARK_DEV_SLOTS": str(slots)}
        return subprocess.run([str(SCRIPT), "init"], cwd=self.repo, env=environ, capture_output=True, text=True)

    def slot(self, result):
        self.assertEqual(result.returncode, 0, result.stderr)
        values = dict(line.split("=", 1) for line in result.stdout.splitlines())
        self.assertEqual(values["POCKETMARK_DEV_PORT"], str(self.base + 10 * int(values["POCKETMARK_DEV_SLOT"])))
        return int(values["POCKETMARK_DEV_SLOT"])

    def test_busy_block_is_skipped_without_using_up_a_slot(self):
        self.registry.write_text(f"1\t{self.other}\n")
        slot = self.slot(self.init(slots=2))
        self.assertGreaterEqual(slot, 2)
        self.assertEqual(self.registry.read_text(), f"1\t{self.other}\n{slot}\t{self.repo}\n")
        self.assertEqual(self.slot(self.init(slots=2)), slot)

    def test_cap_counts_registered_worktrees(self):
        self.registry.write_text(f"5\t{self.other}\n")
        result = self.init(slots=1)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("all 1 slots taken", result.stderr)
        self.assertEqual(self.registry.read_text(), f"5\t{self.other}\n")


if __name__ == "__main__":
    unittest.main()
