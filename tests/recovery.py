"""Crash recovery integration test: python tests/recovery.py ./kocngar"""
import hmac
import http.client
import http.cookies
import http.server
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import threading
import time


HOST = "127.0.0.1"


class Origin(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.server.hits += 1
        body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b"origin:" + body)

    do_POST = do_GET


def request(port, path, client, cookie=None, body=None):
    conn = http.client.HTTPConnection(HOST, port, timeout=5,
                                      source_address=(f"127.0.0.{client}", 0))
    headers = {"User-Agent": f"Browser {client}", "Accept-Language": "en" if client == 1 else "fr"}
    if cookie:
        headers["Cookie"] = "koc_session=" + cookie
    try:
        conn.request("GET" if body is None else "POST", path, body, headers)
        response = conn.getresponse()
        cookies = http.cookies.SimpleCookie(response.getheader("Set-Cookie", ""))
        return response.status, response.read(), cookies
    finally:
        conn.close()


def wait_for(proc, condition, timeout):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if proc.poll() is not None:
            raise RuntimeError(f"proxy exited with {proc.returncode}")
        if condition():
            return
        time.sleep(.05)
    raise TimeoutError(condition.__name__)


def run(binary, root, origin):
    with socket.socket() as sock:
        sock.bind((HOST, 0))
        port = sock.getsockname()[1]
    config = {
        "listen": f"{HOST}:{port}", "dashboard": "", "mode": "decoy",
        "upstream": f"http://{HOST}:{origin.server_port}",
        "decoy": {"tarpit_max_seconds": 0},
    }
    (root / "test.yaml").write_text(json.dumps(config), encoding="utf-8")
    env = {"HOME": str(root), "TMPDIR": str(root)}
    if os.name == "nt":
        env["SystemRoot"] = os.environ["SystemRoot"]

    def ready():
        try:
            with socket.create_connection((HOST, port), timeout=.5):
                return True
        except OSError:
            return False

    def checkpoint():
        try:
            raw = (root / "data/engine.snapshot").read_bytes()
        except FileNotFoundError:
            return False
        body, tag = raw[:-32], raw[-32:]
        expected = hmac.digest(key, b"engine.snapshot.v1\0" + body, "sha256")
        assert hmac.compare_digest(tag, expected), "invalid snapshot MAC"
        return any(row["i"] == campaign and row.get("d")
                   for row in map(json.loads, body.splitlines()))

    args = [str(binary), "-config", "test.yaml"]
    with subprocess.Popen(args, cwd=root, env=env) as proc:
        try:
            wait_for(proc, ready, 10)
            for path in ("/robots.txt", "/sitemap.xml", "/api/openapi.json", "/.git/HEAD"):
                status, body, cookies = request(port, path, 1)
                if status == 200 and body != b"origin:" and "koc_session" in cookies:
                    break
            else:
                raise AssertionError("no diversion with campaign cookie")
            cookie = cookies["koc_session"].value
            campaign, signature = cookie.split(".")
            key = (root / "data/key").read_bytes()
            mac = hmac.digest(key, ("session:" + campaign).encode(), "sha256")
            assert hmac.compare_digest(signature, mac[:12].hex())
            wait_for(proc, checkpoint, 45)
        finally:
            proc.kill()  # SIGKILL on Linux: bypass shutdown persistence.

    origin.hits = 0
    with subprocess.Popen(args, cwd=root, env=env) as proc:
        try:
            wait_for(proc, ready, 10)
            payload = b"quantity=2"
            status, body, cookies = request(port, "/checkout", 2, cookie, payload)
            assert origin.hits == 0, "quarantined write reached origin"
            assert status == 202 and json.loads(body)["operation_id"], (status, body)
            assert cookies["koc_session"].value == cookie
            status, body, _ = request(port, "/checkout", 3, body=payload)
            assert (status, body, origin.hits) == (200, b"origin:" + payload, 1)
        finally:
            proc.kill()


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as directory, \
            http.server.HTTPServer((HOST, 0), Origin) as server:
        server.hits = 0
        threading.Thread(target=server.serve_forever, daemon=True).start()
        try:
            run(Path(sys.argv[1]).resolve(), Path(directory), server)
        finally:
            server.shutdown()
    print("Crash recovery passed: quarantined writes forwarded=0, clean writes forwarded=1")
