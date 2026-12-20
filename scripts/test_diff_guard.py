import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

GUARD = Path(__file__).with_name("diff_guard.py").resolve()
MOD = "module demo\nrequire example.org/old v1.0.0\n"
PACKAGE = '{"dependencies":{"old":"1.0.0"}}'


class Guard(unittest.TestCase):
    def setUp(self):
        self.env = {key: value for key, value in os.environ.items() if not key.startswith("GIT_")}
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.git("init", "-q")
        self.commit({"a_test.go": "package demo", "go.mod": MOD, "note": "typo",
                     "frontend/package.json": PACKAGE,
                     "tests/check.test.cjs": 'test("ok", () => {});',
                     "tests/local-smoke.py": "pass"})

    def git(self, *args):
        return subprocess.check_output(["git", "-c", "user.name=Fixture",
                                        "-c", "user.email=test@example.org", *args],
                                       cwd=self.root, env=self.env).decode().strip()

    def commit(self, changes):
        for name, content in changes.items():
            path = self.root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            if content is None:
                path.unlink()
            else:
                path.write_text(content)
        self.git("add", "-A")
        self.git("commit", "-qm", "fixture")
        return self.git("rev-parse", "HEAD")

    def verify(self, changes, rule=None, detail=None):
        head = self.commit(changes)
        run = subprocess.run([sys.executable, GUARD, head + "^", head], cwd=self.root,
                             env=self.env, capture_output=True, text=True)
        self.assertEqual(run.returncode, int(bool(rule)), run.stderr + run.stdout)
        if rule:
            self.assertIn(json.dumps(rule), run.stdout)
        if detail:
            self.assertIn(json.dumps(detail), run.stdout)

    def test_guard(self):
        self.verify({"note": "fixed", "new_test.go": "func TestOK(t *testing.T) {}",
                     "go.mod": MOD.replace("v1.0.0", "v1.1.0"),
                     "frontend/package.json": PACKAGE.replace("1.0.0", "1.1.0")})
        self.verify({"a_test.go": None}, "delete")
        self.verify({"tests/check.test.cjs": None,
                     "tests/renamed.test.cjs": 'test("ok", () => {});'}, "delete")
        self.verify({"tests/local-smoke.py": None}, "delete")
        self.verify({"x_test.go": 't.\nSkip("later")'}, "skip")
        self.verify({"frontend/tests/check.test.mjs": 'test.skip("not run", () => {});'}, "skip")
        self.verify({"frontend/tests/check.test.mjs": 'test("not run", {skip: true}, () => {});'}, "skip")
        self.verify({"tests/extra-smoke.py": 'case.skip' + 'Test("later")'}, "skip")
        self.verify({"go.mod": MOD + "require example.org/new v1.0.0\n"}, "require", "example.org/new")
        self.verify({"frontend/package.json": '{"devDependencies":{"new":"1.0.0"}}'},
                    "require", "devDependencies:new")

    def test_pytest_skip(self):
        # Assemble fixture tokens without adding literal skip syntax to this test.
        marker = "@pytest.mark." + "skip"
        call = "pytest." + 'skip("bypass")'
        body = "\ndef test_guarded(): pass"
        self.verify({"tests/test_skip_marker.py": marker + body}, "skip")
        self.verify({"tests/test_skip_call.py": call}, "skip")
        self.verify({"tests/test_skip_reason.py": marker + '(reason="bypass")' + body}, "skip")
        self.verify({"tests/test_skip_other.py": marker + "ped_other" + body})

    def test_preexisting_skip_is_not_new(self):
        self.commit({"x_test.go": 't.Skip("existing")\nfunc TestX() {}'})
        self.verify({"x_test.go": 't.Skip("existing")\nfunc TestY() {}'})

    def test_scoped_marker(self):
        path = "a_test.go"
        marker = json.dumps(["delete", path, self.git("rev-parse", "HEAD:" + path), "0" * 40, ""])
        self.verify({".github/diff-approvals": marker, path: None}, "delete")
        self.commit({path: "package demo"})
        self.verify({path: None})
        self.commit({"other_test.go": "package demo"})
        self.verify({"other_test.go": None}, "delete")


if __name__ == "__main__":
    unittest.main()
