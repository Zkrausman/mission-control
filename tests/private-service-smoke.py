"""Synthetic Linux service acceptance. Never installs or starts a system unit."""

import json
import os
from pathlib import Path
import pwd
import re
import signal
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request


binary = str(Path(sys.argv[1]).resolve())
unit_template = (Path(__file__).resolve().parents[1] / "deploy/systemd/mission-control.service.example").read_text()


def report(number):
    return json.dumps({
        "id": f"fr-{number:08x}", "created_at": "2026-12-15T21:00:00Z",
        "status": "open", "service": "Synthetic", "title": "Synthetic report",
        "intent": "Exercise service sync", "details": "Fixture only", "workaround": "Retry",
    }) + "\n"


with tempfile.TemporaryDirectory(prefix="mc476-") as directory:
    base = Path(directory)
    home = base / "home"
    home.mkdir(mode=0o700)
    tools = base / "bin"
    tools.mkdir(mode=0o700)
    fake = tools / "tailscale"
    fake.write_text('#!/bin/sh\nprintf \'%s\\n\' \'{"Self":{"UserID":1},"User":{"1":{"LoginName":"owner@example.test"}}}\'\n')
    fake.chmod(0o700)
    env = dict(os.environ, HOME=str(home), PATH=str(tools) + ":/usr/bin:/bin")
    state = home / ".local/state/mission-control"
    source = home / ".local/state/fleet-feedback/reports.jsonl"
    source.parent.mkdir(parents=True, mode=0o700)
    source.write_text(report(1))
    source.chmod(0o600)
    snapshot = base / "snapshot.json"
    snapshot.write_text(json.dumps({"version": "1", "synthetic": True, "projects": [], "evidence": [], "reviews": [], "tasks": []}))
    authority = "dashboard.example.ts.net:8443"
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    address = f"127.0.0.1:{port}"

    def local(action, *args, ok=True):
        result = subprocess.run([binary, "local", action, "--state-dir", str(state), *args], env=env,
                                capture_output=True, text=True, timeout=30)
        assert (result.returncode == 0) == ok, (action, result.returncode, result.stderr)
        return result.stdout

    local("init", "--snapshot", str(snapshot), "--addr", address, "--proxy-authority", authority)
    local("migrate-friction", "--reports", str(source))
    config = json.loads((state / "config.json").read_text())
    marker = json.loads((state / "friction-storage.json").read_text())
    assert re.fullmatch(r"[0-9a-f]{40}", config["revision"]) and not config["modified"]
    pin = ["--revision", config["revision"], "--binary-sha256", config["binary_sha256"],
           "--store-id", marker["store_id"], "--auto-sync-friction", "--expected-listen", address,
           "--expected-proxy-authority", authority]
    for flag in ("--revision", "--binary-sha256", "--store-id", "--expected-listen", "--expected-proxy-authority"):
        wrong = pin.copy()
        wrong[wrong.index(flag) + 1] = ""
        local("serve-private", *wrong, ok=False)

    # Render the actual template, but ask systemd only to parse it offline.
    replacements = {
        "OWNER_USER": pwd.getpwuid(os.getuid()).pw_name, "OWNER_HOME": str(home),
        "STATE_DIR": str(state), "PROXY_AUTHORITY": authority, "REVISION": config["revision"],
        "BINARY_SHA256": config["binary_sha256"], "STORE_ID": marker["store_id"],
    }
    unit = unit_template
    for key, value in replacements.items():
        unit = unit.replace(f"@{key}@", value)
    assert not re.search(r"@[A-Z_]+@", unit)
    assert "User=" + replacements["OWNER_USER"] in unit and "WantedBy=multi-user.target" in unit
    # The production template pins :8080; the isolated runtime uses an ephemeral port.
    unit = unit.replace("--expected-listen=127.0.0.1:8080", "--expected-listen=" + address)
    unit_path = base / "mission-control.service"
    unit_path.write_text(unit)
    subprocess.run(["systemd-analyze", "verify", "--generators=no", "--man=no", str(unit_path)],
                   check=True, capture_output=True, text=True, timeout=30)

    def get():
        request = urllib.request.Request("http://" + address + "/api/friction-reports?view=all",
                                         headers={"Host": authority, "Tailscale-User-Login": "owner@example.test"})
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with opener.open(request, timeout=2) as response:
            assert response.headers["Cache-Control"] == "no-store"
            return json.load(response)

    def assert_private_get_only():
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        url = "http://" + address + "/api/friction-reports?view=all"
        for headers, method, expected in (
            ({"Host": authority}, "GET", 403),
            ({"Host": authority, "Tailscale-User-Login": "owner@example.test"}, "POST", 405),
        ):
            try:
                opener.open(urllib.request.Request(url, headers=headers, method=method), timeout=2)
            except urllib.error.HTTPError as response:
                assert response.code == expected and response.headers["Cache-Control"] == "no-store"
            else:
                raise AssertionError("private GET-only boundary was not enforced")

    def wait_for(predicate, process, seconds=25):
        deadline = time.monotonic() + seconds
        while time.monotonic() < deadline:
            assert process.poll() is None, "synthetic worker exited early"
            try:
                view = get()
                if predicate(view):
                    return
            except (OSError, urllib.error.URLError):
                pass
            time.sleep(0.15)
        raise AssertionError("synthetic inbox did not reach expected state")

    def start():
        return subprocess.Popen([str(state / "mission-control"), "local", "serve-private", "--state-dir", str(state), *pin],
                                env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)

    def leave_hot_journal():
        # An interrupted synthetic writer leaves dirty pages in a rollback
        # journal. The next real service entry point must recover them first.
        script = """import os, sqlite3, sys
db = sqlite3.connect(sys.argv[1], isolation_level=None)
db.execute('PRAGMA cache_size=2')
db.execute('PRAGMA cache_spill=ON')
db.execute('BEGIN IMMEDIATE')
db.execute(\"UPDATE reports SET details=printf('%0200000d', 1)\")
os._exit(0)
"""
        database = state / "friction-inbox.sqlite"
        subprocess.run([sys.executable, "-B", "-c", script, str(database)], check=True, timeout=10)
        journal = Path(str(database) + "-journal")
        with journal.open("rb") as stream:
            assert stream.read(8) == bytes.fromhex("d9d505f920a163d7"), "no synthetic hot journal"

    process = start()
    try:
        wait_for(lambda view: view["state"] == "ready" and view["count"] == 1, process)
        assert_private_get_only()
        append_started = time.monotonic()
        with source.open("a") as stream:
            stream.write(report(2))
        wait_for(lambda view: view["state"] == "ready" and view["count"] == 2, process)
        append_ms = round((time.monotonic() - append_started) * 1000)
        disposition = base / "dispositions.json"
        disposition.write_text(json.dumps({"version": 1, "dispositions": [
            {"report_id": "fr-00000002", "disposition": "no_action_needed"}]}))
        disposition.chmod(0o600)
        local("import-dispositions", "--file", str(disposition))
        wait_for(lambda view: any(row.get("disposition") == "no_action_needed" for row in view["reports"]), process)
        restart_started = time.monotonic()
        process.send_signal(signal.SIGTERM)
        assert process.wait(timeout=10) == 0
        leave_hot_journal()
        process = start()
        wait_for(lambda view: view["state"] == "ready" and view["count"] == 2 and
                 any(row.get("disposition") == "no_action_needed" for row in view["reports"]), process)
        restart_ms = round((time.monotonic() - restart_started) * 1000)
        print("PASS: offline unit parse, pin rejection, synthetic append sync, disposition, SIGTERM and hot-journal restart")
        print(f"Synthetic append-to-API: {append_ms} ms (includes polling)")
        print(f"Synthetic stop-to-ready: {restart_ms} ms (includes polling; no systemd or boot timing)")
    finally:
        if process.poll() is None:
            process.terminate()
            try:
                process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()
