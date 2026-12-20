"""Check a committed Linux PR diff from the repository root."""
import json
import re
import subprocess
import sys
from pathlib import PurePosixPath


TEST_NAME = re.compile(
    r"(_test\.go|\.test\.[cm]?[jt]sx?|\.spec\.[cm]?[jt]sx?|_test\.py|-smoke\.py)$|^test_.*\.py$"
)
GO_SKIP = rb"\.(?:\s|//[^\n]*\n|/\*.*?\*/)*Skip(?:Now|f)?\b"
JS_SKIP = rb"\.(?:\s|//[^\n]*\n|/\*.*?\*/)*(?:skip|todo)\s*\(|\b(?:skip|todo)\s*:\s*true\b"
PY_SKIP = (rb"\b(?:skipTest|skipIf|skipUnless)\s*\(|@(?:unittest\.)?skip\s*\("
           rb"|\bpytest\.skip\s*\(|@pytest\.mark\.skip(?=[ \t]*(?:\(|#|\r?\n|$))")


def git(*args):
    return subprocess.check_output(["git", *args])


def dependencies(name, blob):
    if name == "go.mod":
        data = subprocess.check_output(["go", "mod", "edit", "-json", "/dev/stdin"], input=blob)
        return {item["Path"] for item in json.loads(data)["Require"] or []}
    manifest = json.loads(blob)
    return {
        f"{field}:{dep}"
        for field in ("dependencies", "devDependencies", "optionalDependencies", "peerDependencies")
        for dep in manifest.get(field, {})
    }


def added_skip(source, patch, selector):
    # A selector can span lines, including unchanged context outside the hunk.
    added = set()
    for start, count in re.findall(rb"^@@ -[0-9,]+ \+(\d+)(?:,(\d+))? @@", patch, re.M):
        added.update(range(int(start), int(start) + int(count or 1)))
    for match in re.finditer(selector, source, re.S):
        start = 1 + source.count(b"\n", 0, match.start())
        if any(i in added for i in range(start, start + match[0].count(b"\n") + 1)):
            return True
    return False


def check(base, head):
    def read(rev, path):
        return git("show", f"{rev}:{path}")

    markers = ".github/diff-approvals"
    approvals = read(base, markers).splitlines() if git("ls-tree", base, markers) else []
    failures = []
    raw = git("diff", "--raw", "--no-abbrev", "--no-renames", "-z", base, head)
    entries = iter(raw.rstrip(b"\0").split(b"\0") if raw else [])
    for info in entries:
        _, after, old, new, status = info.decode().split()
        path = next(entries).decode()
        name = PurePosixPath(path).name

        def flag(rule, detail=""):
            marker = json.dumps([rule, path, old, new, detail])
            if marker.encode() not in approvals:
                failures.append(marker)

        test = TEST_NAME.search(name)
        if test and status in ("D", "T"):
            flag("delete")
        if status == "D" or after == "160000":
            continue
        if name in ("go.mod", "package.json"):
            prior = dependencies(name, read(base, path)) if status == "M" else set()
            for dep in sorted(dependencies(name, read(head, path)) - prior):
                flag("require", dep)
        selector = GO_SKIP if name.endswith(".go") else None
        if test and not selector:
            selector = PY_SKIP if name.endswith(".py") else JS_SKIP
        if selector:
            patch = git("diff", "--no-ext-diff", "--no-textconv", "--no-renames",
                        "--text", "-U0", base, head, "--", ":(literal)" + path)
            if added_skip(read(head, path), patch, selector):
                flag("skip")
    return sorted(set(failures))


if __name__ == "__main__":
    errors = check(*sys.argv[1:])
    for error in errors:
        print("diff guard rejected", error)
    sys.exit(bool(errors))
