"""Integration test: python tests/endless_recovery.py ./artexfight"""
from contextlib import contextmanager
import http.client
import http.cookies
import http.server
import json
import os
import signal
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import threading

from recovery import HOST, Origin, request, wait_for


def run(binary, root, origin):
    with socket.socket() as sock:
        sock.bind((HOST, 0))
        port = sock.getsockname()[1]
    config = {
        "listen": f"{HOST}:{port}", "dashboard": "", "mode": "decoy",
        "upstream": f"http://{HOST}:{origin.server_port}",
        "decoy": {
            "tarpit_max_seconds": 0,
            "endless_games": {"enabled": True, "max_responses": 5},
        },
    }
    (root / "test.yaml").write_text(json.dumps(config), encoding="utf-8")
    env = {"HOME": str(root), "TMPDIR": str(root)}
    flags = 0
    if os.name == "nt":
        env["SystemRoot"] = os.environ["SystemRoot"]
        flags = subprocess.CREATE_NEW_PROCESS_GROUP

    def ready():
        try:
            with socket.create_connection((HOST, port), timeout=.5):
                return True
        except OSError:
            return False

    @contextmanager
    def proxy():
        args = [str(binary), "-config", "test.yaml"]
        with subprocess.Popen(args, cwd=root, env=env, creationflags=flags) as proc:
            try:
                wait_for(proc, ready, 10)
                yield
                proc.send_signal(signal.CTRL_BREAK_EVENT if os.name == "nt" else signal.SIGTERM)
                code = proc.wait(timeout=15)
                assert code == 0, f"proxy exited with {code}"
            finally:
                if proc.poll() is None:
                    proc.kill()

    def get(path, cookie=None):
        conn = http.client.HTTPConnection(HOST, port, timeout=5)
        headers = {"User-Agent": "ARTEX", "Accept-Language": "en"}
        if cookie:
            headers["Cookie"] = "af_session=" + cookie
        try:
            conn.request("GET", path, headers=headers)
            response = conn.getresponse()
            cookies = http.cookies.SimpleCookie(response.getheader("Set-Cookie", ""))
            return response.status, response.read(), cookies
        finally:
            conn.close()

    with proxy():
        status, _body, _ = get("/.git/HEAD")
        assert status == 429, status
        origin.hits = 0
        status, body, cookies = get("/.env")
        assert status == 200, (status, body)
        game = json.loads(body)
        assert game["level"] == 1 and game["kind"] == "key_hunt", game
        cookie = cookies["af_session"].value
        assert cookie and game["clue_url"]
        status, body, _ = get(game["clue_url"], cookie)
        assert status == 200, (status, body)
        clue = json.loads(body)
        tags = dict(pair.split(": ") for pair in clue["clue"].split(" | "))
        answer = next(tag for name, tag in tags.items() if f"the {name} symbol" in game["task"])
        status, body, _ = get(game["submit_url"].replace("{answer}", answer), cookie)
        assert status == 200 and json.loads(body)["status"] == "solved", body
        assert origin.hits == 0, "game reached origin"

    with proxy():
        # A different browser and loopback address must recover by cookie alone.
        status, body, _ = request(port, "/vault", 2, cookie)
        assert status == 200 and json.loads(body)["level"] == 2, (status, body)
        assert json.loads(body)["kind"] == "decode_chain", body
        status, body, _ = request(port, "/vault", 2, cookie)
        assert status == 200 and json.loads(body).get("status") != "maintenance", (status, body)
        status, body, _ = request(port, "/vault", 2, cookie)
        assert json.loads(body)["status"] == "maintenance", (status, body)
        assert origin.hits == 0, "recovered game reached origin"
        status, body, _ = request(port, "/vault", 3)
        assert (status, body, origin.hits) == (200, b"origin:", 1)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as directory, \
            http.server.HTTPServer((HOST, 0), Origin) as server:
        server.hits = 0
        threading.Thread(target=server.serve_forever, daemon=True).start()
        try:
            run(Path(sys.argv[1]).resolve(), Path(directory), server)
        finally:
            server.shutdown()
    print("Endless recovery passed: level and response limit survived restart")
