"""Linux entry-point acceptance using only temporary synthetic state."""

import json
import pathlib
import socket
import subprocess
import sys
import tempfile
import time
import urllib.request

binary = str(pathlib.Path(sys.argv[1]).resolve())

with tempfile.TemporaryDirectory(prefix="mc13-") as directory:
    base = pathlib.Path(directory)
    root = base / "state"
    a, b, bad = (base / name for name in ("a.json", "b.json", "bad.json"))

    def snapshot(name):
        return {
            "version": "1",
            "synthetic": True,
            "projects": [{"id": name.lower(), "name": "Synthetic " + name}],
            "evidence": [],
            "reviews": [],
            "tasks": [],
        }

    a.write_text(json.dumps(snapshot("A")))
    b.write_text(json.dumps(snapshot("B")))
    bad.write_text("{")

    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        port = listener.getsockname()[1]
    addr = f"127.0.0.1:{port}"

    def run(action, *args, expect=True):
        result = subprocess.run(
            [binary, "local", action, "--state-dir", str(root), *args],
            capture_output=True, text=True, timeout=15,
        )
        assert (result.returncode == 0) == expect, (action, result.stderr)
        return result.stdout

    def view(refresh=False):
        url = "http://" + addr + "/api/view" + ("?refresh=1" if refresh else "")
        with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(url, timeout=3) as response:
            return json.load(response)

    run("init", "--snapshot", str(a), "--addr", addr)
    pin = json.loads((root / "config.json").read_text())["binary_sha256"]
    try:
        assert json.loads(run("status"))["state"] == "stopped"
        assert json.loads(run("start"))["binary_sha256"] == pin
        assert json.loads(run("start"))["state"] == "running"
        assert view()["snapshot"]["projects"][0]["id"] == "a"
        original = (root / "snapshot.json").read_bytes()
        run("replace", "--snapshot", str(bad), expect=False)
        assert (root / "snapshot.json").read_bytes() == original
        assert not (root / "snapshot.previous.json").exists()
        run("replace", "--snapshot", str(b))
        time.sleep(1.15)
        assert view(True)["snapshot"]["projects"][0]["id"] == "b"
        run("rollback")
        time.sleep(1.15)
        assert view(True)["snapshot"]["projects"][0]["id"] == "a"
        assert json.loads(run("stop"))["state"] == "stopped"
        try:
            view()
            raise AssertionError("dashboard still reachable after stop")
        except OSError:
            pass
        assert json.loads(run("start"))["binary_sha256"] == pin
        assert view()["snapshot"]["projects"][0]["id"] == "a"
        print("PASS: pinned init, start/status, validation, replacement, rollback, stop/restart")
    finally:
        if root.exists():
            run("stop")
